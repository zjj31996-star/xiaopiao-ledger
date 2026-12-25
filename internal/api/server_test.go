package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/zjj31996-star/xiaopiao-ledger/internal/db"
)

func TestAPIAuthAndBatchSync(t *testing.T) {
	store, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer store.Close()

	mockFS := fstest.MapFS{
		"index.html": {Data: []byte("<html>__ASSET_VER__</html>")},
		"app.js":     {Data: []byte("console.log('ok');")},
	}
	srv := NewServer(store, mockFS)
	h := srv.Handler()

	// 1. Health endpoint open
	req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("health status=%d", rec.Code)
	}

	// 2. Set password via API (when open mode)
	body := bytes.NewBufferString(`{"new_password":"my-secret-pass"}`)
	req = httptest.NewRequest(http.MethodPut, "/api/auth/password", body)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("set password status=%d body=%s", rec.Code, rec.Body.String())
	}

	// 3. Unauthenticated bootstrap must now return 401
	req = httptest.NewRequest(http.MethodGet, "/api/bootstrap", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 after password set, got %d", rec.Code)
	}

	// 4. Login with correct password -> receive bearer token
	loginBody := bytes.NewBufferString(`{"password":"my-secret-pass","device_name":"Pixel Test"}`)
	req = httptest.NewRequest(http.MethodPost, "/api/auth/login", loginBody)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("login failed status=%d body=%s", rec.Code, rec.Body.String())
	}
	var loginResp struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &loginResp)
	if loginResp.Token == "" {
		t.Fatalf("empty token")
	}

	// 5. Batch offline sync with bearer token
	batchPayload := `{"items":[{"client_tx_id":"c1","amount_cents":1800,"tx_date":"2026-12-24","note":"咖啡"},{"client_tx_id":"c1","amount_cents":1800,"tx_date":"2026-12-24","note":"咖啡"}]}`
	req = httptest.NewRequest(http.MethodPost, "/api/transactions/batch", bytes.NewBufferString(batchPayload))
	req.Header.Set("Authorization", "Bearer "+loginResp.Token)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("batch sync status=%d body=%s", rec.Code, rec.Body.String())
	}
	var batchResp struct {
		Synced int `json:"synced"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &batchResp)
	if batchResp.Synced != 2 {
		t.Fatalf("expected 2 idempotent results, got %d", batchResp.Synced)
	}

	// 6. Export CSV works with token
	req = httptest.NewRequest(http.MethodGet, "/api/export/csv?month=2026-12", nil)
	req.Header.Set("Authorization", "Bearer "+loginResp.Token)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte("咖啡")) {
		t.Fatalf("csv export failed status=%d", rec.Code)
	}
}

func TestSubpathBasePathRouting(t *testing.T) {
	t.Setenv("XIAOPIAO_BASE_PATH", "/xp-demo")
	store, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer store.Close()

	mockFS := fstest.MapFS{
		"index.html": {Data: []byte("<html>__ASSET_VER__</html>")},
		"app.js":     {Data: []byte("console.log('ok');")},
	}
	h := NewServer(store, mockFS).Handler()

	// Missing trailing slash redirects to /xp-demo/
	req := httptest.NewRequest(http.MethodGet, "/xp-demo", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusPermanentRedirect || rec.Header().Get("Location") != "/xp-demo/" {
		t.Fatalf("expected 308 -> /xp-demo/, got %d loc=%q", rec.Code, rec.Header().Get("Location"))
	}

	// Subpath API works seamlessly
	req = httptest.NewRequest(http.MethodGet, "/xp-demo/api/health", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte("xiaopiao-ledger")) {
		t.Fatalf("subpath health failed: status=%d body=%s", rec.Code, rec.Body.String())
	}
}
