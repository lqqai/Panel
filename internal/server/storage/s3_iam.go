package storage

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"panel/internal/store"
)

// S3Credentials holds resolved credentials for S3-compatible object storage.
// Either AccessKey+SecretKey (+ optional SessionToken) for AWS SigV4, or BearerToken for GCP OAuth2.
type S3Credentials struct {
	AccessKey    string
	SecretKey    string
	SessionToken string
	BearerToken  string
	Region       string
	ExpiresAt    time.Time
	AuthMode     string
}

var (
	awsIMDSBaseURL     = "http://169.254.169.254"
	awsSTSEndpoint     = "https://sts.amazonaws.com"
	gcpMetadataBaseURL = "http://metadata.google.internal"
	iamHTTPClient      = &http.Client{Timeout: 5 * time.Second}

	iamCacheMu sync.Mutex
	iamCache   = map[string]S3Credentials{}
)

// ResetS3CredentialCache clears cached IAM/metadata credentials (used in tests).
func ResetS3CredentialCache() {
	iamCacheMu.Lock()
	defer iamCacheMu.Unlock()
	iamCache = map[string]S3Credentials{}
}

// ResolveS3Credentials resolves S3 auth credentials according to cfg["auth_mode"]:
//   - "static" (default): uses cfg["access_key"] and cfg["secret_key"] (+ optional session_token)
//   - "env": reads AWS_ACCESS_KEY_ID / AWS_SECRET_ACCESS_KEY / AWS_SESSION_TOKEN / AWS_REGION
//   - "iam_role" / "imds": uses EKS IRSA (AWS_WEB_IDENTITY_TOKEN_FILE + AWS_ROLE_ARN) if present, else EC2 IMDSv2
//   - "gcp_metadata": reads default service account OAuth2 bearer token from GCE metadata server
func ResolveS3Credentials(_ *store.Store, cfg map[string]string) (S3Credentials, error) {
	mode := strings.ToLower(strings.TrimSpace(cfg["auth_mode"]))
	region := strings.TrimSpace(cfg["region"])
	if mode == "" || mode == "static" {
		if region == "" {
			region = "auto"
		}
		return S3Credentials{
			AccessKey:    strings.TrimSpace(cfg["access_key"]),
			SecretKey:    strings.TrimSpace(cfg["secret_key"]),
			SessionToken: strings.TrimSpace(cfg["session_token"]),
			Region:       region,
			AuthMode:     "static",
		}, nil
	}

	switch mode {
	case "env":
		ak := strings.TrimSpace(os.Getenv("AWS_ACCESS_KEY_ID"))
		sk := strings.TrimSpace(os.Getenv("AWS_SECRET_ACCESS_KEY"))
		if ak == "" || sk == "" {
			return S3Credentials{}, errors.New("s3 env auth: AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY are required")
		}
		if region == "" {
			region = firstNonEmpty(os.Getenv("AWS_REGION"), os.Getenv("AWS_DEFAULT_REGION"), "us-east-1")
		}
		return S3Credentials{
			AccessKey:    ak,
			SecretKey:    sk,
			SessionToken: strings.TrimSpace(os.Getenv("AWS_SESSION_TOKEN")),
			Region:       region,
			AuthMode:     "env",
		}, nil

	case "iam_role", "imds":
		roleArn := firstNonEmpty(cfg["role_arn"], os.Getenv("AWS_ROLE_ARN"))
		tokenFile := firstNonEmpty(cfg["web_identity_token_file"], os.Getenv("AWS_WEB_IDENTITY_TOKEN_FILE"))
		cacheKey := "aws:" + roleArn + ":" + tokenFile + ":" + region
		if cached, ok := getCachedCreds(cacheKey); ok {
			return cached, nil
		}
		var (
			creds S3Credentials
			err   error
		)
		if roleArn != "" && tokenFile != "" {
			creds, err = fetchAWSWebIdentityCreds(roleArn, tokenFile, region)
		} else {
			creds, err = fetchAWSIMDSv2Creds(region)
		}
		if err != nil {
			return S3Credentials{}, err
		}
		setCachedCreds(cacheKey, creds)
		return creds, nil

	case "gcp_metadata":
		cacheKey := "gcp:" + strings.TrimSpace(cfg["service_account"])
		if cached, ok := getCachedCreds(cacheKey); ok {
			return cached, nil
		}
		creds, err := fetchGCPMetadataCreds(cfg["service_account"], region)
		if err != nil {
			return S3Credentials{}, err
		}
		setCachedCreds(cacheKey, creds)
		return creds, nil

	default:
		return S3Credentials{}, fmt.Errorf("unsupported s3 auth_mode: %s", mode)
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if t := strings.TrimSpace(v); t != "" {
			return t
		}
	}
	return ""
}

func getCachedCreds(key string) (S3Credentials, bool) {
	iamCacheMu.Lock()
	defer iamCacheMu.Unlock()
	c, ok := iamCache[key]
	if !ok {
		return S3Credentials{}, false
	}
	if !c.ExpiresAt.IsZero() && time.Now().Add(5*time.Minute).After(c.ExpiresAt) {
		delete(iamCache, key)
		return S3Credentials{}, false
	}
	return c, true
}

func setCachedCreds(key string, c S3Credentials) {
	if c.ExpiresAt.IsZero() {
		return
	}
	iamCacheMu.Lock()
	defer iamCacheMu.Unlock()
	iamCache[key] = c
}

func fetchAWSIMDSv2Creds(region string) (S3Credentials, error) {
	base := strings.TrimRight(awsIMDSBaseURL, "/")
	tReq, err := http.NewRequest(http.MethodPut, base+"/latest/api/token", nil)
	if err != nil {
		return S3Credentials{}, err
	}
	tReq.Header.Set("X-aws-ec2-metadata-token-ttl-seconds", "21600")
	tResp, err := iamHTTPClient.Do(tReq)
	if err != nil {
		return S3Credentials{}, fmt.Errorf("imds token request: %w", err)
	}
	tokBytes, _ := io.ReadAll(io.LimitReader(tResp.Body, 4096))
	_ = tResp.Body.Close()
	if tResp.StatusCode >= 300 {
		return S3Credentials{}, fmt.Errorf("imds token HTTP %d", tResp.StatusCode)
	}
	imdsToken := strings.TrimSpace(string(tokBytes))

	getIMDS := func(p string) ([]byte, error) {
		req, rerr := http.NewRequest(http.MethodGet, base+p, nil)
		if rerr != nil {
			return nil, rerr
		}
		req.Header.Set("X-aws-ec2-metadata-token", imdsToken)
		resp, derr := iamHTTPClient.Do(req)
		if derr != nil {
			return nil, derr
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		if resp.StatusCode >= 300 {
			return nil, fmt.Errorf("imds %s HTTP %d", p, resp.StatusCode)
		}
		return b, nil
	}

	roleRaw, err := getIMDS("/latest/meta-data/iam/security-credentials/")
	if err != nil {
		return S3Credentials{}, fmt.Errorf("imds list roles: %w", err)
	}
	roleName := ""
	for _, ln := range strings.Split(string(roleRaw), "\n") {
		if t := strings.TrimSpace(ln); t != "" {
			roleName = t
			break
		}
	}
	if roleName == "" {
		return S3Credentials{}, errors.New("imds: no IAM role attached to instance")
	}

	credRaw, err := getIMDS("/latest/meta-data/iam/security-credentials/" + url.PathEscape(roleName))
	if err != nil {
		return S3Credentials{}, fmt.Errorf("imds get role creds: %w", err)
	}
	var parsed struct {
		Code            string `json:"Code"`
		AccessKeyId     string `json:"AccessKeyId"`
		SecretAccessKey string `json:"SecretAccessKey"`
		Token           string `json:"Token"`
		Expiration      string `json:"Expiration"`
	}
	if err := json.Unmarshal(credRaw, &parsed); err != nil {
		return S3Credentials{}, fmt.Errorf("imds parse creds: %w", err)
	}
	if parsed.AccessKeyId == "" || parsed.SecretAccessKey == "" {
		return S3Credentials{}, errors.New("imds: empty credentials returned")
	}
	exp, _ := time.Parse(time.RFC3339, parsed.Expiration)
	if region == "" {
		if rb, rerr := getIMDS("/latest/meta-data/placement/region"); rerr == nil {
			region = strings.TrimSpace(string(rb))
		}
	}
	if region == "" {
		region = firstNonEmpty(os.Getenv("AWS_REGION"), os.Getenv("AWS_DEFAULT_REGION"), "us-east-1")
	}
	return S3Credentials{
		AccessKey:    parsed.AccessKeyId,
		SecretKey:    parsed.SecretAccessKey,
		SessionToken: parsed.Token,
		Region:       region,
		ExpiresAt:    exp,
		AuthMode:     "imds",
	}, nil
}

func fetchAWSWebIdentityCreds(roleArn, tokenFile, region string) (S3Credentials, error) {
	tokBytes, err := os.ReadFile(tokenFile)
	if err != nil {
		return S3Credentials{}, fmt.Errorf("read web identity token file: %w", err)
	}
	webToken := strings.TrimSpace(string(tokBytes))
	if webToken == "" {
		return S3Credentials{}, errors.New("web identity token file is empty")
	}
	q := url.Values{}
	q.Set("Action", "AssumeRoleWithWebIdentity")
	q.Set("Version", "2011-06-15")
	q.Set("RoleArn", roleArn)
	q.Set("RoleSessionName", "panel-backup")
	q.Set("WebIdentityToken", webToken)
	ep := strings.TrimRight(awsSTSEndpoint, "/") + "/?" + q.Encode()
	req, err := http.NewRequest(http.MethodPost, ep, nil)
	if err != nil {
		return S3Credentials{}, err
	}
	req.Header.Set("Accept", "application/xml")
	resp, err := iamHTTPClient.Do(req)
	if err != nil {
		return S3Credentials{}, fmt.Errorf("sts AssumeRoleWithWebIdentity: %w", err)
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	_ = resp.Body.Close()
	if resp.StatusCode >= 300 {
		return S3Credentials{}, fmt.Errorf("sts HTTP %d: %s", resp.StatusCode, string(body))
	}
	var parsed struct {
		AccessKeyId     string `xml:"AssumeRoleWithWebIdentityResult>Credentials>AccessKeyId"`
		SecretAccessKey string `xml:"AssumeRoleWithWebIdentityResult>Credentials>SecretAccessKey"`
		SessionToken    string `xml:"AssumeRoleWithWebIdentityResult>Credentials>SessionToken"`
		Expiration      string `xml:"AssumeRoleWithWebIdentityResult>Credentials>Expiration"`
	}
	if err := xml.Unmarshal(body, &parsed); err != nil {
		return S3Credentials{}, fmt.Errorf("sts xml parse: %w", err)
	}
	if parsed.AccessKeyId == "" || parsed.SecretAccessKey == "" {
		return S3Credentials{}, errors.New("sts: empty credentials returned")
	}
	exp, _ := time.Parse(time.RFC3339, parsed.Expiration)
	if region == "" {
		region = firstNonEmpty(os.Getenv("AWS_REGION"), os.Getenv("AWS_DEFAULT_REGION"), "us-east-1")
	}
	return S3Credentials{
		AccessKey:    parsed.AccessKeyId,
		SecretKey:    parsed.SecretAccessKey,
		SessionToken: parsed.SessionToken,
		Region:       region,
		ExpiresAt:    exp,
		AuthMode:     "irsa",
	}, nil
}

func fetchGCPMetadataCreds(serviceAccount, region string) (S3Credentials, error) {
	sa := strings.TrimSpace(serviceAccount)
	if sa == "" {
		sa = "default"
	}
	base := strings.TrimRight(gcpMetadataBaseURL, "/")
	u := base + "/computeMetadata/v1/instance/service-accounts/" + url.PathEscape(sa) + "/token"
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return S3Credentials{}, err
	}
	req.Header.Set("Metadata-Flavor", "Google")
	resp, err := iamHTTPClient.Do(req)
	if err != nil {
		return S3Credentials{}, fmt.Errorf("gcp metadata request: %w", err)
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<10))
	_ = resp.Body.Close()
	if resp.StatusCode >= 300 {
		return S3Credentials{}, fmt.Errorf("gcp metadata HTTP %d: %s", resp.StatusCode, string(body))
	}
	var parsed struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int64  `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil || parsed.AccessToken == "" {
		return S3Credentials{}, errors.New("gcp metadata: invalid token response")
	}
	if region == "" {
		region = "auto"
	}
	exp := time.Now().Add(time.Duration(parsed.ExpiresIn) * time.Second)
	return S3Credentials{
		BearerToken: parsed.AccessToken,
		Region:      region,
		ExpiresAt:   exp,
		AuthMode:    "gcp_metadata",
	}, nil
}

// applyS3Auth attaches either GCP OAuth2 Bearer auth or AWS SigV4 (with optional x-amz-security-token).
func applyS3Auth(req *http.Request, method string, u *url.URL, payloadHash string, creds S3Credentials) {
	if creds.BearerToken != "" {
		req.Header.Set("Authorization", "Bearer "+creds.BearerToken)
		return
	}
	region := creds.Region
	if region == "" {
		region = "auto"
	}
	now := time.Now().UTC()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")

	req.Header.Set("Host", u.Host)
	req.Header.Set("x-amz-date", amzDate)
	req.Header.Set("x-amz-content-sha256", payloadHash)

	hdrMap := map[string]string{
		"host":                 u.Host,
		"x-amz-content-sha256": payloadHash,
		"x-amz-date":           amzDate,
	}
	if creds.SessionToken != "" {
		req.Header.Set("x-amz-security-token", creds.SessionToken)
		hdrMap["x-amz-security-token"] = creds.SessionToken
	}

	keys := []string{"host", "x-amz-content-sha256", "x-amz-date"}
	if creds.SessionToken != "" {
		keys = append(keys, "x-amz-security-token")
	}
	var canonHdrs strings.Builder
	for _, k := range keys {
		canonHdrs.WriteString(k + ":" + hdrMap[k] + "\n")
	}
	signedHdrs := strings.Join(keys, ";")

	canonicalURI := u.EscapedPath()
	if canonicalURI == "" {
		canonicalURI = "/"
	}
	canonQuery := canonicalS3Query(u.RawQuery)
	canonReq := strings.Join([]string{method, canonicalURI, canonQuery, canonHdrs.String(), signedHdrs, payloadHash}, "\n")
	canonHash := sha256HexBytes([]byte(canonReq))

	scope := fmt.Sprintf("%s/%s/s3/aws4_request", dateStamp, region)
	strToSign := fmt.Sprintf("AWS4-HMAC-SHA256\n%s\n%s\n%s", amzDate, scope, canonHash)
	kDate := hmacSHA256([]byte("AWS4"+creds.SecretKey), dateStamp)
	kRegion := hmacSHA256(kDate, region)
	kService := hmacSHA256(kRegion, "s3")
	kSigning := hmacSHA256(kService, "aws4_request")
	sig := fmt.Sprintf("%x", hmacSHA256(kSigning, strToSign))
	req.Header.Set("Authorization", fmt.Sprintf("AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s", creds.AccessKey, scope, signedHdrs, sig))
}
