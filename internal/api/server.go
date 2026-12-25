package api

import (
	"bytes"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/zjj31996-star/xiaopiao-ledger/internal/auth"
	"github.com/zjj31996-star/xiaopiao-ledger/internal/db"
)

const AppVersion = "1.1.1"

type Server struct {
	store      *db.Store
	auth       *auth.Manager
	frontendFS fs.FS
	bootVer    string
	basePath   string
	mux        *http.ServeMux
}

func normalizeBasePath(raw string) string {
	p := strings.TrimSpace(raw)
	if p == "" || p == "/" {
		return ""
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return strings.TrimRight(p, "/")
}

func NewServer(store *db.Store, frontendFS fs.FS) *Server {
	s := &Server{
		store:      store,
		auth:       auth.NewManager(store),
		frontendFS: frontendFS,
		bootVer:    strconv.FormatInt(time.Now().Unix(), 36),
		basePath:   normalizeBasePath(os.Getenv("XIAOPIAO_BASE_PATH")),
		mux:        http.NewServeMux(),
	}
	s.registerRoutes()
	return s
}

func (s *Server) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Support optional XIAOPIAO_BASE_PATH (e.g., /xiaopiao or /xp-xxxx) when proxy preserves prefix
		if s.basePath != "" {
			if r.URL.Path == s.basePath {
				target := s.basePath + "/"
				if r.URL.RawQuery != "" {
					target += "?" + r.URL.RawQuery
				}
				http.Redirect(w, r, target, http.StatusPermanentRedirect)
				return
			}
			if strings.HasPrefix(r.URL.Path, s.basePath+"/") {
				r2 := r.Clone(r.Context())
				r2.URL.Path = strings.TrimPrefix(r.URL.Path, s.basePath)
				if r2.URL.Path == "" {
					r2.URL.Path = "/"
				}
				r = r2
			}
		}

		// Lightweight security & CORS headers (safe for Capacitor Android WebView & PWA)
		if origin := r.Header.Get("Origin"); origin != "" {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Device-Token")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		s.mux.ServeHTTP(w, r)
	})
}

func (s *Server) registerRoutes() {
	// Public health & auth endpoints
	s.mux.HandleFunc("GET /api/health", s.handleHealth)
	s.mux.HandleFunc("GET /api/auth/status", s.handleAuthStatus)
	s.mux.HandleFunc("POST /api/auth/login", s.handleLogin)
	s.mux.HandleFunc("POST /api/auth/logout", s.handleLogout)

	// Protected API endpoints
	s.mux.HandleFunc("GET /api/auth/devices", s.requireAuth(s.handleListDevices))
	s.mux.HandleFunc("POST /api/auth/issue-device", s.requireAuth(s.handleIssueDevice))
	s.mux.HandleFunc("DELETE /api/auth/devices/{id}", s.requireAuth(s.handleRevokeDevice))
	s.mux.HandleFunc("PUT /api/auth/password", s.requireAuth(s.handleSetPassword))

	s.mux.HandleFunc("GET /api/bootstrap", s.requireAuth(s.handleBootstrap))
	s.mux.HandleFunc("GET /api/month/{ym}", s.requireAuth(s.handleMonthSummary))

	s.mux.HandleFunc("GET /api/transactions", s.requireAuth(s.handleListTransactions))
	s.mux.HandleFunc("POST /api/transactions", s.requireAuth(s.handleCreateTransaction))
	s.mux.HandleFunc("POST /api/transactions/batch", s.requireAuth(s.handleBatchTransactions))
	s.mux.HandleFunc("PUT /api/transactions/{id}", s.requireAuth(s.handleUpdateTransaction))
	s.mux.HandleFunc("DELETE /api/transactions/{id}", s.requireAuth(s.handleDeleteTransaction))
	s.mux.HandleFunc("POST /api/transactions/{id}/restore", s.requireAuth(s.handleRestoreTransaction))

	s.mux.HandleFunc("GET /api/analytics/overview", s.requireAuth(s.handleAnalyticsOverview))
	s.mux.HandleFunc("GET /api/analytics/food", s.requireAuth(s.handleFoodAnalytics))

	s.mux.HandleFunc("GET /api/categories", s.requireAuth(s.handleListCategories))
	s.mux.HandleFunc("POST /api/categories", s.requireAuth(s.handleCreateCategory))
	s.mux.HandleFunc("PUT /api/categories/{id}", s.requireAuth(s.handleUpdateCategory))

	s.mux.HandleFunc("GET /api/accounts", s.requireAuth(s.handleListAccounts))
	s.mux.HandleFunc("POST /api/accounts", s.requireAuth(s.handleCreateAccount))
	s.mux.HandleFunc("PUT /api/accounts/{id}", s.requireAuth(s.handleUpdateAccount))

	s.mux.HandleFunc("GET /api/budgets", s.requireAuth(s.handleListBudgets))
	s.mux.HandleFunc("PUT /api/budgets/{month}", s.requireAuth(s.handleSetBudget))

	s.mux.HandleFunc("GET /api/settings", s.requireAuth(s.handleGetSettings))
	s.mux.HandleFunc("PUT /api/settings", s.requireAuth(s.handleUpdateSettings))

	s.mux.HandleFunc("GET /api/export/csv", s.requireAuth(s.handleExportCSV))
	s.mux.HandleFunc("GET /api/export/json", s.requireAuth(s.handleExportJSON))
	s.mux.HandleFunc("GET /api/export/monthly-summary", s.requireAuth(s.handleMonthlyExportSummary))
	s.mux.HandleFunc("POST /api/import/json", s.requireAuth(s.handleImportJSON))

	s.mux.HandleFunc("GET /api/backups", s.requireAuth(s.handleListBackups))
	s.mux.HandleFunc("POST /api/backups", s.requireAuth(s.handleCreateBackup))

	// Static SPA / PWA frontend
	s.mux.HandleFunc("/", s.handleStatic)
}

func (s *Server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.auth.AuthRequired() {
			next(w, r)
			return
		}
		tok := s.auth.ExtractToken(r)
		if _, ok := s.auth.ValidateToken(tok); !ok {
			writeError(w, http.StatusUnauthorized, "请先输入口令解锁手账本")
			return
		}
		next(w, r)
	}
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": msg})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, maxBytes int64, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		return err
	}
	return nil
}

func parseID(r *http.Request, name string) (int64, error) {
	return strconv.ParseInt(r.PathValue(name), 10, 64)
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":        "ok",
		"app":           "xiaopiao-ledger",
		"version":       AppVersion,
		"today":         db.TodayCN(),
		"auth_required": s.auth.AuthRequired(),
	})
}

func (s *Server) handleAuthStatus(w http.ResponseWriter, r *http.Request) {
	req := s.auth.AuthRequired()
	authed := !req
	if req {
		_, authed = s.auth.ValidateToken(s.auth.ExtractToken(r))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"auth_required":   req,
		"authenticated":   authed,
		"env_pass_locked": s.auth.EnvPassLocked(),
	})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if !s.auth.CheckRateLimit(r) {
		writeError(w, http.StatusTooManyRequests, "尝试次数过多，请 5 分钟后再试")
		return
	}
	var body struct {
		Password   string `json:"password"`
		DeviceName string `json:"device_name"`
	}
	if err := decodeJSON(w, r, 8<<10, &body); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	if !s.auth.VerifyPassword(body.Password) {
		s.auth.RecordFailure(r)
		writeError(w, http.StatusUnauthorized, "口令不对，再检查一下")
		return
	}
	tok, err := s.auth.IssueToken(body.DeviceName)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "签发设备令牌失败")
		return
	}
	auth.SetAuthCookie(w, r, tok)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":    true,
		"token": tok,
	})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	tok := s.auth.ExtractToken(r)
	_ = s.auth.RevokeToken(tok)
	auth.ClearAuthCookie(w)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleListDevices(w http.ResponseWriter, r *http.Request) {
	devices, err := s.auth.ListDevices(s.auth.ExtractToken(r))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"devices": devices})
}

func (s *Server) handleIssueDevice(w http.ResponseWriter, r *http.Request) {
	var body struct {
		DeviceName string `json:"device_name"`
	}
	_ = decodeJSON(w, r, 4<<10, &body)
	name := strings.TrimSpace(body.DeviceName)
	if name == "" {
		name = "手机一键直连"
	}
	tok, err := s.auth.IssueToken(name)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "签发设备令牌失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":          true,
		"token":       tok,
		"device_name": name,
	})
}

func (s *Server) handleRevokeDevice(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效设备 ID")
		return
	}
	if err := s.auth.RevokeDeviceByID(id); err != nil {
		writeError(w, http.StatusNotFound, "设备不存在")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleSetPassword(w http.ResponseWriter, r *http.Request) {
	var body struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := decodeJSON(w, r, 8<<10, &body); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	if err := s.auth.SetPassword(body.CurrentPassword, body.NewPassword); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	// If password was just enabled, issue a token for the current session so user stays logged in
	resp := map[string]any{
		"ok":            true,
		"auth_required": s.auth.AuthRequired(),
	}
	if s.auth.AuthRequired() {
		if _, ok := s.auth.ValidateToken(s.auth.ExtractToken(r)); !ok {
			if tok, err := s.auth.IssueToken("当前浏览器"); err == nil {
				auth.SetAuthCookie(w, r, tok)
				resp["token"] = tok
			}
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleBootstrap(w http.ResponseWriter, _ *http.Request) {
	cats, err := s.store.ListCategories(false)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	accs, err := s.store.ListAccounts(false)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	settings, err := s.store.GetPublicSettings()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	curMonth := db.CurrentMonthCN()
	summary, err := s.store.GetMonthSummary(curMonth)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	today := db.TodayCN()
	todayTxs, err := s.store.ListTransactions(db.TxFilter{Date: today, Limit: 200})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defBudget, _ := s.store.GetBudget("default")
	quickDishes := s.store.GetQuickDishes(10)

	writeJSON(w, http.StatusOK, map[string]any{
		"version":         AppVersion,
		"today":           today,
		"current_month":   curMonth,
		"auth_required":   s.auth.AuthRequired(),
		"env_pass_locked": s.auth.EnvPassLocked(),
		"categories":      cats,
		"accounts":        accs,
		"settings":        settings,
		"default_budget":  defBudget,
		"month_summary":   summary,
		"today_txs":       todayTxs,
		"quick_dishes":    quickDishes,
	})
}

func (s *Server) handleFoodAnalytics(w http.ResponseWriter, r *http.Request) {
	ym := r.URL.Query().Get("month")
	fa, err := s.store.GetFoodAnalytics(ym)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, fa)
}

func (s *Server) handleMonthSummary(w http.ResponseWriter, r *http.Request) {
	ym := r.PathValue("ym")
	summary, err := s.store.GetMonthSummary(ym)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, summary)
}

func (s *Server) handleListTransactions(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	catID, _ := strconv.ParseInt(q.Get("category_id"), 10, 64)
	accID, _ := strconv.ParseInt(q.Get("account_id"), 10, 64)
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))

	txs, err := s.store.ListTransactions(db.TxFilter{
		Date:       q.Get("date"),
		Month:      q.Get("month"),
		CategoryID: catID,
		AccountID:  accID,
		Query:      q.Get("q"),
		Limit:      limit,
		Offset:     offset,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	var total int64
	for _, t := range txs {
		total += t.AmountCents
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"transactions": txs,
		"count":        len(txs),
		"total_cents":  total,
	})
}

func (s *Server) handleCreateTransaction(w http.ResponseWriter, r *http.Request) {
	var in db.CreateTxInput
	if err := decodeJSON(w, r, 32<<10, &in); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	tx, created, err := s.store.CreateTransaction(in)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"transaction": tx,
		"created":     created,
	})
}

func (s *Server) handleBatchTransactions(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Items []db.CreateTxInput `json:"items"`
	}
	if err := decodeJSON(w, r, 512<<10, &body); err != nil {
		writeError(w, http.StatusBadRequest, "批量请求格式错误")
		return
	}
	if len(body.Items) > 200 {
		writeError(w, http.StatusBadRequest, "单次最多同步 200 笔")
		return
	}
	type batchRes struct {
		ClientTxID  string          `json:"client_tx_id"`
		OK          bool            `json:"ok"`
		Created     bool            `json:"created"`
		Error       string          `json:"error,omitempty"`
		Transaction *db.Transaction `json:"transaction,omitempty"`
	}
	results := make([]batchRes, 0, len(body.Items))
	synced := 0
	for _, item := range body.Items {
		tx, created, err := s.store.CreateTransaction(item)
		if err != nil {
			results = append(results, batchRes{
				ClientTxID: item.ClientTxID,
				OK:         false,
				Error:      err.Error(),
			})
			continue
		}
		synced++
		txCopy := tx
		results = append(results, batchRes{
			ClientTxID:  tx.ClientTxID,
			OK:          true,
			Created:     created,
			Transaction: &txCopy,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"synced":  synced,
		"results": results,
	})
}

func (s *Server) handleUpdateTransaction(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效记录 ID")
		return
	}
	var in db.UpdateTxInput
	if err := decodeJSON(w, r, 32<<10, &in); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	tx, err := s.store.UpdateTransaction(id, in)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, sql.ErrNoRows) {
			status = http.StatusNotFound
		}
		writeError(w, status, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"transaction": tx})
}

func (s *Server) handleDeleteTransaction(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效记录 ID")
		return
	}
	if err := s.store.SoftDeleteTransaction(id); err != nil {
		writeError(w, http.StatusNotFound, "记录不存在或已删除")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": id})
}

func (s *Server) handleRestoreTransaction(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效记录 ID")
		return
	}
	tx, err := s.store.RestoreTransaction(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "无法恢复该记录")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"transaction": tx})
}

func (s *Server) handleAnalyticsOverview(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	period := q.Get("period")
	if period == "year" {
		ya, err := s.store.GetYearAnalytics(q.Get("year"))
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"period": "year", "year_analytics": ya})
		return
	}
	ym := q.Get("month")
	if ym == "" {
		ym = db.CurrentMonthCN()
	}
	ms, err := s.store.GetMonthSummary(ym)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	topTxs, err := s.store.ListTransactions(db.TxFilter{Month: ym, Limit: 500})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	// Top 8 largest expenses of the month
	for i := 0; i < len(topTxs); i++ {
		for j := i + 1; j < len(topTxs); j++ {
			if topTxs[j].AmountCents > topTxs[i].AmountCents {
				topTxs[i], topTxs[j] = topTxs[j], topTxs[i]
			}
		}
	}
	if len(topTxs) > 8 {
		topTxs = topTxs[:8]
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"period":        "month",
		"month_summary": ms,
		"top_expenses":  topTxs,
	})
}

func (s *Server) handleListCategories(w http.ResponseWriter, r *http.Request) {
	inc := r.URL.Query().Get("all") == "1"
	cats, err := s.store.ListCategories(inc)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"categories": cats})
}

func (s *Server) handleCreateCategory(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name     string `json:"name"`
		IconKey  string `json:"icon_key"`
		ColorHex string `json:"color_hex"`
	}
	if err := decodeJSON(w, r, 8<<10, &body); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	cat, err := s.store.CreateCategory(body.Name, body.IconKey, body.ColorHex)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"category": cat})
}

func (s *Server) handleUpdateCategory(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效分类 ID")
		return
	}
	var body struct {
		Name      string `json:"name"`
		IconKey   string `json:"icon_key"`
		ColorHex  string `json:"color_hex"`
		SortOrder *int   `json:"sort_order"`
		Archived  *bool  `json:"archived"`
	}
	if err := decodeJSON(w, r, 8<<10, &body); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	if err := s.store.UpdateCategory(id, body.Name, body.IconKey, body.ColorHex, body.SortOrder, body.Archived); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleListAccounts(w http.ResponseWriter, r *http.Request) {
	inc := r.URL.Query().Get("all") == "1"
	accs, err := s.store.ListAccounts(inc)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"accounts": accs})
}

func (s *Server) handleCreateAccount(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name    string `json:"name"`
		IconKey string `json:"icon_key"`
	}
	if err := decodeJSON(w, r, 8<<10, &body); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	acc, err := s.store.CreateAccount(body.Name, body.IconKey)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"account": acc})
}

func (s *Server) handleUpdateAccount(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效支付方式 ID")
		return
	}
	var body struct {
		Name     string `json:"name"`
		IconKey  string `json:"icon_key"`
		Archived *bool  `json:"archived"`
	}
	if err := decodeJSON(w, r, 8<<10, &body); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	if err := s.store.UpdateAccount(id, body.Name, body.IconKey, body.Archived); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleListBudgets(w http.ResponseWriter, _ *http.Request) {
	list, err := s.store.ListBudgets()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"budgets": list})
}

func (s *Server) handleSetBudget(w http.ResponseWriter, r *http.Request) {
	month := r.PathValue("month")
	var body struct {
		LimitCents      int64 `json:"limit_cents"`
		DailyLimitCents int64 `json:"daily_limit_cents"`
	}
	if err := decodeJSON(w, r, 8<<10, &body); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	b, err := s.store.SetBudget(month, body.LimitCents, body.DailyLimitCents)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"budget": b})
}

func (s *Server) handleGetSettings(w http.ResponseWriter, _ *http.Request) {
	settings, err := s.store.GetPublicSettings()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": settings})
}

func (s *Server) handleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	var body map[string]string
	if err := decodeJSON(w, r, 16<<10, &body); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	allowed := map[string]bool{
		"theme":            true,
		"handdrawn_level":  true,
		"default_account":  true,
		"quick_tags":       true,
		"journal_title":    true,
		"currency_symbol":  true,
		"backup_keep_days": true,
	}
	for k, v := range body {
		if !allowed[k] {
			continue
		}
		_ = s.store.SetSetting(k, strings.TrimSpace(v))
	}
	settings, _ := s.store.GetPublicSettings()
	writeJSON(w, http.StatusOK, map[string]any{"settings": settings})
}

func (s *Server) handleExportCSV(w http.ResponseWriter, r *http.Request) {
	month := r.URL.Query().Get("month")
	txs, err := s.store.ListTransactions(db.TxFilter{Month: month, Limit: 100000})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	var buf bytes.Buffer
	// UTF-8 BOM for Microsoft Excel compatibility on Windows
	buf.Write([]byte{0xEF, 0xBB, 0xBF})
	cw := csv.NewWriter(&buf)
	_ = cw.Write([]string{"日期", "时间", "分类", "餐次", "吃了什么", "金额(元)", "支付方式", "备注", "标签", "来源"})
	for _, t := range txs {
		mealCN := map[string]string{
			"breakfast": "早餐",
			"lunch":     "午餐",
			"dinner":    "晚餐",
			"snack":     "加餐夜宵",
			"drink":     "饮品咖啡",
		}[t.MealType]
		_ = cw.Write([]string{
			t.TxDate,
			t.TxTime,
			t.CategoryName,
			mealCN,
			t.FoodItems,
			fmt.Sprintf("%.2f", float64(t.AmountCents)/100.0),
			t.AccountName,
			t.Note,
			t.Tags,
			t.ImportSource,
		})
	}
	cw.Flush()

	fname := "xiaopiao-all.csv"
	if db.ValidateMonth(month) {
		fname = fmt.Sprintf("xiaopiao-%s.csv", month)
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, fname))
	_, _ = w.Write(buf.Bytes())
}

func (s *Server) handleExportJSON(w http.ResponseWriter, _ *http.Request) {
	bundle, err := s.store.ExportJSON()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	fname := fmt.Sprintf("xiaopiao-backup-%s.json", db.TodayCN())
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, fname))
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(bundle)
}

func (s *Server) handleMonthlyExportSummary(w http.ResponseWriter, r *http.Request) {
	ym := r.URL.Query().Get("month")
	ms, err := s.store.GetMonthSummary(ym)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"month":              ms.Month,
		"expense_cents":      ms.TotalCents,
		"expense_yuan":       float64(ms.TotalCents) / 100.0,
		"budget_limit_cents": ms.BudgetLimitCents,
		"count":              ms.Count,
		"categories":         ms.Categories,
	})
}

func (s *Server) handleImportJSON(w http.ResponseWriter, r *http.Request) {
	var bundle db.ExportBundle
	if err := decodeJSON(w, r, 4<<20, &bundle); err != nil {
		writeError(w, http.StatusBadRequest, "备份 JSON 格式不正确")
		return
	}
	imported, skipped, err := s.store.ImportJSON(bundle)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"imported": imported,
		"skipped":  skipped,
	})
}

func (s *Server) handleListBackups(w http.ResponseWriter, _ *http.Request) {
	list, err := s.store.ListBackups()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"backups": list})
}

func (s *Server) handleCreateBackup(w http.ResponseWriter, _ *http.Request) {
	info, err := s.store.CreateBackup("manual-" + time.Now().In(db.CNLoc).Format("20060102-150405"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"backup": info})
}

func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		writeError(w, http.StatusNotFound, "接口不存在")
		return
	}
	clean := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if clean == "" || clean == "." {
		clean = "index.html"
	}

	if clean == "index.html" {
		s.serveIndex(w)
		return
	}

	f, err := s.frontendFS.Open(clean)
	if err != nil {
		// SPA fallback to index.html for clean routes
		if !strings.Contains(clean, ".") {
			s.serveIndex(w)
			return
		}
		http.NotFound(w, r)
		return
	}
	defer f.Close()

	data, err := io.ReadAll(f)
	if err != nil {
		http.Error(w, "read error", http.StatusInternalServerError)
		return
	}

	switch {
	case strings.HasSuffix(clean, ".css"):
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=604800")
	case strings.HasSuffix(clean, ".js"):
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		if clean == "sw.js" {
			w.Header().Set("Cache-Control", "no-cache")
		} else {
			w.Header().Set("Cache-Control", "public, max-age=604800")
		}
	case strings.HasSuffix(clean, ".svg"):
		w.Header().Set("Content-Type", "image/svg+xml")
		w.Header().Set("Cache-Control", "public, max-age=604800")
	case strings.HasSuffix(clean, ".json"):
		w.Header().Set("Content-Type", "application/manifest+json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
	}
	_, _ = w.Write(data)
}

func (s *Server) serveIndex(w http.ResponseWriter) {
	data, err := fs.ReadFile(s.frontendFS, "index.html")
	if err != nil {
		http.Error(w, "index.html missing", http.StatusInternalServerError)
		return
	}
	ver := s.bootVer
	if st, err := fs.Stat(s.frontendFS, "app.js"); err == nil && !st.ModTime().IsZero() {
		ver = strconv.FormatInt(st.ModTime().Unix(), 36)
	}
	html := strings.ReplaceAll(string(data), "__ASSET_VER__", ver)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
	_, _ = w.Write([]byte(html))
}
