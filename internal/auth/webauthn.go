package auth

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net/url"
	"strings"
	"sync"
	"time"

	"panel/internal/vault"
)

type webauthnChallenge struct {
	UserID    string
	Username  string
	RPID      string
	Purpose   string // "register" | "login"
	ExpiresAt time.Time
}

type WebAuthnCredential struct {
	ID           string `json:"id"`
	UserID       string `json:"user_id"`
	Name         string `json:"name"`
	CredentialID string `json:"credential_id"`
	Alg          int    `json:"alg"`
	SignCount    uint32 `json:"sign_count"`
	CreatedAt    int64  `json:"created_at"`
	LastUsedAt   int64  `json:"last_used_at"`
}

var (
	waMu         sync.Mutex
	waChallenges = make(map[string]webauthnChallenge)
)

func b64uEncode(b []byte) string {
	return base64.RawURLEncoding.EncodeToString(b)
}

func b64uDecode(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	if b, err := base64.RawURLEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	return base64.URLEncoding.DecodeString(s)
}

func storeChallenge(purpose, rpID, userID, username string) (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	ch := b64uEncode(buf)
	now := time.Now()
	waMu.Lock()
	for k, v := range waChallenges {
		if now.After(v.ExpiresAt) {
			delete(waChallenges, k)
		}
	}
	waChallenges[ch] = webauthnChallenge{
		UserID:    userID,
		Username:  username,
		RPID:      rpID,
		Purpose:   purpose,
		ExpiresAt: now.Add(5 * time.Minute),
	}
	waMu.Unlock()
	return ch, nil
}

func consumeChallenge(ch, purpose string) (webauthnChallenge, bool) {
	waMu.Lock()
	defer waMu.Unlock()
	rec, ok := waChallenges[ch]
	if !ok {
		return webauthnChallenge{}, false
	}
	delete(waChallenges, ch)
	if rec.Purpose != purpose || time.Now().After(rec.ExpiresAt) {
		return webauthnChallenge{}, false
	}
	return rec, true
}

// --- Minimal Pure-Go CBOR Decoder (sufficient for WebAuthn attestationObject & COSE keys) ---

type cborReader struct {
	data []byte
	pos  int
}

func (r *cborReader) readByte() (byte, error) {
	if r.pos >= len(r.data) {
		return 0, errors.New("cbor unexpected EOF")
	}
	b := r.data[r.pos]
	r.pos++
	return b, nil
}

func (r *cborReader) readUint(ai byte) (uint64, error) {
	switch {
	case ai < 24:
		return uint64(ai), nil
	case ai == 24:
		b, err := r.readByte()
		return uint64(b), err
	case ai == 25:
		if r.pos+2 > len(r.data) {
			return 0, errors.New("cbor short uint16")
		}
		v := binary.BigEndian.Uint16(r.data[r.pos : r.pos+2])
		r.pos += 2
		return uint64(v), nil
	case ai == 26:
		if r.pos+4 > len(r.data) {
			return 0, errors.New("cbor short uint32")
		}
		v := binary.BigEndian.Uint32(r.data[r.pos : r.pos+4])
		r.pos += 4
		return uint64(v), nil
	case ai == 27:
		if r.pos+8 > len(r.data) {
			return 0, errors.New("cbor short uint64")
		}
		v := binary.BigEndian.Uint64(r.data[r.pos : r.pos+8])
		r.pos += 8
		return v, nil
	default:
		return 0, errors.New("cbor unsupported length")
	}
}

func (r *cborReader) decode() (any, error) {
	b, err := r.readByte()
	if err != nil {
		return nil, err
	}
	major := b >> 5
	ai := b & 0x1f
	switch major {
	case 0: // uint
		u, err := r.readUint(ai)
		return int64(u), err
	case 1: // nint
		u, err := r.readUint(ai)
		return -1 - int64(u), err
	case 2: // bstr
		n, err := r.readUint(ai)
		if err != nil || int(n) < 0 || r.pos+int(n) > len(r.data) {
			return nil, errors.New("cbor invalid bstr")
		}
		cp := make([]byte, n)
		copy(cp, r.data[r.pos:r.pos+int(n)])
		r.pos += int(n)
		return cp, nil
	case 3: // tstr
		n, err := r.readUint(ai)
		if err != nil || int(n) < 0 || r.pos+int(n) > len(r.data) {
			return nil, errors.New("cbor invalid tstr")
		}
		s := string(r.data[r.pos : r.pos+int(n)])
		r.pos += int(n)
		return s, nil
	case 4: // array
		n, err := r.readUint(ai)
		if err != nil || n > 1024 {
			return nil, errors.New("cbor invalid array")
		}
		arr := make([]any, 0, n)
		for i := uint64(0); i < n; i++ {
			item, err := r.decode()
			if err != nil {
				return nil, err
			}
			arr = append(arr, item)
		}
		return arr, nil
	case 5: // map
		n, err := r.readUint(ai)
		if err != nil || n > 1024 {
			return nil, errors.New("cbor invalid map")
		}
		mp := make(map[any]any, n)
		for i := uint64(0); i < n; i++ {
			k, err := r.decode()
			if err != nil {
				return nil, err
			}
			v, err := r.decode()
			if err != nil {
				return nil, err
			}
			mp[k] = v
		}
		return mp, nil
	case 7:
		switch ai {
		case 20:
			return false, nil
		case 21:
			return true, nil
		case 22:
			return nil, nil
		}
	}
	return nil, fmt.Errorf("cbor unsupported major=%d ai=%d", major, ai)
}

func decodeCOSEPublicKey(coseBytes []byte) (crypto.PublicKey, int, string, error) {
	rd := &cborReader{data: coseBytes}
	raw, err := rd.decode()
	if err != nil {
		return nil, 0, "", err
	}
	mp, ok := raw.(map[any]any)
	if !ok {
		return nil, 0, "", errors.New("COSE key is not a CBOR map")
	}
	kty, _ := mp[int64(1)].(int64)
	alg, _ := mp[int64(3)].(int64)
	var pub crypto.PublicKey
	switch kty {
	case 2: // EC2 (P-256 / ES256)
		crv, _ := mp[int64(-1)].(int64)
		if crv != 1 {
			return nil, 0, "", errors.New("unsupported EC2 curve (expected P-256)")
		}
		xb, xok := mp[int64(-2)].([]byte)
		yb, yok := mp[int64(-3)].([]byte)
		if !xok || !yok || len(xb) == 0 || len(yb) == 0 {
			return nil, 0, "", errors.New("missing EC2 x/y coordinates")
		}
		pub = &ecdsa.PublicKey{
			Curve: elliptic.P256(),
			X:     new(big.Int).SetBytes(xb),
			Y:     new(big.Int).SetBytes(yb),
		}
		if alg == 0 {
			alg = -7
		}
	case 3: // RSA (RS256)
		nb, nok := mp[int64(-1)].([]byte)
		eb, eok := mp[int64(-2)].([]byte)
		if !nok || !eok || len(nb) == 0 || len(eb) == 0 {
			return nil, 0, "", errors.New("missing RSA n/e")
		}
		eVal := int(new(big.Int).SetBytes(eb).Int64())
		if eVal <= 1 {
			return nil, 0, "", errors.New("invalid RSA exponent")
		}
		pub = &rsa.PublicKey{
			N: new(big.Int).SetBytes(nb),
			E: eVal,
		}
		if alg == 0 {
			alg = -257
		}
	default:
		return nil, 0, "", fmt.Errorf("unsupported COSE key type %d", kty)
	}
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		return nil, 0, "", err
	}
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
	return pub, int(alg), string(pemBytes), nil
}

func parsePublicKeyPEM(pemStr string) (crypto.PublicKey, error) {
	blk, _ := pem.Decode([]byte(pemStr))
	if blk == nil {
		return nil, errors.New("invalid public key PEM")
	}
	return x509.ParsePKIXPublicKey(blk.Bytes)
}

func parseClientData(b64 string, wantType, origin string) (challenge string, raw []byte, err error) {
	raw, err = b64uDecode(b64)
	if err != nil {
		return "", nil, err
	}
	var cd struct {
		Type      string `json:"type"`
		Challenge string `json:"challenge"`
		Origin    string `json:"origin"`
	}
	if err := json.Unmarshal(raw, &cd); err != nil {
		return "", nil, err
	}
	if cd.Type != wantType {
		return "", nil, fmt.Errorf("unexpected clientData type %q", cd.Type)
	}
	if origin != "" && !strings.EqualFold(strings.TrimRight(cd.Origin, "/"), strings.TrimRight(origin, "/")) {
		return "", nil, fmt.Errorf("origin mismatch: got %q want %q", cd.Origin, origin)
	}
	return cd.Challenge, raw, nil
}

func verifyAuthDataRPAndFlags(authData []byte, rpID string, requireAT bool) (signCount uint32, rest []byte, err error) {
	if len(authData) < 37 {
		return 0, nil, errors.New("authenticatorData too short")
	}
	wantHash := sha256.Sum256([]byte(rpID))
	for i := 0; i < 32; i++ {
		if authData[i] != wantHash[i] {
			return 0, nil, errors.New("rpIdHash mismatch")
		}
	}
	flags := authData[32]
	if flags&0x01 == 0 {
		return 0, nil, errors.New("user present flag not set")
	}
	if requireAT && flags&0x40 == 0 {
		return 0, nil, errors.New("attested credential data missing")
	}
	signCount = binary.BigEndian.Uint32(authData[33:37])
	return signCount, authData[37:], nil
}

// ExtractRPID returns the hostname suitable as WebAuthn rpId from an Origin URL or Host header.
func ExtractRPID(originOrHost string) string {
	s := strings.TrimSpace(originOrHost)
	if u, err := url.Parse(s); err == nil && u.Hostname() != "" {
		return u.Hostname()
	}
	if h, _, ok := strings.Cut(s, ":"); ok && h != "" {
		return h
	}
	return s
}

func (a *Service) BeginPasskeyRegistration(userID, username, rpID string) (map[string]any, error) {
	ch, err := storeChallenge("register", rpID, userID, username)
	if err != nil {
		return nil, err
	}
	var exclude []map[string]any
	rows, err := a.st.DB.Query(`SELECT credential_id FROM webauthn_credentials WHERE user_id=?`, userID)
	if err == nil {
		for rows.Next() {
			var cid string
			if rows.Scan(&cid) == nil {
				exclude = append(exclude, map[string]any{"type": "public-key", "id": cid})
			}
		}
		_ = rows.Close()
	}
	return map[string]any{
		"challenge": ch,
		"rp":        map[string]string{"name": "Panel", "id": rpID},
		"user": map[string]string{
			"id":          b64uEncode([]byte(userID)),
			"name":        username,
			"displayName": username,
		},
		"pubKeyCredParams": []map[string]any{
			{"type": "public-key", "alg": -7},
			{"type": "public-key", "alg": -257},
		},
		"timeout":            60000,
		"attestation":        "none",
		"excludeCredentials": exclude,
		"authenticatorSelection": map[string]any{
			"residentKey":      "preferred",
			"userVerification": "preferred",
		},
	}, nil
}

func (a *Service) FinishPasskeyRegistration(userID, name, origin, clientDataB64, attestationObjB64 string, transports []string) (WebAuthnCredential, error) {
	chStr, _, err := parseClientData(clientDataB64, "webauthn.create", origin)
	if err != nil {
		return WebAuthnCredential{}, err
	}
	rec, ok := consumeChallenge(chStr, "register")
	if !ok || rec.UserID != userID {
		return WebAuthnCredential{}, errors.New("invalid or expired registration challenge")
	}
	attBytes, err := b64uDecode(attestationObjB64)
	if err != nil {
		return WebAuthnCredential{}, err
	}
	rd := &cborReader{data: attBytes}
	decoded, err := rd.decode()
	if err != nil {
		return WebAuthnCredential{}, err
	}
	attMap, ok := decoded.(map[any]any)
	if !ok {
		return WebAuthnCredential{}, errors.New("invalid attestationObject")
	}
	authData, ok := attMap["authData"].([]byte)
	if !ok {
		return WebAuthnCredential{}, errors.New("attestationObject missing authData")
	}
	signCount, rest, err := verifyAuthDataRPAndFlags(authData, rec.RPID, true)
	if err != nil {
		return WebAuthnCredential{}, err
	}
	if len(rest) < 18 {
		return WebAuthnCredential{}, errors.New("attested credential data too short")
	}
	credIDLen := int(binary.BigEndian.Uint16(rest[16:18]))
	if 18+credIDLen > len(rest) {
		return WebAuthnCredential{}, errors.New("credential ID truncated")
	}
	credID := rest[18 : 18+credIDLen]
	coseBytes := rest[18+credIDLen:]
	_, alg, pubPEM, err := decodeCOSEPublicKey(coseBytes)
	if err != nil {
		return WebAuthnCredential{}, err
	}

	cidStr := b64uEncode(credID)
	name = strings.TrimSpace(name)
	if name == "" {
		name = "Passkey " + time.Now().Format("01-02")
	}
	trJSON, _ := json.Marshal(transports)
	id := "pk_" + vault.RandomHex(8)
	now := time.Now().Unix()
	_, err = a.st.DB.Exec(`INSERT INTO webauthn_credentials(id, user_id, name, credential_id, public_key_pem, alg, sign_count, transports_json, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, userID, name, cidStr, pubPEM, alg, signCount, string(trJSON), now)
	if err != nil {
		return WebAuthnCredential{}, err
	}
	return WebAuthnCredential{
		ID: id, UserID: userID, Name: name, CredentialID: cidStr, Alg: alg, SignCount: signCount, CreatedAt: now,
	}, nil
}

func (a *Service) BeginPasskeyLogin(username, rpID string) (map[string]any, error) {
	ch, err := storeChallenge("login", rpID, "", strings.TrimSpace(username))
	if err != nil {
		return nil, err
	}
	var allow []map[string]any
	if strings.TrimSpace(username) != "" {
		rows, err := a.st.DB.Query(`SELECT c.credential_id FROM webauthn_credentials c JOIN users u ON u.id=c.user_id WHERE u.username=?`, strings.TrimSpace(username))
		if err == nil {
			for rows.Next() {
				var cid string
				if rows.Scan(&cid) == nil {
					allow = append(allow, map[string]any{"type": "public-key", "id": cid})
				}
			}
			_ = rows.Close()
		}
	}
	return map[string]any{
		"challenge":        ch,
		"rpId":             rpID,
		"timeout":          60000,
		"userVerification": "preferred",
		"allowCredentials": allow,
	}, nil
}

func (a *Service) FinishPasskeyLogin(origin, credentialIDB64, clientDataB64, authDataB64, sigB64, ip, ua string) (LoginResult, error) {
	chStr, clientDataRaw, err := parseClientData(clientDataB64, "webauthn.get", origin)
	if err != nil {
		return LoginResult{}, err
	}
	rec, ok := consumeChallenge(chStr, "login")
	if !ok {
		return LoginResult{}, errors.New("invalid or expired passkey challenge")
	}
	authData, err := b64uDecode(authDataB64)
	if err != nil {
		return LoginResult{}, err
	}
	sig, err := b64uDecode(sigB64)
	if err != nil {
		return LoginResult{}, err
	}
	signCount, _, err := verifyAuthDataRPAndFlags(authData, rec.RPID, false)
	if err != nil {
		return LoginResult{}, err
	}

	var pkID, userID, username, role, pubPEM string
	var storedCount uint32
	if err := a.st.DB.QueryRow(`SELECT c.id, c.user_id, u.username, COALESCE(NULLIF(u.role,''),'admin'), c.public_key_pem, c.sign_count
		FROM webauthn_credentials c JOIN users u ON u.id=c.user_id WHERE c.credential_id=?`, strings.TrimSpace(credentialIDB64)).
		Scan(&pkID, &userID, &username, &role, &pubPEM, &storedCount); err != nil {
		return LoginResult{}, errors.New("passkey not registered")
	}
	if rec.Username != "" && !strings.EqualFold(rec.Username, username) {
		return LoginResult{}, errors.New("passkey user mismatch")
	}

	pub, err := parsePublicKeyPEM(pubPEM)
	if err != nil {
		return LoginResult{}, err
	}
	cdHash := sha256.Sum256(clientDataRaw)
	signed := make([]byte, 0, len(authData)+len(cdHash))
	signed = append(signed, authData...)
	signed = append(signed, cdHash[:]...)
	digest := sha256.Sum256(signed)

	switch k := pub.(type) {
	case *ecdsa.PublicKey:
		if !ecdsa.VerifyASN1(k, digest[:], sig) {
			return LoginResult{}, errors.New("invalid passkey signature")
		}
	case *rsa.PublicKey:
		if err := rsa.VerifyPKCS1v15(k, crypto.SHA256, digest[:], sig); err != nil {
			return LoginResult{}, errors.New("invalid passkey signature")
		}
	default:
		return LoginResult{}, errors.New("unsupported passkey key type")
	}
	if storedCount > 0 && signCount > 0 && signCount <= storedCount {
		return LoginResult{}, errors.New("passkey signCount rollback detected")
	}

	now := time.Now().Unix()
	_, _ = a.st.DB.Exec(`UPDATE webauthn_credentials SET sign_count=?, last_used_at=? WHERE id=?`, signCount, now, pkID)
	_, _ = a.st.DB.Exec(`UPDATE users SET last_login_at=?, last_login_ip=?, failed_attempts=0, locked_until=0 WHERE id=?`, now, ip, userID)
	tok, err := a.createSession(userID, ip, ua)
	if err != nil {
		return LoginResult{}, err
	}
	return LoginResult{
		Token:    tok,
		Username: username,
	}, nil
}

func (a *Service) ListPasskeys(userID string) ([]WebAuthnCredential, error) {
	rows, err := a.st.DB.Query(`SELECT id, user_id, name, credential_id, alg, sign_count, created_at, last_used_at FROM webauthn_credentials WHERE user_id=? ORDER BY created_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]WebAuthnCredential, 0)
	for rows.Next() {
		var c WebAuthnCredential
		if rows.Scan(&c.ID, &c.UserID, &c.Name, &c.CredentialID, &c.Alg, &c.SignCount, &c.CreatedAt, &c.LastUsedAt) == nil {
			out = append(out, c)
		}
	}
	return out, nil
}

func (a *Service) DeletePasskey(userID, id string) error {
	_, err := a.st.DB.Exec(`DELETE FROM webauthn_credentials WHERE user_id=? AND id=?`, userID, id)
	return err
}
