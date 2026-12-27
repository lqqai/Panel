package auth

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"
)

// LDAPSimpleBind performs a pure-Go LDAPv3 Simple Bind (RFC 4511) over ldap:// or ldaps://.
// No external CGO or third-party LDAP dependency is required.
func LDAPSimpleBind(ldapURL, userDN, password string) error {
	if strings.TrimSpace(password) == "" {
		return errors.New("empty password rejected for LDAP simple bind")
	}
	u, err := url.Parse(strings.TrimSpace(ldapURL))
	if err != nil {
		return err
	}
	host := u.Host
	if host == "" {
		return errors.New("invalid ldap_url")
	}
	if _, _, serr := net.SplitHostPort(host); serr != nil {
		if strings.EqualFold(u.Scheme, "ldaps") {
			host = net.JoinHostPort(host, "636")
		} else {
			host = net.JoinHostPort(host, "389")
		}
	}
	var conn net.Conn
	if strings.EqualFold(u.Scheme, "ldaps") {
		d := &net.Dialer{Timeout: 8 * time.Second}
		conn, err = tls.DialWithDialer(d, "tcp", host, &tls.Config{MinVersion: tls.VersionTLS12})
	} else {
		conn, err = net.DialTimeout("tcp", host, 8*time.Second)
	}
	if err != nil {
		return fmt.Errorf("ldap connect: %w", err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))

	msg := EncodeLDAPBindRequest(1, userDN, password)
	if _, err := conn.Write(msg); err != nil {
		return fmt.Errorf("ldap write: %w", err)
	}
	buf := make([]byte, 1024)
	n, err := conn.Read(buf)
	if err != nil || n < 7 {
		return errors.New("ldap read bind response failed")
	}
	return ParseLDAPBindResponse(buf[:n])
}

func berLen(l int) []byte {
	if l < 0x80 {
		return []byte{byte(l)}
	}
	if l <= 0xff {
		return []byte{0x81, byte(l)}
	}
	return []byte{0x82, byte(l >> 8), byte(l)}
}

func berTLV(tag byte, val []byte) []byte {
	out := make([]byte, 0, 1+4+len(val))
	out = append(out, tag)
	out = append(out, berLen(len(val))...)
	out = append(out, val...)
	return out
}

// EncodeLDAPBindRequest builds an ASN.1 BER encoded LDAPv3 BindRequest.
func EncodeLDAPBindRequest(msgID int, dn, password string) []byte {
	ver := berTLV(0x02, []byte{0x03}) // LDAPv3
	dnOct := berTLV(0x04, []byte(dn))
	pwCtx := berTLV(0x80, []byte(password)) // simple auth [0]
	bindPayload := append(append(ver, dnOct...), pwCtx...)
	bindReq := berTLV(0x60, bindPayload) // [APPLICATION 0] BindRequest
	idTLV := berTLV(0x02, []byte{byte(msgID)})
	return berTLV(0x30, append(idTLV, bindReq...))
}

// ParseLDAPBindResponse checks the LDAPResult resultCode inside a BindResponse.
func ParseLDAPBindResponse(resp []byte) error {
	// Locate [APPLICATION 1] BindResponse (tag 0x61) and its first ENUMERATED (tag 0x0a).
	for i := 0; i < len(resp)-3; i++ {
		if resp[i] == 0x61 {
			for j := i + 2; j < len(resp)-2; j++ {
				if resp[j] == 0x0a && resp[j+1] == 0x01 {
					code := resp[j+2]
					if code == 0 {
						return nil
					}
					return fmt.Errorf("ldap bind rejected (resultCode=%d)", code)
				}
			}
		}
	}
	return errors.New("invalid LDAP BindResponse")
}
