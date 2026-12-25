package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
)

const Version = "1.2.2"

type Config struct {
	Port         int    `json:"port"`
	BasePath     string `json:"base_path"`
	Username     string `json:"username"`
	Salt         string `json:"salt"`
	PassHash     string `json:"pass_hash"`
	TLS          bool   `json:"tls"`
	CertFile     string `json:"cert_file,omitempty"`
	KeyFile      string `json:"key_file,omitempty"`
	SessionHours int    `json:"session_hours"`
	NoTerminal   bool   `json:"no_terminal,omitempty"`
	TgToken      string `json:"telegram_token,omitempty"`
	TgAdmin      int64  `json:"telegram_admin,omitempty"`
	TgLang       string `json:"telegram_lang,omitempty"`
	PassIter     int    `json:"pass_iter,omitempty"` // 0 = legacy 150000
}

func configDir() string {
	if d := os.Getenv("GORDAN_DIR"); d != "" {
		return d
	}
	return "/etc/gordan-manage"
}

func configPath() string { return filepath.Join(configDir(), "config.json") }

func loadConfig() (*Config, error) {
	b, err := os.ReadFile(configPath())
	if err != nil {
		return nil, err
	}
	var c Config
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, err
	}
	if c.SessionHours <= 0 {
		c.SessionHours = 24
	}
	return &c, nil
}

func saveConfig(c *Config) error {
	if err := os.MkdirAll(configDir(), 0o700); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(c, "", "  ")
	tmp := configPath() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, configPath())
}

const alnum = "abcdefghijkmnopqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"
const lowerNum = "abcdefghijkmnopqrstuvwxyz23456789"

func randFrom(set string, n int) string {
	out := make([]byte, n)
	for i := range out {
		v, _ := rand.Int(rand.Reader, big.NewInt(int64(len(set))))
		out[i] = set[v.Int64()]
	}
	return string(out)
}

func randStr(n int) string { return randFrom(alnum, n) }

// pbkdf2 (HMAC-SHA256), implemented here so the project needs no external modules.
func pbkdf2(pass, salt []byte, iter, keyLen int) []byte {
	prf := hmac.New(sha256.New, pass)
	hLen := prf.Size()
	blocks := (keyLen + hLen - 1) / hLen
	var dk []byte
	buf := make([]byte, 4)
	for b := 1; b <= blocks; b++ {
		prf.Reset()
		prf.Write(salt)
		buf[0], buf[1], buf[2], buf[3] = byte(b>>24), byte(b>>16), byte(b>>8), byte(b)
		prf.Write(buf)
		u := prf.Sum(nil)
		t := append([]byte(nil), u...)
		for i := 1; i < iter; i++ {
			prf.Reset()
			prf.Write(u)
			u = prf.Sum(u[:0])
			for j := range t {
				t[j] ^= u[j]
			}
		}
		dk = append(dk, t...)
	}
	return dk[:keyLen]
}

const (
	pbkdfIter       = 600000
	legacyPbkdfIter = 150000
)

func (c *Config) setPassword(p string) {
	salt := make([]byte, 16)
	rand.Read(salt)
	c.Salt = hex.EncodeToString(salt)
	c.PassIter = pbkdfIter
	c.PassHash = hex.EncodeToString(pbkdf2([]byte(p), salt, pbkdfIter, 32))
}

func (c *Config) checkPassword(p string) bool {
	salt, err := hex.DecodeString(c.Salt)
	if err != nil {
		salt = []byte{}
	}
	iter := c.PassIter
	if iter <= 0 {
		iter = legacyPbkdfIter
	}
	got := hex.EncodeToString(pbkdf2([]byte(p), salt, iter, 32))
	return subtle.ConstantTimeCompare([]byte(got), []byte(c.PassHash)) == 1
}

func portFree(p int) bool {
	l, err := net.Listen("tcp", fmt.Sprintf(":%d", p))
	if err != nil {
		return false
	}
	l.Close()
	return true
}

func pickPort() int {
	for i := 0; i < 60; i++ {
		v, _ := rand.Int(rand.Reader, big.NewInt(40000))
		p := 20000 + int(v.Int64())
		if portFree(p) {
			return p
		}
	}
	return 47000
}

// newConfig returns a fresh config and the plain-text password (shown once).
func newConfig() (*Config, string) {
	pass := randStr(14)
	c := &Config{
		Port:         pickPort(),
		BasePath:     randFrom(lowerNum, 16),
		Username:     randStr(10),
		TLS:          true,
		SessionHours: 24,
	}
	c.setPassword(pass)
	return c, pass
}
