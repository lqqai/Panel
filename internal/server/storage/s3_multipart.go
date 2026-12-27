package storage

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"panel/internal/server/proxyhttp"
	"panel/internal/store"
)

const (
	// Default thresholds for S3 multipart upload (64 MiB trigger, 32 MiB parts).
	defaultS3MultipartThreshold = int64(64) << 20
	defaultS3PartSize           = int64(32) << 20
)

// Variables allow unit tests to exercise multipart logic on small files.
var (
	s3MultipartThreshold = defaultS3MultipartThreshold
	s3MultipartPartSize  = defaultS3PartSize
)

type initMultipartResp struct {
	UploadID string `xml:"UploadId"`
}

type completePart struct {
	PartNumber int    `xml:"PartNumber"`
	ETag       string `xml:"ETag"`
}

type completeMultipartReq struct {
	XMLName xml.Name       `xml:"CompleteMultipartUpload"`
	Parts   []completePart `xml:"Part"`
}

func s3SignedRequest(st *store.Store, method string, u *url.URL, body []byte, contentType, region, accessKey, secretKey string) (*http.Response, error) {
	if region == "" {
		region = "auto"
	}
	payloadHash := sha256HexBytes(body)
	var rdr io.Reader
	if len(body) > 0 {
		rdr = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, u.String(), rdr)
	if err != nil {
		return nil, err
	}
	if len(body) > 0 {
		req.ContentLength = int64(len(body))
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	now := time.Now().UTC()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")

	req.Header.Set("Host", u.Host)
	req.Header.Set("x-amz-date", amzDate)
	req.Header.Set("x-amz-content-sha256", payloadHash)

	canonicalURI := u.EscapedPath()
	if canonicalURI == "" {
		canonicalURI = "/"
	}
	canonQuery := canonicalS3Query(u.RawQuery)
	hdrMap := map[string]string{
		"host":                 u.Host,
		"x-amz-content-sha256": payloadHash,
		"x-amz-date":           amzDate,
	}
	keys := make([]string, 0, len(hdrMap))
	for k := range hdrMap {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var canonHdrs strings.Builder
	for _, k := range keys {
		canonHdrs.WriteString(k + ":" + hdrMap[k] + "\n")
	}
	signedHdrs := strings.Join(keys, ";")
	canonReq := strings.Join([]string{method, canonicalURI, canonQuery, canonHdrs.String(), signedHdrs, payloadHash}, "\n")
	canonHash := sha256HexBytes([]byte(canonReq))

	scope := fmt.Sprintf("%s/%s/s3/aws4_request", dateStamp, region)
	strToSign := fmt.Sprintf("AWS4-HMAC-SHA256\n%s\n%s\n%s", amzDate, scope, canonHash)

	kDate := hmacSHA256([]byte("AWS4"+secretKey), dateStamp)
	kRegion := hmacSHA256(kDate, region)
	kService := hmacSHA256(kRegion, "s3")
	kSigning := hmacSHA256(kService, "aws4_request")
	sig := hex.EncodeToString(hmacSHA256(kSigning, strToSign))
	req.Header.Set("Authorization", fmt.Sprintf("AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s", accessKey, scope, signedHdrs, sig))

	return proxyhttp.Client(st, 10*time.Minute).Do(req)
}

func canonicalS3Query(rawQuery string) string {
	if rawQuery == "" {
		return ""
	}
	vals, err := url.ParseQuery(rawQuery)
	if err != nil {
		return rawQuery
	}
	keys := make([]string, 0, len(vals))
	for k := range vals {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var parts []string
	for _, k := range keys {
		vs := vals[k]
		sort.Strings(vs)
		ek := s3URIEncode(k)
		for _, v := range vs {
			parts = append(parts, ek+"="+s3URIEncode(v))
		}
	}
	return strings.Join(parts, "&")
}

func s3URIEncode(s string) string {
	return strings.ReplaceAll(url.QueryEscape(s), "+", "%20")
}

// s3MultipartUpload uploads large localFile to rawURL using AWS SigV4 Multipart Upload.
func s3MultipartUpload(st *store.Store, rawURL, localFile, region, accessKey, secretKey string) error {
	f, err := os.Open(localFile)
	if err != nil {
		return err
	}
	defer f.Close()

	baseURL, err := url.Parse(rawURL)
	if err != nil {
		return err
	}

	// 1. InitiateMultipartUpload
	initURL := *baseURL
	initURL.RawQuery = "uploads="
	resp, err := s3SignedRequest(st, http.MethodPost, &initURL, nil, "", region, accessKey, secretKey)
	if err != nil {
		return fmt.Errorf("s3 init multipart: %w", err)
	}
	initBody, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	_ = resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("s3 init multipart HTTP %d: %s", resp.StatusCode, string(initBody))
	}
	var initRes initMultipartResp
	if err := xml.Unmarshal(initBody, &initRes); err != nil || strings.TrimSpace(initRes.UploadID) == "" {
		return errors.New("s3 init multipart: missing UploadId")
	}
	uploadID := strings.TrimSpace(initRes.UploadID)

	abort := func() {
		abortURL := *baseURL
		q := url.Values{}
		q.Set("uploadId", uploadID)
		abortURL.RawQuery = q.Encode()
		if aresp, aerr := s3SignedRequest(st, http.MethodDelete, &abortURL, nil, "", region, accessKey, secretKey); aerr == nil && aresp != nil {
			_ = aresp.Body.Close()
		}
	}

	// 2. Upload parts sequentially (constant memory usage <= partSize)
	partSize := s3MultipartPartSize
	if partSize < 5<<20 {
		partSize = s3MultipartPartSize
	}
	buf := make([]byte, partSize)
	var parts []completePart
	partNum := 1
	for {
		n, rerr := io.ReadFull(f, buf)
		if rerr == io.EOF {
			break
		}
		if rerr != nil && rerr != io.ErrUnexpectedEOF {
			abort()
			return fmt.Errorf("s3 read part %d: %w", partNum, rerr)
		}
		if n == 0 {
			break
		}
		chunk := buf[:n]
		partURL := *baseURL
		q := url.Values{}
		q.Set("partNumber", strconv.Itoa(partNum))
		q.Set("uploadId", uploadID)
		partURL.RawQuery = q.Encode()

		presp, perr := s3SignedRequest(st, http.MethodPut, &partURL, chunk, "application/octet-stream", region, accessKey, secretKey)
		if perr != nil {
			abort()
			return fmt.Errorf("s3 upload part %d: %w", partNum, perr)
		}
		pbody, _ := io.ReadAll(io.LimitReader(presp.Body, 4096))
		etag := presp.Header.Get("ETag")
		_ = presp.Body.Close()
		if presp.StatusCode >= 400 {
			abort()
			return fmt.Errorf("s3 upload part %d HTTP %d: %s", partNum, presp.StatusCode, string(pbody))
		}
		if etag == "" {
			sum := sha256.Sum256(chunk)
			etag = `"` + hex.EncodeToString(sum[:16]) + `"`
		}
		parts = append(parts, completePart{PartNumber: partNum, ETag: etag})
		partNum++
		if rerr == io.ErrUnexpectedEOF {
			break
		}
	}
	if len(parts) == 0 {
		abort()
		return errors.New("s3 multipart: empty file")
	}

	// 3. CompleteMultipartUpload
	xmlBytes, err := xml.Marshal(completeMultipartReq{Parts: parts})
	if err != nil {
		abort()
		return err
	}
	xmlBytes = append([]byte(xml.Header), xmlBytes...)
	compURL := *baseURL
	cq := url.Values{}
	cq.Set("uploadId", uploadID)
	compURL.RawQuery = cq.Encode()
	cresp, cerr := s3SignedRequest(st, http.MethodPost, &compURL, xmlBytes, "application/xml", region, accessKey, secretKey)
	if cerr != nil {
		abort()
		return fmt.Errorf("s3 complete multipart: %w", cerr)
	}
	cbody, _ := io.ReadAll(io.LimitReader(cresp.Body, 64<<10))
	_ = cresp.Body.Close()
	if cresp.StatusCode >= 400 {
		abort()
		return fmt.Errorf("s3 complete multipart HTTP %d: %s", cresp.StatusCode, string(cbody))
	}
	return nil
}

// DownloadURLToFile downloads an HTTP/S3 object using AWS SigV4 when accessKey/secretKey are given.
func DownloadURLToFile(st *store.Store, rawURL, dstPath, region, accessKey, secretKey string) error {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return err
	}
	var resp *http.Response
	if strings.TrimSpace(accessKey) != "" && strings.TrimSpace(secretKey) != "" {
		resp, err = s3SignedRequest(st, http.MethodGet, u, nil, "", region, accessKey, secretKey)
	} else {
		req, rerr := http.NewRequest(http.MethodGet, u.String(), nil)
		if rerr != nil {
			return rerr
		}
		resp, err = proxyhttp.SafeClient(st, 10*time.Minute).Do(req)
	}
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return fmt.Errorf("download HTTP %d: %s", resp.StatusCode, string(msg))
	}
	out, err := os.OpenFile(dstPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, resp.Body); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}
