package storage

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestResolveS3Credentials_IMDSv2AndIRSAAndGCP(t *testing.T) {
	ResetS3CredentialCache()
	oldIMDS, oldSTS, oldGCP := awsIMDSBaseURL, awsSTSEndpoint, gcpMetadataBaseURL
	defer func() {
		awsIMDSBaseURL, awsSTSEndpoint, gcpMetadataBaseURL = oldIMDS, oldSTS, oldGCP
		ResetS3CredentialCache()
	}()

	// 1. AWS EC2 IMDSv2
	imdsSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest/api/token":
			if r.Method != http.MethodPut {
				w.WriteHeader(405)
				return
			}
			_, _ = w.Write([]byte("imds-tok-123"))
		case "/latest/meta-data/iam/security-credentials/":
			if r.Header.Get("X-aws-ec2-metadata-token") != "imds-tok-123" {
				w.WriteHeader(401)
				return
			}
			_, _ = w.Write([]byte("panel-backup-role\n"))
		case "/latest/meta-data/iam/security-credentials/panel-backup-role":
			exp := time.Now().Add(1 * time.Hour).UTC().Format(time.RFC3339)
			_, _ = w.Write([]byte(`{"Code":"Success","AccessKeyId":"ASIA1","SecretAccessKey":"SEC1","Token":"STOK1","Expiration":"` + exp + `"}`))
		case "/latest/meta-data/placement/region":
			_, _ = w.Write([]byte("ap-northeast-1"))
		default:
			w.WriteHeader(404)
		}
	}))
	defer imdsSrv.Close()
	awsIMDSBaseURL = imdsSrv.URL

	creds, err := ResolveS3Credentials(nil, map[string]string{"auth_mode": "iam_role"})
	if err != nil {
		t.Fatalf("IMDSv2 failed: %v", err)
	}
	if creds.AccessKey != "ASIA1" || creds.SessionToken != "STOK1" || creds.Region != "ap-northeast-1" {
		t.Fatalf("unexpected IMDS creds: %+v", creds)
	}

	// Check x-amz-security-token is signed into Authorization header
	u, _ := url.Parse("https://s3.ap-northeast-1.amazonaws.com/bucket/test.tar.gz")
	req, _ := http.NewRequest("PUT", u.String(), nil)
	applyS3Auth(req, "PUT", u, "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855", creds)
	if req.Header.Get("x-amz-security-token") != "STOK1" || !strings.Contains(req.Header.Get("Authorization"), "x-amz-security-token") {
		t.Fatalf("expected signed security token header, got auth=%s", req.Header.Get("Authorization"))
	}

	// 2. EKS IRSA (STS AssumeRoleWithWebIdentity)
	stsSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("Action") != "AssumeRoleWithWebIdentity" {
			w.WriteHeader(400)
			return
		}
		exp := time.Now().Add(1 * time.Hour).UTC().Format(time.RFC3339)
		_, _ = w.Write([]byte(`<AssumeRoleWithWebIdentityResponse><AssumeRoleWithWebIdentityResult><Credentials><AccessKeyId>ASIAIRSA</AccessKeyId><SecretAccessKey>SECIRSA</SecretAccessKey><SessionToken>TOKIRSA</SessionToken><Expiration>` + exp + `</Expiration></Credentials></AssumeRoleWithWebIdentityResult></AssumeRoleWithWebIdentityResponse>`))
	}))
	defer stsSrv.Close()
	awsSTSEndpoint = stsSrv.URL
	tokFile := filepath.Join(t.TempDir(), "jwt")
	_ = os.WriteFile(tokFile, []byte("fake.jwt.token"), 0o600)

	irsaCreds, err := ResolveS3Credentials(nil, map[string]string{
		"auth_mode":               "iam_role",
		"role_arn":                "arn:aws:iam::123:role/panel",
		"web_identity_token_file": tokFile,
		"region":                  "us-west-2",
	})
	if err != nil {
		t.Fatalf("IRSA failed: %v", err)
	}
	if irsaCreds.AccessKey != "ASIAIRSA" || irsaCreds.AuthMode != "irsa" {
		t.Fatalf("unexpected IRSA creds: %+v", irsaCreds)
	}

	// 3. Env auth
	t.Setenv("AWS_ACCESS_KEY_ID", "ENVAK")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "ENVSK")
	t.Setenv("AWS_REGION", "eu-central-1")
	envCreds, err := ResolveS3Credentials(nil, map[string]string{"auth_mode": "env"})
	if err != nil || envCreds.AccessKey != "ENVAK" || envCreds.Region != "eu-central-1" {
		t.Fatalf("env auth failed: %+v %v", envCreds, err)
	}

	// 4. GCP Metadata
	gcpSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Metadata-Flavor") != "Google" {
			w.WriteHeader(403)
			return
		}
		_, _ = w.Write([]byte(`{"access_token":"gcp-bearer-xyz","expires_in":3600}`))
	}))
	defer gcpSrv.Close()
	gcpMetadataBaseURL = gcpSrv.URL
	gcpCreds, err := ResolveS3Credentials(nil, map[string]string{"auth_mode": "gcp_metadata"})
	if err != nil || gcpCreds.BearerToken != "gcp-bearer-xyz" {
		t.Fatalf("gcp auth failed: %+v %v", gcpCreds, err)
	}
	req2, _ := http.NewRequest("PUT", u.String(), nil)
	applyS3Auth(req2, "PUT", u, "abc", gcpCreds)
	if req2.Header.Get("Authorization") != "Bearer gcp-bearer-xyz" {
		t.Fatalf("expected GCP Bearer header, got %s", req2.Header.Get("Authorization"))
	}
}

func TestCheckDiskPreflight(t *testing.T) {
	dir := t.TempDir()
	res, err := CheckDiskPreflight(dir, 1024, 1024)
	if err != nil || !res.OK {
		t.Fatalf("expected preflight ok, got res=%+v err=%v", res, err)
	}
	// Require impossibly huge free space to trigger failure
	_, err = CheckDiskPreflight(dir, 0, 1<<58)
	if err == nil {
		t.Fatalf("expected preflight failure for impossible minFreeBytes")
	}
}
