package acme

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

func sha256HexBytes(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func hmacSHA256(key, msg []byte) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write(msg)
	return mac.Sum(nil)
}

func firstCred(creds map[string]string, keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(creds[k]); v != "" {
			return v
		}
	}
	return ""
}

func splitSubDomain(name, apex string) string {
	n := strings.TrimSuffix(strings.TrimSpace(name), ".")
	a := strings.TrimSuffix(strings.TrimSpace(apex), ".")
	if n == "" || strings.EqualFold(n, a) || n == "@" {
		return "@"
	}
	if strings.HasSuffix(strings.ToLower(n), "."+strings.ToLower(a)) {
		return n[:len(n)-len(a)-1]
	}
	return n
}

func fqdnFromSub(sub, domain string) string {
	s := strings.TrimSuffix(strings.TrimSpace(sub), ".")
	d := strings.TrimSuffix(strings.TrimSpace(domain), ".")
	if s == "" || s == "@" || strings.EqualFold(s, d) {
		return d
	}
	if strings.HasSuffix(strings.ToLower(s), "."+strings.ToLower(d)) {
		return s
	}
	return s + "." + d
}

// ==================== 1. Tencent Cloud DNSPod API 3.0 (TC3-HMAC-SHA256) ====================

func tc3Request(client *http.Client, secretID, secretKey, action string, payload any) ([]byte, error) {
	if secretID == "" || secretKey == "" {
		return nil, errors.New("tencentcloud secret_id and secret_key required")
	}
	const (
		service = "dnspod"
		host    = "dnspod.tencentcloudapi.com"
		version = "2021-03-23"
	)
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	ts := strconv.FormatInt(now.Unix(), 10)
	date := now.Format("2006-01-02")

	contentType := "application/json; charset=utf-8"
	canonicalHeaders := fmt.Sprintf("content-type:%s\nhost:%s\nx-tc-action:%s\n", contentType, host, strings.ToLower(action))
	signedHeaders := "content-type;host;x-tc-action"
	canonicalReq := strings.Join([]string{
		http.MethodPost,
		"/",
		"",
		canonicalHeaders,
		signedHeaders,
		sha256HexBytes(bodyBytes),
	}, "\n")
	credScope := fmt.Sprintf("%s/%s/tc3_request", date, service)
	strToSign := strings.Join([]string{
		"TC3-HMAC-SHA256",
		ts,
		credScope,
		sha256HexBytes([]byte(canonicalReq)),
	}, "\n")
	kDate := hmacSHA256([]byte("TC3"+secretKey), []byte(date))
	kService := hmacSHA256(kDate, []byte(service))
	kSigning := hmacSHA256(kService, []byte("tc3_request"))
	sig := hex.EncodeToString(hmacSHA256(kSigning, []byte(strToSign)))
	authHdr := fmt.Sprintf("TC3-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s", secretID, credScope, signedHeaders, sig)

	req, err := http.NewRequest(http.MethodPost, "https://"+host+"/", bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", authHdr)
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Host", host)
	req.Header.Set("X-TC-Action", action)
	req.Header.Set("X-TC-Timestamp", ts)
	req.Header.Set("X-TC-Version", version)

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	var env struct {
		Response struct {
			Error *struct {
				Code    string `json:"Code"`
				Message string `json:"Message"`
			} `json:"Error"`
		} `json:"Response"`
	}
	if json.Unmarshal(data, &env) == nil && env.Response.Error != nil {
		return nil, fmt.Errorf("tencentcloud %s: %s", env.Response.Error.Code, env.Response.Error.Message)
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("tencentcloud HTTP %d: %s", resp.StatusCode, string(data))
	}
	return data, nil
}

func tcListZones(client *http.Client, creds map[string]string) ([]DNSZone, error) {
	b, err := tc3Request(client, firstCred(creds, "secret_id", "SecretId"), firstCred(creds, "secret_key", "SecretKey"), "DescribeDomainList", map[string]any{"Limit": 100})
	if err != nil {
		return nil, err
	}
	var out struct {
		Response struct {
			DomainList []struct {
				DomainId uint64 `json:"DomainId"`
				Name     string `json:"Name"`
				Status   string `json:"Status"`
			} `json:"DomainList"`
		} `json:"Response"`
	}
	_ = json.Unmarshal(b, &out)
	res := make([]DNSZone, 0, len(out.Response.DomainList))
	for _, d := range out.Response.DomainList {
		res = append(res, DNSZone{ID: strconv.FormatUint(d.DomainId, 10), Name: d.Name, Status: d.Status})
	}
	return res, nil
}

func tcListRecords(client *http.Client, creds map[string]string, domain, recType string) ([]DNSRecord, error) {
	payload := map[string]any{"Domain": domain, "Limit": 300}
	if recType != "" {
		payload["RecordType"] = strings.ToUpper(recType)
	}
	b, err := tc3Request(client, firstCred(creds, "secret_id", "SecretId"), firstCred(creds, "secret_key", "SecretKey"), "DescribeRecordList", payload)
	if err != nil {
		return nil, err
	}
	var out struct {
		Response struct {
			RecordList []struct {
				RecordId uint64 `json:"RecordId"`
				Name     string `json:"Name"`
				Type     string `json:"Type"`
				Value    string `json:"Value"`
				TTL      int    `json:"TTL"`
				MX       int    `json:"MX"`
			} `json:"RecordList"`
		} `json:"Response"`
	}
	_ = json.Unmarshal(b, &out)
	res := make([]DNSRecord, 0, len(out.Response.RecordList))
	for _, r := range out.Response.RecordList {
		res = append(res, DNSRecord{ID: strconv.FormatUint(r.RecordId, 10), Type: r.Type, Name: r.Name, Value: r.Value, TTL: r.TTL, Priority: r.MX})
	}
	return res, nil
}

func tcCreateRecord(client *http.Client, creds map[string]string, domain string, rec DNSRecord) (DNSRecord, error) {
	sub := splitSubDomain(rec.Name, domain)
	payload := map[string]any{
		"Domain":     domain,
		"SubDomain":  sub,
		"RecordType": rec.Type,
		"RecordLine": "默认",
		"Value":      rec.Value,
		"TTL":        rec.TTL,
	}
	if rec.Priority > 0 {
		payload["MX"] = rec.Priority
	}
	b, err := tc3Request(client, firstCred(creds, "secret_id", "SecretId"), firstCred(creds, "secret_key", "SecretKey"), "CreateRecord", payload)
	if err != nil {
		return rec, err
	}
	var out struct {
		Response struct {
			RecordId uint64 `json:"RecordId"`
		} `json:"Response"`
	}
	_ = json.Unmarshal(b, &out)
	rec.ID = strconv.FormatUint(out.Response.RecordId, 10)
	return rec, nil
}

func tcUpdateRecord(client *http.Client, creds map[string]string, domain, recID string, rec DNSRecord) error {
	rid, err := strconv.ParseUint(strings.TrimSpace(recID), 10, 64)
	if err != nil {
		return fmt.Errorf("invalid tencentcloud record id: %s", recID)
	}
	payload := map[string]any{
		"Domain":     domain,
		"RecordId":   rid,
		"SubDomain":  splitSubDomain(rec.Name, domain),
		"RecordType": rec.Type,
		"RecordLine": "默认",
		"Value":      rec.Value,
		"TTL":        rec.TTL,
	}
	if rec.Priority > 0 {
		payload["MX"] = rec.Priority
	}
	_, err = tc3Request(client, firstCred(creds, "secret_id", "SecretId"), firstCred(creds, "secret_key", "SecretKey"), "ModifyRecord", payload)
	return err
}

func tcDeleteRecord(client *http.Client, creds map[string]string, domain, recID string) error {
	rid, err := strconv.ParseUint(strings.TrimSpace(recID), 10, 64)
	if err != nil {
		return fmt.Errorf("invalid tencentcloud record id: %s", recID)
	}
	_, err = tc3Request(client, firstCred(creds, "secret_id", "SecretId"), firstCred(creds, "secret_key", "SecretKey"), "DeleteRecord", map[string]any{
		"Domain":   domain,
		"RecordId": rid,
	})
	return err
}

// ==================== 2. Huawei Cloud DNS v2 (SDK-HMAC-SHA256) ====================

func hwEndpoint(creds map[string]string) string {
	ep := strings.TrimRight(firstCred(creds, "endpoint"), "/")
	if ep != "" {
		return ep
	}
	return "https://dns.myhuaweicloud.com"
}

func hwRequest(client *http.Client, creds map[string]string, method, pathWithQuery string, body any) ([]byte, error) {
	ak := firstCred(creds, "access_key", "ak", "access_key_id")
	sk := firstCred(creds, "secret_key", "sk", "secret_access_key")
	if ak == "" || sk == "" {
		return nil, errors.New("huaweicloud access_key and secret_key required")
	}
	fullURL := hwEndpoint(creds) + pathWithQuery
	u, err := url.Parse(fullURL)
	if err != nil {
		return nil, err
	}
	var bodyBytes []byte
	if body != nil {
		bodyBytes, err = json.Marshal(body)
		if err != nil {
			return nil, err
		}
	}
	now := time.Now().UTC()
	xDate := now.Format("20060102T150405Z")

	// Canonical query string sorted by key
	q := u.Query()
	keys := make([]string, 0, len(q))
	for k := range q {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var qParts []string
	for _, k := range keys {
		vs := q[k]
		sort.Strings(vs)
		for _, v := range vs {
			qParts = append(qParts, url.QueryEscape(k)+"="+url.QueryEscape(v))
		}
	}
	canonQuery := strings.Join(qParts, "&")
	canonPath := u.EscapedPath()
	if !strings.HasSuffix(canonPath, "/") {
		canonPath += "/"
	}
	canonHeaders := fmt.Sprintf("host:%s\nx-sdk-date:%s\n", u.Host, xDate)
	signedHeaders := "host;x-sdk-date"
	canonReq := strings.Join([]string{
		method,
		canonPath,
		canonQuery,
		canonHeaders,
		signedHeaders,
		sha256HexBytes(bodyBytes),
	}, "\n")
	strToSign := "SDK-HMAC-SHA256\n" + xDate + "\n" + sha256HexBytes([]byte(canonReq))
	sig := hex.EncodeToString(hmacSHA256([]byte(sk), []byte(strToSign)))
	authHdr := fmt.Sprintf("SDK-HMAC-SHA256 Access=%s, SignedHeaders=%s, Signature=%s", ak, signedHeaders, sig)

	var reader io.Reader
	if len(bodyBytes) > 0 {
		reader = bytes.NewReader(bodyBytes)
	}
	req, err := http.NewRequest(method, fullURL, reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", authHdr)
	req.Header.Set("X-Sdk-Date", xDate)
	req.Header.Set("Host", u.Host)
	if len(bodyBytes) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("huaweicloud DNS HTTP %d: %s", resp.StatusCode, string(data))
	}
	return data, nil
}

func hwListZones(client *http.Client, creds map[string]string) ([]DNSZone, error) {
	b, err := hwRequest(client, creds, http.MethodGet, "/v2/zones?type=public&limit=100", nil)
	if err != nil {
		return nil, err
	}
	var out struct {
		Zones []struct {
			ID     string `json:"id"`
			Name   string `json:"name"`
			Status string `json:"status"`
		} `json:"zones"`
	}
	_ = json.Unmarshal(b, &out)
	res := make([]DNSZone, 0, len(out.Zones))
	for _, z := range out.Zones {
		res = append(res, DNSZone{ID: z.ID, Name: strings.TrimSuffix(z.Name, "."), Status: z.Status})
	}
	return res, nil
}

func hwFindZoneID(client *http.Client, creds map[string]string, domain string) (string, error) {
	zones, err := hwListZones(client, creds)
	if err != nil {
		return "", err
	}
	apex := strings.ToLower(apexDomain(domain))
	for _, z := range zones {
		if strings.EqualFold(z.Name, domain) || strings.EqualFold(z.Name, apex) {
			return z.ID, nil
		}
	}
	return "", fmt.Errorf("huaweicloud zone not found for %s", domain)
}

func hwQuoteTXT(recType, val string) string {
	if strings.EqualFold(recType, "TXT") && !strings.HasPrefix(val, "\"") {
		return `"` + strings.ReplaceAll(val, `"`, `\"`) + `"`
	}
	return val
}

func hwListRecords(client *http.Client, creds map[string]string, domain, recType string) ([]DNSRecord, error) {
	zid, err := hwFindZoneID(client, creds, domain)
	if err != nil {
		return nil, err
	}
	p := "/v2/zones/" + zid + "/recordsets?limit=500"
	if recType != "" {
		p += "&type=" + url.QueryEscape(strings.ToUpper(recType))
	}
	b, err := hwRequest(client, creds, http.MethodGet, p, nil)
	if err != nil {
		return nil, err
	}
	var out struct {
		Recordsets []struct {
			ID      string   `json:"id"`
			Name    string   `json:"name"`
			Type    string   `json:"type"`
			TTL     int      `json:"ttl"`
			Records []string `json:"records"`
		} `json:"recordsets"`
	}
	_ = json.Unmarshal(b, &out)
	res := make([]DNSRecord, 0, len(out.Recordsets))
	for _, r := range out.Recordsets {
		val := ""
		if len(r.Records) > 0 {
			val = strings.Trim(r.Records[0], `"`)
		}
		res = append(res, DNSRecord{ID: r.ID, Type: r.Type, Name: strings.TrimSuffix(r.Name, "."), Value: val, TTL: r.TTL})
	}
	return res, nil
}

func hwCreateRecord(client *http.Client, creds map[string]string, domain string, rec DNSRecord) (DNSRecord, error) {
	zid, err := hwFindZoneID(client, creds, domain)
	if err != nil {
		return rec, err
	}
	fqdn := fqdnFromSub(rec.Name, domain) + "."
	payload := map[string]any{
		"name":    fqdn,
		"type":    rec.Type,
		"ttl":     rec.TTL,
		"records": []string{hwQuoteTXT(rec.Type, rec.Value)},
	}
	b, err := hwRequest(client, creds, http.MethodPost, "/v2/zones/"+zid+"/recordsets", payload)
	if err != nil {
		return rec, err
	}
	var out struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(b, &out)
	rec.ID = out.ID
	return rec, nil
}

func hwUpdateRecord(client *http.Client, creds map[string]string, domain, recID string, rec DNSRecord) error {
	zid, err := hwFindZoneID(client, creds, domain)
	if err != nil {
		return err
	}
	payload := map[string]any{
		"ttl":     rec.TTL,
		"records": []string{hwQuoteTXT(rec.Type, rec.Value)},
	}
	_, err = hwRequest(client, creds, http.MethodPut, "/v2/zones/"+zid+"/recordsets/"+recID, payload)
	return err
}

func hwDeleteRecord(client *http.Client, creds map[string]string, domain, recID string) error {
	zid, err := hwFindZoneID(client, creds, domain)
	if err != nil {
		return err
	}
	_, err = hwRequest(client, creds, http.MethodDelete, "/v2/zones/"+zid+"/recordsets/"+recID, nil)
	return err
}

// ==================== 3. Porkbun API v3 ====================

func porkbunRequest(client *http.Client, creds map[string]string, endpointPath string, extra map[string]any) ([]byte, error) {
	ak := firstCred(creds, "apikey", "api_key")
	sk := firstCred(creds, "secretapikey", "secret_api_key", "secret_key")
	if ak == "" || sk == "" {
		return nil, errors.New("porkbun apikey and secretapikey required")
	}
	payload := map[string]any{"apikey": ak, "secretapikey": sk}
	for k, v := range extra {
		payload[k] = v
	}
	body, _ := json.Marshal(payload)
	req, err := http.NewRequest(http.MethodPost, "https://api.porkbun.com/api/json/v3"+endpointPath, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	var st struct {
		Status  string `json:"status"`
		Message string `json:"message"`
	}
	_ = json.Unmarshal(data, &st)
	if resp.StatusCode >= 400 || !strings.EqualFold(st.Status, "SUCCESS") {
		if st.Message != "" {
			return nil, fmt.Errorf("porkbun: %s", st.Message)
		}
		return nil, fmt.Errorf("porkbun HTTP %d: %s", resp.StatusCode, string(data))
	}
	return data, nil
}

func pbListZones(client *http.Client, creds map[string]string) ([]DNSZone, error) {
	b, err := porkbunRequest(client, creds, "/domain/listAll", nil)
	if err != nil {
		return nil, err
	}
	var out struct {
		Domains []struct {
			Domain string `json:"domain"`
			Status string `json:"status"`
		} `json:"domains"`
	}
	_ = json.Unmarshal(b, &out)
	res := make([]DNSZone, 0, len(out.Domains))
	for _, d := range out.Domains {
		res = append(res, DNSZone{ID: d.Domain, Name: d.Domain, Status: d.Status})
	}
	return res, nil
}

func pbListRecords(client *http.Client, creds map[string]string, domain, recType string) ([]DNSRecord, error) {
	b, err := porkbunRequest(client, creds, "/dns/retrieve/"+url.PathEscape(domain), nil)
	if err != nil {
		return nil, err
	}
	var out struct {
		Records []struct {
			ID      string `json:"id"`
			Name    string `json:"name"`
			Type    string `json:"type"`
			Content string `json:"content"`
			TTL     string `json:"ttl"`
			Prio    string `json:"prio"`
		} `json:"records"`
	}
	_ = json.Unmarshal(b, &out)
	res := make([]DNSRecord, 0, len(out.Records))
	for _, r := range out.Records {
		if recType != "" && !strings.EqualFold(r.Type, recType) {
			continue
		}
		ttl, _ := strconv.Atoi(r.TTL)
		prio, _ := strconv.Atoi(r.Prio)
		res = append(res, DNSRecord{ID: r.ID, Type: r.Type, Name: r.Name, Value: r.Content, TTL: ttl, Priority: prio})
	}
	return res, nil
}

func pbCreateRecord(client *http.Client, creds map[string]string, domain string, rec DNSRecord) (DNSRecord, error) {
	sub := splitSubDomain(rec.Name, domain)
	if sub == "@" {
		sub = ""
	}
	extra := map[string]any{
		"name":    sub,
		"type":    rec.Type,
		"content": rec.Value,
		"ttl":     strconv.Itoa(rec.TTL),
	}
	if rec.Priority > 0 {
		extra["prio"] = strconv.Itoa(rec.Priority)
	}
	b, err := porkbunRequest(client, creds, "/dns/create/"+url.PathEscape(domain), extra)
	if err != nil {
		return rec, err
	}
	var out struct {
		ID json.RawMessage `json:"id"`
	}
	_ = json.Unmarshal(b, &out)
	rec.ID = strings.Trim(string(out.ID), `"`)
	return rec, nil
}

func pbUpdateRecord(client *http.Client, creds map[string]string, domain, recID string, rec DNSRecord) error {
	sub := splitSubDomain(rec.Name, domain)
	if sub == "@" {
		sub = ""
	}
	extra := map[string]any{
		"name":    sub,
		"type":    rec.Type,
		"content": rec.Value,
		"ttl":     strconv.Itoa(rec.TTL),
	}
	if rec.Priority > 0 {
		extra["prio"] = strconv.Itoa(rec.Priority)
	}
	_, err := porkbunRequest(client, creds, "/dns/edit/"+url.PathEscape(domain)+"/"+url.PathEscape(recID), extra)
	return err
}

func pbDeleteRecord(client *http.Client, creds map[string]string, domain, recID string) error {
	_, err := porkbunRequest(client, creds, "/dns/delete/"+url.PathEscape(domain)+"/"+url.PathEscape(recID), nil)
	return err
}

// ==================== 4. AWS Route 53 (SigV4 + XML) ====================

func r53Request(client *http.Client, creds map[string]string, method, pathWithQuery string, xmlBody []byte) ([]byte, error) {
	ak := firstCred(creds, "access_key_id", "aws_access_key_id")
	sk := firstCred(creds, "secret_access_key", "aws_secret_access_key")
	if ak == "" || sk == "" {
		return nil, errors.New("route53 access_key_id and secret_access_key required")
	}
	const (
		host    = "route53.amazonaws.com"
		region  = "us-east-1"
		service = "route53"
	)
	fullURL := "https://" + host + pathWithQuery
	u, err := url.Parse(fullURL)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")
	payloadHash := sha256HexBytes(xmlBody)

	canonHeaders := fmt.Sprintf("host:%s\nx-amz-content-sha256:%s\nx-amz-date:%s\n", host, payloadHash, amzDate)
	signedHeaders := "host;x-amz-content-sha256;x-amz-date"
	canonReq := strings.Join([]string{
		method,
		u.EscapedPath(),
		u.RawQuery,
		canonHeaders,
		signedHeaders,
		payloadHash,
	}, "\n")
	credScope := fmt.Sprintf("%s/%s/%s/aws4_request", dateStamp, region, service)
	strToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		credScope,
		sha256HexBytes([]byte(canonReq)),
	}, "\n")
	kDate := hmacSHA256([]byte("AWS4"+sk), []byte(dateStamp))
	kRegion := hmacSHA256(kDate, []byte(region))
	kService := hmacSHA256(kRegion, []byte(service))
	kSigning := hmacSHA256(kService, []byte("aws4_request"))
	sig := hex.EncodeToString(hmacSHA256(kSigning, []byte(strToSign)))
	authHdr := fmt.Sprintf("AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s", ak, credScope, signedHeaders, sig)

	var reader io.Reader
	if len(xmlBody) > 0 {
		reader = bytes.NewReader(xmlBody)
	}
	req, err := http.NewRequest(method, fullURL, reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", authHdr)
	req.Header.Set("X-Amz-Date", amzDate)
	req.Header.Set("X-Amz-Content-Sha256", payloadHash)
	if len(xmlBody) > 0 {
		req.Header.Set("Content-Type", "application/xml")
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("route53 HTTP %d: %s", resp.StatusCode, string(data))
	}
	return data, nil
}

func r53ListZones(client *http.Client, creds map[string]string) ([]DNSZone, error) {
	b, err := r53Request(client, creds, http.MethodGet, "/2013-04-01/hostedzone", nil)
	if err != nil {
		return nil, err
	}
	var out struct {
		HostedZones []struct {
			ID   string `xml:"Id"`
			Name string `xml:"Name"`
		} `xml:"HostedZones>HostedZone"`
	}
	if err := xml.Unmarshal(b, &out); err != nil {
		return nil, err
	}
	res := make([]DNSZone, 0, len(out.HostedZones))
	for _, z := range out.HostedZones {
		id := strings.TrimPrefix(z.ID, "/hostedzone/")
		res = append(res, DNSZone{ID: id, Name: strings.TrimSuffix(z.Name, "."), Status: "active"})
	}
	return res, nil
}

func r53FindZoneID(client *http.Client, creds map[string]string, domain string) (string, error) {
	zones, err := r53ListZones(client, creds)
	if err != nil {
		return "", err
	}
	apex := strings.ToLower(apexDomain(domain))
	for _, z := range zones {
		if strings.EqualFold(z.Name, domain) || strings.EqualFold(z.Name, apex) {
			return z.ID, nil
		}
	}
	return "", fmt.Errorf("route53 hosted zone not found for %s", domain)
}

func r53ListRecords(client *http.Client, creds map[string]string, domain, recType string) ([]DNSRecord, error) {
	zid, err := r53FindZoneID(client, creds, domain)
	if err != nil {
		return nil, err
	}
	b, err := r53Request(client, creds, http.MethodGet, "/2013-04-01/hostedzone/"+zid+"/rrset?maxitems=300", nil)
	if err != nil {
		return nil, err
	}
	var out struct {
		RecordSets []struct {
			Name    string `xml:"Name"`
			Type    string `xml:"Type"`
			TTL     int    `xml:"TTL"`
			Records []struct {
				Value string `xml:"Value"`
			} `xml:"ResourceRecords>ResourceRecord"`
		} `xml:"ResourceRecordSets>ResourceRecordSet"`
	}
	if err := xml.Unmarshal(b, &out); err != nil {
		return nil, err
	}
	res := make([]DNSRecord, 0, len(out.RecordSets))
	for _, rs := range out.RecordSets {
		if recType != "" && !strings.EqualFold(rs.Type, recType) {
			continue
		}
		cleanName := strings.TrimSuffix(rs.Name, ".")
		val := ""
		if len(rs.Records) > 0 {
			val = strings.Trim(rs.Records[0].Value, `"`)
		}
		res = append(res, DNSRecord{
			ID:    rs.Type + "|" + cleanName,
			Type:  rs.Type,
			Name:  cleanName,
			Value: val,
			TTL:   rs.TTL,
		})
	}
	return res, nil
}

func r53ChangeRRSet(client *http.Client, creds map[string]string, domain, action string, rec DNSRecord) error {
	zid, err := r53FindZoneID(client, creds, domain)
	if err != nil {
		return err
	}
	fqdn := fqdnFromSub(rec.Name, domain) + "."
	val := hwQuoteTXT(rec.Type, rec.Value)
	var nameBuf, valBuf bytes.Buffer
	_ = xml.EscapeText(&nameBuf, []byte(fqdn))
	_ = xml.EscapeText(&valBuf, []byte(val))
	ttl := rec.TTL
	if ttl <= 0 {
		ttl = 60
	}
	xmlBody := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<ChangeResourceRecordSetsRequest xmlns="https://route53.amazonaws.com/doc/2013-04-01/">
  <ChangeBatch>
    <Changes>
      <Change>
        <Action>%s</Action>
        <ResourceRecordSet>
          <Name>%s</Name>
          <Type>%s</Type>
          <TTL>%d</TTL>
          <ResourceRecords>
            <ResourceRecord>
              <Value>%s</Value>
            </ResourceRecord>
          </ResourceRecords>
        </ResourceRecordSet>
      </Change>
    </Changes>
  </ChangeBatch>
</ChangeResourceRecordSetsRequest>`, action, nameBuf.String(), rec.Type, ttl, valBuf.String())
	_, err = r53Request(client, creds, http.MethodPost, "/2013-04-01/hostedzone/"+zid+"/rrset", []byte(xmlBody))
	return err
}

func r53CreateRecord(client *http.Client, creds map[string]string, domain string, rec DNSRecord) (DNSRecord, error) {
	if err := r53ChangeRRSet(client, creds, domain, "UPSERT", rec); err != nil {
		return rec, err
	}
	rec.ID = rec.Type + "|" + fqdnFromSub(rec.Name, domain)
	return rec, nil
}

func r53DeleteRecord(client *http.Client, creds map[string]string, domain, recID string) error {
	parts := strings.SplitN(recID, "|", 2)
	if len(parts) != 2 {
		return fmt.Errorf("invalid route53 record id: %s", recID)
	}
	recType, fqdn := parts[0], parts[1]
	existing, err := r53ListRecords(client, creds, domain, recType)
	if err != nil {
		return err
	}
	for _, r := range existing {
		if strings.EqualFold(r.Name, fqdn) {
			return r53ChangeRRSet(client, creds, domain, "DELETE", r)
		}
	}
	return nil
}
