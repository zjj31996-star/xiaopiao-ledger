package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/zjj31996-star/xiaopiao-ledger/internal/db"
)

const (
	CookieName      = "xp_token"
	settingPassHash = "auth_password_hash"
	hashRounds      = 60000
)

type DeviceToken struct {
	ID         int64  `json:"id"`
	DeviceName string `json:"device_name"`
	CreatedAt  string `json:"created_at"`
	LastUsedAt string `json:"last_used_at"`
	IsCurrent  bool   `json:"is_current"`
}

type Manager struct {
	store      *db.Store
	envPass    string
	rateMu     sync.Mutex
	attempts   map[string][]time.Time
}

func NewManager(store *db.Store) *Manager {
	return &Manager{
		store:    store,
		envPass:  strings.TrimSpace(os.Getenv("XIAOPIAO_MASTER_PASS")),
		attempts: make(map[string][]time.Time),
	}
}

// AuthRequired reports whether login protection is enabled via env var or saved password.
func (m *Manager) AuthRequired() bool {
	if m.envPass != "" {
		return true
	}
	stored, err := m.store.GetSetting(settingPassHash)
	return err == nil && stored != ""
}

func (m *Manager) EnvPassLocked() bool {
	return m.envPass != ""
}

func hashPassword(password, saltHex string) string {
	salt, _ := hex.DecodeString(saltHex)
	// Pure standard-library iterated HMAC-SHA256 key derivation (zero external deps).
	mac := hmac.New(sha256.New, []byte(password))
	mac.Write(salt)
	dk := mac.Sum(nil)
	for i := 1; i < hashRounds; i++ {
		mac.Reset()
		mac.Write(dk)
		mac.Write(salt)
		dk = mac.Sum(dk[:0])
	}
	return saltHex + "$" + hex.EncodeToString(dk)
}

func verifyStoredHash(password, stored string) bool {
	parts := strings.SplitN(stored, "$", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return false
	}
	cand := hashPassword(password, parts[0])
	return subtle.ConstantTimeCompare([]byte(cand), []byte(stored)) == 1
}

func (m *Manager) VerifyPassword(password string) bool {
	if m.envPass != "" {
		return subtle.ConstantTimeCompare([]byte(password), []byte(m.envPass)) == 1
	}
	stored, err := m.store.GetSetting(settingPassHash)
	if err != nil || stored == "" {
		return true
	}
	return verifyStoredHash(password, stored)
}

func (m *Manager) SetPassword(currentPass, newPass string) error {
	if m.envPass != "" {
		return errors.New("当前由服务器环境变量 XIAOPIAO_MASTER_PASS 接管口令，请在服务器 .env 中修改")
	}
	if m.AuthRequired() && !m.VerifyPassword(currentPass) {
		return errors.New("当前口令不正确")
	}
	newPass = strings.TrimSpace(newPass)
	if newPass == "" {
		// Allow clearing password explicitly if current password verified
		return m.store.SetSetting(settingPassHash, "")
	}
	if len(newPass) < 4 {
		return errors.New("口令长度至少 4 位")
	}
	salt := make([]byte, 16)
	_, _ = rand.Read(salt)
	return m.store.SetSetting(settingPassHash, hashPassword(newPass, hex.EncodeToString(salt)))
}

func sha256Hex(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func (m *Manager) IssueToken(deviceName string) (string, error) {
	deviceName = strings.TrimSpace(deviceName)
	if deviceName == "" {
		deviceName = "我的设备"
	}
	if len([]rune(deviceName)) > 40 {
		deviceName = string([]rune(deviceName)[:40])
	}
	rawBytes := make([]byte, 32)
	if _, err := rand.Read(rawBytes); err != nil {
		return "", err
	}
	token := "xp_" + hex.EncodeToString(rawBytes)
	hash := sha256Hex(token)
	now := db.NowISO()
	_, err := m.store.SQL.Exec(
		`INSERT INTO auth_tokens(token_hash, device_name, created_at, last_used_at) VALUES(?, ?, ?, ?)`,
		hash, deviceName, now, now,
	)
	if err != nil {
		return "", err
	}
	return token, nil
}

func (m *Manager) ExtractToken(r *http.Request) string {
	if h := strings.TrimSpace(r.Header.Get("Authorization")); strings.HasPrefix(strings.ToLower(h), "bearer ") {
		return strings.TrimSpace(h[7:])
	}
	if h := strings.TrimSpace(r.Header.Get("X-Device-Token")); h != "" {
		return h
	}
	if c, err := r.Cookie(CookieName); err == nil && strings.TrimSpace(c.Value) != "" {
		return strings.TrimSpace(c.Value)
	}
	return ""
}

func (m *Manager) ValidateToken(token string) (int64, bool) {
	if token == "" {
		return 0, false
	}
	hash := sha256Hex(token)
	var id int64
	err := m.store.SQL.QueryRow(
		`SELECT id FROM auth_tokens WHERE token_hash = ? AND revoked_at IS NULL`,
		hash,
	).Scan(&id)
	if err != nil {
		return 0, false
	}
	_, _ = m.store.SQL.Exec(`UPDATE auth_tokens SET last_used_at = ? WHERE id = ?`, db.NowISO(), id)
	return id, true
}

func (m *Manager) RevokeToken(token string) error {
	if token == "" {
		return nil
	}
	_, err := m.store.SQL.Exec(`UPDATE auth_tokens SET revoked_at = ? WHERE token_hash = ?`, db.NowISO(), sha256Hex(token))
	return err
}

func (m *Manager) RevokeDeviceByID(id int64) error {
	res, err := m.store.SQL.Exec(`UPDATE auth_tokens SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL`, db.NowISO(), id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (m *Manager) ListDevices(currentToken string) ([]DeviceToken, error) {
	curHash := ""
	if currentToken != "" {
		curHash = sha256Hex(currentToken)
	}
	rows, err := m.store.SQL.Query(
		`SELECT id, token_hash, device_name, created_at, last_used_at FROM auth_tokens WHERE revoked_at IS NULL ORDER BY last_used_at DESC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []DeviceToken
	for rows.Next() {
		var d DeviceToken
		var th string
		if err := rows.Scan(&d.ID, &th, &d.DeviceName, &d.CreatedAt, &d.LastUsedAt); err != nil {
			return nil, err
		}
		d.IsCurrent = curHash != "" && th == curHash
		list = append(list, d)
	}
	if list == nil {
		list = []DeviceToken{}
	}
	return list, rows.Err()
}

// CheckRateLimit allows up to 10 login failures per IP in 5 minutes.
func (m *Manager) CheckRateLimit(r *http.Request) bool {
	ip := clientIP(r)
	now := time.Now()
	cutoff := now.Add(-5 * time.Minute)

	m.rateMu.Lock()
	defer m.rateMu.Unlock()

	if len(m.attempts) > 512 {
		// Prevent unbounded map growth under scan traffic.
		m.attempts = make(map[string][]time.Time)
	}
	var kept []time.Time
	for _, t := range m.attempts[ip] {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	m.attempts[ip] = kept
	return len(kept) < 10
}

func (m *Manager) RecordFailure(r *http.Request) {
	ip := clientIP(r)
	m.rateMu.Lock()
	defer m.rateMu.Unlock()
	m.attempts[ip] = append(m.attempts[ip], time.Now())
}

func clientIP(r *http.Request) string {
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		parts := strings.Split(xff, ",")
		if ip := strings.TrimSpace(parts[0]); ip != "" {
			return ip
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil && host != "" {
		return host
	}
	return r.RemoteAddr
}

func SetAuthCookie(w http.ResponseWriter, r *http.Request, token string) {
	secure := r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   86400 * 180,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
}

func ClearAuthCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}
