package deploy

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"

	"golang.org/x/crypto/ssh"
)

// GenerateDeployKey creates an Ed25519 OpenSSH key pair for per-project Git deploy access.
func GenerateDeployKey(comment string) (privPEM, pubOpenSSH string, err error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", "", err
	}
	block, err := ssh.MarshalPrivateKey(priv, comment)
	if err != nil {
		return "", "", err
	}
	sshPub, err := ssh.NewPublicKey(pub)
	if err != nil {
		return "", "", err
	}
	pubStr := string(ssh.MarshalAuthorizedKey(sshPub))
	if comment != "" {
		pubStr = pubStr[:len(pubStr)-1] + " " + comment + "\n"
	}
	return string(pem.EncodeToMemory(block)), pubStr, nil
}
