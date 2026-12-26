package auth

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"testing"

	"panel/internal/store"
	"panel/internal/vault"
)

func encodeCBORBytes(b []byte) []byte {
	var out []byte
	if len(b) < 24 {
		out = append(out, byte(0x40|len(b)))
	} else {
		out = append(out, 0x58, byte(len(b)))
	}
	return append(out, b...)
}

func encodeCBORText(s string) []byte {
	out := []byte{byte(0x60 | len(s))}
	return append(out, []byte(s)...)
}

func encodeCBORInt(v int64) []byte {
	if v >= 0 {
		return []byte{byte(v)}
	}
	return []byte{byte(0x20 | (-1 - v))}
}

func TestWebAuthnES256RoundTripAndSecurity(t *testing.T) {
	t.Setenv("PANEL_INIT_PASS", "PasskeyTest123!")
	dir := t.TempDir()
	v, err := vault.LoadOrInit(dir)
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(dir, v)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	svc := NewService(st)

	var userID string
	if err := st.DB.QueryRow(`SELECT id FROM users WHERE username='admin' LIMIT 1`).Scan(&userID); err != nil {
		t.Fatal(err)
	}

	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	xBytes := make([]byte, 32)
	yBytes := make([]byte, 32)
	priv.X.FillBytes(xBytes)
	priv.Y.FillBytes(yBytes)

	// Encode COSE EC2 P-256 map: {1:2, 3:-7, -1:1, -2:x, -3:y}
	var cose []byte
	cose = append(cose, 0xa5)
	cose = append(cose, encodeCBORInt(1)...)
	cose = append(cose, encodeCBORInt(2)...)
	cose = append(cose, encodeCBORInt(3)...)
	cose = append(cose, encodeCBORInt(-7)...)
	cose = append(cose, encodeCBORInt(-1)...)
	cose = append(cose, encodeCBORInt(1)...)
	cose = append(cose, encodeCBORInt(-2)...)
	cose = append(cose, encodeCBORBytes(xBytes)...)
	cose = append(cose, encodeCBORInt(-3)...)
	cose = append(cose, encodeCBORBytes(yBytes)...)

	rpID := "panel.example.com"
	origin := "https://panel.example.com"
	regOpts, err := svc.BeginPasskeyRegistration(userID, "admin", rpID)
	if err != nil {
		t.Fatal(err)
	}
	regChallenge := regOpts["challenge"].(string)

	rpHash := sha256.Sum256([]byte(rpID))
	credID := []byte("test-cred-id-001")
	var authData []byte
	authData = append(authData, rpHash[:]...)
	authData = append(authData, 0x41) // UP | AT
	var cnt [4]byte
	binary.BigEndian.PutUint32(cnt[:], 1)
	authData = append(authData, cnt[:]...)
	authData = append(authData, make([]byte, 16)...) // AAGUID
	var cidLen [2]byte
	binary.BigEndian.PutUint16(cidLen[:], uint16(len(credID)))
	authData = append(authData, cidLen[:]...)
	authData = append(authData, credID...)
	authData = append(authData, cose...)

	// attestationObject = {"fmt":"none","authData":bstr}
	var att []byte
	att = append(att, 0xa2)
	att = append(att, encodeCBORText("fmt")...)
	att = append(att, encodeCBORText("none")...)
	att = append(att, encodeCBORText("authData")...)
	att = append(att, 0x58, byte(len(authData)))
	att = append(att, authData...)

	regCD, _ := json.Marshal(map[string]string{
		"type":      "webauthn.create",
		"challenge": regChallenge,
		"origin":    origin,
	})
	cred, err := svc.FinishPasskeyRegistration(userID, "iPhone Test", origin, b64uEncode(regCD), b64uEncode(att), []string{"internal"})
	if err != nil {
		t.Fatalf("registration failed: %v", err)
	}
	if cred.Name != "iPhone Test" {
		t.Fatalf("unexpected cred: %+v", cred)
	}

	// Assertion login round-trip
	loginOpts, err := svc.BeginPasskeyLogin("admin", rpID)
	if err != nil {
		t.Fatal(err)
	}
	loginCh := loginOpts["challenge"].(string)
	loginCD, _ := json.Marshal(map[string]string{
		"type":      "webauthn.get",
		"challenge": loginCh,
		"origin":    origin,
	})
	var assertAuth []byte
	assertAuth = append(assertAuth, rpHash[:]...)
	assertAuth = append(assertAuth, 0x01) // UP
	binary.BigEndian.PutUint32(cnt[:], 2)
	assertAuth = append(assertAuth, cnt[:]...)

	cdHash := sha256.Sum256(loginCD)
	signed := append(append([]byte{}, assertAuth...), cdHash[:]...)
	digest := sha256.Sum256(signed)
	sig, err := ecdsa.SignASN1(rand.Reader, priv, digest[:])
	if err != nil {
		t.Fatal(err)
	}

	res, err := svc.FinishPasskeyLogin(origin, b64uEncode(credID), b64uEncode(loginCD), b64uEncode(assertAuth), b64uEncode(sig), "1.2.3.4", "test-ua")
	if err != nil {
		t.Fatalf("passkey login failed: %v", err)
	}
	if res.Token == "" || res.Username != "admin" {
		t.Fatalf("unexpected login result: %+v", res)
	}

	// Tampered signature must fail
	loginOpts2, _ := svc.BeginPasskeyLogin("admin", rpID)
	loginCD2, _ := json.Marshal(map[string]string{
		"type":      "webauthn.get",
		"challenge": loginOpts2["challenge"].(string),
		"origin":    origin,
	})
	badSig := append([]byte{}, sig...)
	badSig[0] ^= 0xff
	if _, err := svc.FinishPasskeyLogin(origin, b64uEncode(credID), b64uEncode(loginCD2), b64uEncode(assertAuth), b64uEncode(badSig), "1.2.3.4", "test-ua"); err == nil {
		t.Fatal("expected tampered signature to be rejected")
	}
}
