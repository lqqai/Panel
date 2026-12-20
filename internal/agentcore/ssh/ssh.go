package sshmgr

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"database/sql"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"panel/internal/store"
	"panel/internal/vault"
)

type KeyItem struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Algorithm   string `json:"algorithm"`
	PublicKey   string `json:"public_key"`
	Fingerprint string `json:"fingerprint"`
	CreatedAt   int64  `json:"created_at"`
}

type HostItem struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	GroupName     string `json:"group_name"`
	Host          string `json:"host"`
	Port          int    `json:"port"`
	Username      string `json:"username"`
	AuthType      string `json:"auth_type"`
	SSHKeyID      string `json:"ssh_key_id"`
	HasPassword   bool   `json:"has_password"`
	LastConnected int64  `json:"last_connected_at"`
	Remark        string `json:"remark"`
}

type Manager struct {
	st *store.Store
}

func NewManager(st *store.Store) *Manager {
	return &Manager{st: st}
}

func (m *Manager) ListKeys() ([]KeyItem, error) {
	rows, err := m.st.DB.Query(`SELECT id, name, algorithm, public_key, fingerprint, created_at FROM ssh_keys ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []KeyItem
	for rows.Next() {
		var k KeyItem
		if rows.Scan(&k.ID, &k.Name, &k.Algorithm, &k.PublicKey, &k.Fingerprint, &k.CreatedAt) == nil {
			out = append(out, k)
		}
	}
	return out, nil
}

func (m *Manager) GenerateKey(name, algo string) (KeyItem, error) {
	if name == "" {
		name = "key-" + vault.RandomHex(3)
	}
	if algo == "" {
		algo = "ed25519"
	}
	var privPEM []byte
	var pub ssh.PublicKey
	var err error
	if algo == "rsa4096" {
		pk, gerr := rsa.GenerateKey(rand.Reader, 4096)
		if gerr != nil {
			return KeyItem{}, gerr
		}
		privPEM = pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(pk)})
		pub, err = ssh.NewPublicKey(&pk.PublicKey)
	} else {
		algo = "ed25519"
		pubKey, privKey, gerr := ed25519.GenerateKey(rand.Reader)
		if gerr != nil {
			return KeyItem{}, gerr
		}
		pb, perr := ssh.MarshalPrivateKey(privKey, "")
		if perr != nil {
			return KeyItem{}, perr
		}
		privPEM = pem.EncodeToMemory(pb)
		pub, err = ssh.NewPublicKey(pubKey)
	}
	if err != nil {
		return KeyItem{}, err
	}
	pubLine := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(pub)))
	fp := ssh.FingerprintSHA256(pub)
	privEnc, err := m.st.Vault.Encrypt(string(privPEM))
	if err != nil {
		return KeyItem{}, err
	}
	now := time.Now().Unix()
	id := "key_" + vault.RandomHex(6)
	_, err = m.st.DB.Exec(`INSERT INTO ssh_keys(id, name, algorithm, public_key, private_key_enc, fingerprint, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, id, name, algo, pubLine, privEnc, fp, now)
	return KeyItem{ID: id, Name: name, Algorithm: algo, PublicKey: pubLine, Fingerprint: fp, CreatedAt: now}, err
}

// ImportKey validates, encrypts, and stores an existing SSH private key PEM/OpenSSH key.
func (m *Manager) ImportKey(name, privateKeyPEM, passphrase string) (KeyItem, error) {
	privRaw := strings.TrimSpace(privateKeyPEM)
	if privRaw == "" {
		return KeyItem{}, errors.New("private_key is required")
	}
	var signer ssh.Signer
	var err error
	if passphrase != "" {
		signer, err = ssh.ParsePrivateKeyWithPassphrase([]byte(privRaw), []byte(passphrase))
	} else {
		signer, err = ssh.ParsePrivateKey([]byte(privRaw))
	}
	if err != nil {
		return KeyItem{}, fmt.Errorf("invalid SSH private key: %w", err)
	}
	if strings.TrimSpace(name) == "" {
		name = "imported-" + vault.RandomHex(3)
	}
	pub := signer.PublicKey()
	algo := strings.TrimPrefix(pub.Type(), "ssh-")
	if strings.HasPrefix(algo, "ecdsa-") {
		algo = "ecdsa"
	}
	pubLine := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(pub)))
	fp := ssh.FingerprintSHA256(pub)
	privEnc, err := m.st.Vault.Encrypt(privRaw)
	if err != nil {
		return KeyItem{}, err
	}
	passEnc := ""
	if passphrase != "" {
		if passEnc, err = m.st.Vault.Encrypt(passphrase); err != nil {
			return KeyItem{}, err
		}
	}
	now := time.Now().Unix()
	id := "key_" + vault.RandomHex(6)
	_, err = m.st.DB.Exec(`INSERT INTO ssh_keys(id, name, algorithm, public_key, private_key_enc, passphrase_enc, fingerprint, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, id, strings.TrimSpace(name), algo, pubLine, privEnc, passEnc, fp, now)
	return KeyItem{ID: id, Name: strings.TrimSpace(name), Algorithm: algo, PublicKey: pubLine, Fingerprint: fp, CreatedAt: now}, err
}

func (m *Manager) loadSignerByKeyID(keyID string) (ssh.Signer, error) {
	if strings.TrimSpace(keyID) == "" {
		return nil, errors.New("ssh_key_id is required")
	}
	var privEnc, passEnc string
	if err := m.st.DB.QueryRow(`SELECT private_key_enc, COALESCE(passphrase_enc,'') FROM ssh_keys WHERE id=?`, keyID).Scan(&privEnc, &passEnc); err != nil {
		return nil, fmt.Errorf("saved ssh key not found: %w", err)
	}
	priv, err := m.st.Vault.Decrypt(privEnc)
	if err != nil {
		return nil, fmt.Errorf("decrypt ssh key: %w", err)
	}
	pass := ""
	if passEnc != "" {
		pass, _ = m.st.Vault.Decrypt(passEnc)
	}
	if pass != "" {
		return ssh.ParsePrivateKeyWithPassphrase([]byte(priv), []byte(pass))
	}
	return ssh.ParsePrivateKey([]byte(priv))
}

// ErrKeyNotFound is returned when an SSH key record does not exist.
var ErrKeyNotFound = errors.New("ssh key not found")

// RevealPrivateKey decrypts and returns a stored SSH private key (and passphrase if present).
func (m *Manager) RevealPrivateKey(id string) (name, privateKey, passphrase string, err error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return "", "", "", ErrKeyNotFound
	}
	var privEnc, passEnc string
	if qerr := m.st.DB.QueryRow(`SELECT name, private_key_enc, COALESCE(passphrase_enc,'') FROM ssh_keys WHERE id=?`, id).Scan(&name, &privEnc, &passEnc); qerr != nil {
		if errors.Is(qerr, sql.ErrNoRows) {
			return "", "", "", ErrKeyNotFound
		}
		return "", "", "", qerr
	}
	priv, derr := m.st.Vault.Decrypt(privEnc)
	if derr != nil {
		return "", "", "", fmt.Errorf("decrypt ssh private key: %w", derr)
	}
	if strings.TrimSpace(priv) == "" {
		return "", "", "", errors.New("stored ssh private key is empty")
	}
	if passEnc != "" {
		if decPass, perr := m.st.Vault.Decrypt(passEnc); perr == nil {
			passphrase = decPass
		}
	}
	return name, priv, passphrase, nil
}

func resolveSSHHomeDir() (string, error) {
	if h := strings.TrimSpace(os.Getenv("HOME")); h != "" && filepath.IsAbs(h) {
		return h, nil
	}
	if u, err := user.Current(); err == nil {
		if h := strings.TrimSpace(u.HomeDir); h != "" && filepath.IsAbs(h) {
			return h, nil
		}
	}
	if runtime.GOOS == "linux" && os.Geteuid() == 0 {
		return "/root", nil
	}
	if h, err := os.UserHomeDir(); err == nil {
		h = strings.TrimSpace(h)
		if h != "" && filepath.IsAbs(h) {
			return h, nil
		}
	}
	return "", errors.New("cannot determine user home directory for authorized_keys")
}

func sshKeyCore(line string) string {
	fields := strings.Fields(line)
	if len(fields) >= 2 {
		return fields[0] + " " + fields[1]
	}
	return ""
}

func writeAuthorizedKeyToDir(homeDir, pub string) (string, error) {
	pub = strings.TrimSpace(pub)
	if pub == "" || strings.ContainsAny(pub, "\r\n") {
		return "", errors.New("invalid SSH public key: must be a single non-empty line")
	}
	if _, _, _, _, err := ssh.ParseAuthorizedKey([]byte(pub)); err != nil {
		return "", fmt.Errorf("invalid SSH public key: %w", err)
	}
	pubCore := sshKeyCore(pub)

	sshDir := filepath.Join(homeDir, ".ssh")
	if err := os.MkdirAll(sshDir, 0o700); err != nil {
		return "", err
	}
	_ = os.Chmod(sshDir, 0o700)

	akPath := filepath.Join(sshDir, "authorized_keys")
	existing, _ := os.ReadFile(akPath)
	for _, rawLine := range strings.Split(string(existing), "\n") {
		ln := strings.TrimSpace(rawLine)
		if ln == "" || strings.HasPrefix(ln, "#") {
			continue
		}
		if ln == pub || (pubCore != "" && sshKeyCore(ln) == pubCore) {
			_ = os.Chmod(akPath, 0o600)
			return akPath, nil
		}
	}

	f, err := os.OpenFile(akPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	var werr error
	if len(existing) > 0 && existing[len(existing)-1] != '\n' {
		_, werr = f.WriteString("\n")
	}
	if werr == nil {
		_, werr = f.WriteString(pub + "\n")
	}
	cerr := f.Close()
	if werr != nil {
		return "", werr
	}
	if cerr != nil {
		return "", cerr
	}
	_ = os.Chmod(akPath, 0o600)
	return akPath, nil
}

// GetPublicKey returns the stored OpenSSH public key line for the given key ID.
func (m *Manager) GetPublicKey(id string) (string, error) {
	var pub string
	if err := m.st.DB.QueryRow(`SELECT public_key FROM ssh_keys WHERE id=?`, strings.TrimSpace(id)).Scan(&pub); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", ErrKeyNotFound
		}
		return "", err
	}
	return strings.TrimSpace(pub), nil
}

// AuthorizePublicKey writes an OpenSSH public key line into the current user's ~/.ssh/authorized_keys.
func (m *Manager) AuthorizePublicKey(pub string) (string, error) {
	home, err := resolveSSHHomeDir()
	if err != nil {
		return "", err
	}
	return writeAuthorizedKeyToDir(home, pub)
}

func (m *Manager) AuthorizeKey(id string) (string, error) {
	pub, err := m.GetPublicKey(id)
	if err != nil {
		return "", err
	}
	return m.AuthorizePublicKey(pub)
}

func (m *Manager) DeleteKey(id string) error {
	_, err := m.st.DB.Exec(`DELETE FROM ssh_keys WHERE id=?`, id)
	return err
}

func (m *Manager) ListHosts() ([]HostItem, error) {
	rows, err := m.st.DB.Query(`SELECT id, name, group_name, host, port, username, auth_type, COALESCE(ssh_key_id,''), password_enc, last_connected_at, remark FROM ssh_hosts ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []HostItem
	for rows.Next() {
		var h HostItem
		var pwEnc string
		if rows.Scan(&h.ID, &h.Name, &h.GroupName, &h.Host, &h.Port, &h.Username, &h.AuthType, &h.SSHKeyID, &pwEnc, &h.LastConnected, &h.Remark) == nil {
			h.HasPassword = pwEnc != ""
			out = append(out, h)
		}
	}
	return out, nil
}

func normalizeHostAuthType(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "password":
		return "password", nil
	case "key":
		return "key", nil
	case "both":
		return "both", nil
	default:
		return "", fmt.Errorf("unsupported auth_type: %s (expected password|key|both)", raw)
	}
}

func (m *Manager) SaveHost(h HostItem, password string) (HostItem, error) {
	h.Host = strings.TrimSpace(h.Host)
	if h.Host == "" {
		return h, errors.New("host is required")
	}
	if strings.TrimSpace(h.Name) == "" {
		h.Name = h.Host
	}
	if h.Port <= 0 {
		h.Port = 22
	}
	if h.Username == "" {
		h.Username = "root"
	}
	authType, err := normalizeHostAuthType(h.AuthType)
	if err != nil {
		return h, err
	}
	h.AuthType = authType

	if (authType == "key" || authType == "both") && strings.TrimSpace(h.SSHKeyID) == "" {
		return h, errors.New("ssh_key_id is required for key / both authentication")
	}
	if authType == "password" {
		h.SSHKeyID = ""
	}

	var pwEnc string
	if authType == "password" || authType == "both" {
		if password != "" {
			pwEnc, err = m.st.Vault.Encrypt(password)
			if err != nil {
				return h, err
			}
		} else if h.ID != "" {
			_ = m.st.DB.QueryRow(`SELECT COALESCE(password_enc,'') FROM ssh_hosts WHERE id=?`, h.ID).Scan(&pwEnc)
		}
		if pwEnc == "" {
			return h, errors.New("password is required for password / both authentication")
		}
	}

	var keyRef any
	if h.SSHKeyID != "" {
		keyRef = h.SSHKeyID
	}
	now := time.Now().Unix()
	if h.ID == "" {
		h.ID = "host_" + vault.RandomHex(6)
		_, err = m.st.DB.Exec(`INSERT INTO ssh_hosts(id, name, group_name, host, port, username, auth_type, ssh_key_id, password_enc, remark, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			h.ID, h.Name, h.GroupName, h.Host, h.Port, h.Username, h.AuthType, keyRef, pwEnc, h.Remark, now, now)
		h.HasPassword = pwEnc != ""
		return h, err
	}
	_, err = m.st.DB.Exec(`UPDATE ssh_hosts SET name=?, group_name=?, host=?, port=?, username=?, auth_type=?, ssh_key_id=?, password_enc=?, remark=?, updated_at=? WHERE id=?`,
		h.Name, h.GroupName, h.Host, h.Port, h.Username, h.AuthType, keyRef, pwEnc, h.Remark, now, h.ID)
	h.HasPassword = pwEnc != ""
	return h, err
}

func (m *Manager) DeleteHost(id string) error {
	_, err := m.st.DB.Exec(`DELETE FROM ssh_hosts WHERE id=?`, id)
	return err
}

// GetHost returns metadata for a saved SSH host by ID.
func (m *Manager) GetHost(hostID string) (HostItem, error) {
	var h HostItem
	var pwEnc string
	err := m.st.DB.QueryRow(
		`SELECT id, name, group_name, host, port, username, auth_type, COALESCE(ssh_key_id,''), password_enc, last_connected_at, remark FROM ssh_hosts WHERE id=?`,
		hostID,
	).Scan(&h.ID, &h.Name, &h.GroupName, &h.Host, &h.Port, &h.Username, &h.AuthType, &h.SSHKeyID, &pwEnc, &h.LastConnected, &h.Remark)
	if err != nil {
		return HostItem{}, err
	}
	h.HasPassword = pwEnc != ""
	return h, nil
}

// CustomDialOpts holds transient SSH connection parameters that are never persisted.
type CustomDialOpts struct {
	Host       string
	Port       int
	Username   string
	AuthType   string // "password" | "key" | "saved_key" | "both"
	Password   string
	PrivateKey string
	Passphrase string
	SSHKeyID   string
}

func keyboardInteractivePassword(pw string) ssh.AuthMethod {
	return ssh.KeyboardInteractive(func(user, instruction string, questions []string, echos []bool) ([]string, error) {
		ans := make([]string, len(questions))
		for i := range questions {
			ans[i] = pw
		}
		return ans, nil
	})
}

func (m *Manager) buildAuthMethods(authType, keyID, rawPrivKey, passphrase, pw string) ([]ssh.AuthMethod, error) {
	mode := strings.ToLower(strings.TrimSpace(authType))
	if mode == "" {
		mode = "password"
	}
	var auths []ssh.AuthMethod

	loadKey := func() (ssh.Signer, error) {
		if strings.TrimSpace(rawPrivKey) != "" {
			if passphrase != "" {
				return ssh.ParsePrivateKeyWithPassphrase([]byte(strings.TrimSpace(rawPrivKey)), []byte(passphrase))
			}
			return ssh.ParsePrivateKey([]byte(strings.TrimSpace(rawPrivKey)))
		}
		return m.loadSignerByKeyID(keyID)
	}

	switch mode {
	case "password", "password_only":
		if pw == "" {
			return nil, errors.New("ssh password is required")
		}
		auths = append(auths, ssh.Password(pw), keyboardInteractivePassword(pw))
	case "key", "key_only", "saved_key":
		signer, err := loadKey()
		if err != nil {
			return nil, err
		}
		auths = append(auths, ssh.PublicKeys(signer))
	case "both":
		if strings.TrimSpace(rawPrivKey) != "" || strings.TrimSpace(keyID) != "" {
			signer, err := loadKey()
			if err != nil {
				return nil, err
			}
			auths = append(auths, ssh.PublicKeys(signer))
		}
		if pw != "" {
			auths = append(auths, ssh.Password(pw), keyboardInteractivePassword(pw))
		}
		if len(auths) == 0 {
			return nil, errors.New("at least a key or password is required for both mode")
		}
	default:
		return nil, fmt.Errorf("unsupported auth_type: %s", authType)
	}
	return auths, nil
}

// DialCustom opens an authenticated *ssh.Client using transient or saved-key credentials.
func (m *Manager) DialCustom(opts CustomDialOpts) (*ssh.Client, error) {
	host := strings.TrimSpace(opts.Host)
	if host == "" {
		return nil, errors.New("ssh host is required")
	}
	port := opts.Port
	if port <= 0 {
		port = 22
	}
	user := strings.TrimSpace(opts.Username)
	if user == "" {
		user = "root"
	}
	auths, err := m.buildAuthMethods(opts.AuthType, opts.SSHKeyID, opts.PrivateKey, opts.Passphrase, opts.Password)
	if err != nil {
		return nil, err
	}

	cfg := &ssh.ClientConfig{
		User:            user,
		Auth:            auths,
		HostKeyCallback: NewTOFUHostKeyCallback(m.st),
		Timeout:         12 * time.Second,
	}
	return ssh.Dial("tcp", net.JoinHostPort(host, fmt.Sprintf("%d", port)), cfg)
}

// DialHost opens an authenticated *ssh.Client to a saved host ID.
func (m *Manager) DialHost(hostID string) (*ssh.Client, error) {
	var host, user, authType, keyID, pwEnc string
	var port int
	err := m.st.DB.QueryRow(`SELECT host, port, username, auth_type, COALESCE(ssh_key_id,''), password_enc FROM ssh_hosts WHERE id=?`, hostID).
		Scan(&host, &port, &user, &authType, &keyID, &pwEnc)
	if err != nil {
		return nil, err
	}
	pw := ""
	if pwEnc != "" {
		pw, _ = m.st.Vault.Decrypt(pwEnc)
	}
	auths, err := m.buildAuthMethods(authType, keyID, "", "", pw)
	if err != nil {
		return nil, err
	}
	cfg := &ssh.ClientConfig{
		User:            user,
		Auth:            auths,
		HostKeyCallback: NewTOFUHostKeyCallback(m.st),
		Timeout:         10 * time.Second,
	}
	client, err := ssh.Dial("tcp", net.JoinHostPort(host, fmt.Sprintf("%d", port)), cfg)
	if err == nil {
		_, _ = m.st.DB.Exec(`UPDATE ssh_hosts SET last_connected_at=? WHERE id=?`, time.Now().Unix(), hostID)
	}
	return client, err
}

// RunOneShotWithOpts executes a single command on a remote host using password, key, or both auth modes.
func (m *Manager) RunOneShotWithOpts(opts CustomDialOpts, command string) (string, error) {
	client, err := m.DialCustom(opts)
	if err != nil {
		return "", err
	}
	defer client.Close()
	sess, err := client.NewSession()
	if err != nil {
		return "", err
	}
	defer sess.Close()
	out, err := sess.CombinedOutput(command)
	return string(out), err
}

// RunOneShot executes a single command on a host via raw password (in-memory only, never persisted).
func RunOneShot(st *store.Store, host, port, user, password, command string) (string, error) {
	p, _ := strconv.Atoi(port)
	if p <= 0 {
		p = 22
	}
	return NewManager(st).RunOneShotWithOpts(CustomDialOpts{
		Host:     host,
		Port:     p,
		Username: user,
		AuthType: "password",
		Password: password,
	}, command)
}
