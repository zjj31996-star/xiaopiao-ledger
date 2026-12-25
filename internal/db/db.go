package db

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

// CNLoc is Asia/Shanghai timezone for consistent daily boundaries.
var CNLoc = loadCNLoc()

func loadCNLoc() *time.Location {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		return time.FixedZone("CST", 8*3600)
	}
	return loc
}

func TodayCN() string {
	return time.Now().In(CNLoc).Format("2006-01-02")
}

func NowTimeCN() string {
	return time.Now().In(CNLoc).Format("15:04")
}

func NowISO() string {
	return time.Now().In(CNLoc).Format(time.RFC3339)
}

func CurrentMonthCN() string {
	return time.Now().In(CNLoc).Format("2006-01")
}

// Store wraps SQLite with low-memory pragmas and online daily backup support.
type Store struct {
	SQL       *sql.DB
	DataDir   string
	DBPath    string
	BackupDir string

	backupMu      sync.Mutex
	lastBackupDay string
}

// Open initializes the SQLite database in WAL mode with low-memory pragmas
// and runs idempotent schema migrations + builtin seed data.
func Open(dataDir string) (*Store, error) {
	if dataDir == "" {
		dataDir = "./data"
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	backupDir := filepath.Join(dataDir, "backups")
	if err := os.MkdirAll(backupDir, 0o755); err != nil {
		return nil, fmt.Errorf("create backup dir: %w", err)
	}

	dbPath := filepath.Join(dataDir, "ledger.db")
	dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(ON)&_pragma=cache_size(-1024)&_pragma=temp_store(FILE)&_pragma=mmap_size(0)", dbPath)

	sqlDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}

	// Single connection eliminates WAL writer contention and minimizes per-conn memory.
	sqlDB.SetMaxOpenConns(1)
	sqlDB.SetMaxIdleConns(1)
	sqlDB.SetConnMaxLifetime(0)

	if err := sqlDB.Ping(); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("ping sqlite: %w", err)
	}

	store := &Store{
		SQL:       sqlDB,
		DataDir:   dataDir,
		DBPath:    dbPath,
		BackupDir: backupDir,
	}

	if err := store.migrate(); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("migrate sqlite: %w", err)
	}

	if err := store.seedDefaults(); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("seed defaults: %w", err)
	}

	return store, nil
}

func (s *Store) Close() error {
	if s.SQL != nil {
		_, _ = s.SQL.Exec("PRAGMA wal_checkpoint(TRUNCATE);")
		return s.SQL.Close()
	}
	return nil
}

func (s *Store) migrate() error {
	schema := `
CREATE TABLE IF NOT EXISTS categories (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL,
    tx_type TEXT NOT NULL DEFAULT 'expense',
    icon_key TEXT NOT NULL DEFAULT 'i-bowl',
    color_hex TEXT NOT NULL DEFAULT '#ea8662',
    sort_order INTEGER NOT NULL DEFAULT 100,
    is_builtin INTEGER NOT NULL DEFAULT 0,
    archived INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS accounts (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL,
    icon_key TEXT NOT NULL DEFAULT 'wechat',
    sort_order INTEGER NOT NULL DEFAULT 100,
    is_builtin INTEGER NOT NULL DEFAULT 0,
    archived INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS transactions (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    client_tx_id TEXT NOT NULL UNIQUE,
    tx_type TEXT NOT NULL DEFAULT 'expense',
    amount_cents INTEGER NOT NULL CHECK(amount_cents > 0),
    category_id INTEGER NOT NULL REFERENCES categories(id),
    account_id INTEGER NOT NULL REFERENCES accounts(id),
    tx_date TEXT NOT NULL,
    tx_time TEXT NOT NULL DEFAULT '12:00',
    note TEXT NOT NULL DEFAULT '',
    tags TEXT NOT NULL DEFAULT '',
    food_items TEXT NOT NULL DEFAULT '',
    meal_type TEXT NOT NULL DEFAULT '',
    import_source TEXT NOT NULL DEFAULT 'manual',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    deleted_at TEXT
);

CREATE INDEX IF NOT EXISTS idx_tx_date_deleted ON transactions(tx_date, deleted_at);
CREATE INDEX IF NOT EXISTS idx_tx_cat_date ON transactions(category_id, tx_date);
CREATE INDEX IF NOT EXISTS idx_tx_deleted ON transactions(deleted_at);

CREATE TABLE IF NOT EXISTS budgets (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    month TEXT NOT NULL UNIQUE,
    limit_cents INTEGER NOT NULL DEFAULT 0,
    daily_limit_cents INTEGER NOT NULL DEFAULT 0,
    updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS settings (
    key TEXT PRIMARY KEY,
    value TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS auth_tokens (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    token_hash TEXT NOT NULL UNIQUE,
    device_name TEXT NOT NULL DEFAULT '未知设备',
    created_at TEXT NOT NULL,
    last_used_at TEXT NOT NULL,
    revoked_at TEXT
);
`
	if _, err := s.SQL.Exec(schema); err != nil {
		return err
	}
	if err := s.ensureColumn("transactions", "food_items", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	if err := s.ensureColumn("transactions", "meal_type", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	return nil
}

func (s *Store) ensureColumn(table, column, colDef string) error {
	rows, err := s.SQL.Query(fmt.Sprintf("PRAGMA table_info(%s)", table))
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull int
		var dflt sql.NullString
		var pk int
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return err
		}
		if name == column {
			return nil
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	_, err = s.SQL.Exec(fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", table, column, colDef))
	return err
}

func (s *Store) seedDefaults() error {
	now := NowISO()

	var catCount int
	if err := s.SQL.QueryRow("SELECT COUNT(*) FROM categories").Scan(&catCount); err != nil {
		return err
	}
	if catCount == 0 {
		builtins := []struct {
			name  string
			icon  string
			color string
			order int
		}{
			{"餐饮", "i-bowl", "#ea8662", 10},
			{"交通", "i-subway", "#eab64d", 20},
			{"饮品", "i-cup", "#f2b680", 30},
			{"购物", "i-bag", "#ef9b78", 40},
			{"日用", "i-basket", "#a9b36b", 50},
			{"居住", "i-home", "#c99672", 60},
			{"娱乐", "i-film", "#93ad7e", 70},
			{"医疗", "i-pill", "#85afa2", 80},
			{"学习", "i-book", "#b79cc2", 90},
			{"人情", "i-gift", "#e69696", 100},
		}
		for _, c := range builtins {
			if _, err := s.SQL.Exec(
				`INSERT INTO categories(name, tx_type, icon_key, color_hex, sort_order, is_builtin, archived, created_at)
				 VALUES(?, 'expense', ?, ?, ?, 1, 0, ?)`,
				c.name, c.icon, c.color, c.order, now,
			); err != nil {
				return err
			}
		}
	}

	var accCount int
	if err := s.SQL.QueryRow("SELECT COUNT(*) FROM accounts").Scan(&accCount); err != nil {
		return err
	}
	if accCount == 0 {
		accounts := []struct {
			name  string
			icon  string
			order int
		}{
			{"微信", "wechat", 10},
			{"支付宝", "alipay", 20},
			{"银行卡", "card", 30},
			{"交通卡", "transit", 40},
			{"现金", "cash", 50},
		}
		for _, a := range accounts {
			if _, err := s.SQL.Exec(
				`INSERT INTO accounts(name, icon_key, sort_order, is_builtin, archived, created_at)
				 VALUES(?, ?, ?, 1, 0, ?)`,
				a.name, a.icon, a.order, now,
			); err != nil {
				return err
			}
		}
	}

	var budgetCount int
	if err := s.SQL.QueryRow("SELECT COUNT(*) FROM budgets WHERE month = 'default'").Scan(&budgetCount); err != nil {
		return err
	}
	if budgetCount == 0 {
		if _, err := s.SQL.Exec(
			`INSERT INTO budgets(month, limit_cents, daily_limit_cents, updated_at) VALUES('default', 300000, 0, ?)`,
			now,
		); err != nil {
			return err
		}
	}

	defaultSettings := map[string]string{
		"theme":            "light",
		"handdrawn_level":  "rich",
		"default_account":  "1",
		"quick_tags":       "午饭,外卖,通勤,聚餐,日杂,咖啡",
		"journal_title":    "小票本",
		"currency_symbol":  "¥",
		"backup_keep_days": "14",
	}
	for k, v := range defaultSettings {
		if _, err := s.SQL.Exec(
			`INSERT OR IGNORE INTO settings(key, value) VALUES(?, ?)`,
			k, v,
		); err != nil {
			return err
		}
	}

	return nil
}

// BackupInfo describes a local SQLite snapshot file.
type BackupInfo struct {
	Filename  string `json:"filename"`
	SizeBytes int64  `json:"size_bytes"`
	CreatedAt string `json:"created_at"`
}

// MaybeDailyBackup asynchronously creates at most one SQLite snapshot per day.
func (s *Store) MaybeDailyBackup() {
	today := TodayCN()
	s.backupMu.Lock()
	if s.lastBackupDay == today {
		s.backupMu.Unlock()
		return
	}
	s.lastBackupDay = today
	s.backupMu.Unlock()

	go func() {
		_, _ = s.CreateBackup("auto-" + today)
	}()
}

// CreateBackup uses SQLite VACUUM INTO for a safe, consistent, compacted snapshot.
func (s *Store) CreateBackup(tag string) (BackupInfo, error) {
	s.backupMu.Lock()
	defer s.backupMu.Unlock()

	cleanTag := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			return r
		}
		return '-'
	}, strings.TrimSpace(tag))
	if cleanTag == "" {
		cleanTag = time.Now().In(CNLoc).Format("20060102-150405")
	}

	filename := fmt.Sprintf("ledger-%s.db", cleanTag)
	target := filepath.Join(s.BackupDir, filename)
	_ = os.Remove(target)

	escaped := strings.ReplaceAll(target, "'", "''")
	if _, err := s.SQL.Exec(fmt.Sprintf("VACUUM INTO '%s'", escaped)); err != nil {
		return BackupInfo{}, fmt.Errorf("vacuum into backup: %w", err)
	}

	s.pruneBackups(14)

	fi, err := os.Stat(target)
	if err != nil {
		return BackupInfo{Filename: filename, CreatedAt: NowISO()}, nil
	}
	return BackupInfo{
		Filename:  filename,
		SizeBytes: fi.Size(),
		CreatedAt: fi.ModTime().In(CNLoc).Format(time.RFC3339),
	}, nil
}

func (s *Store) ListBackups() ([]BackupInfo, error) {
	entries, err := os.ReadDir(s.BackupDir)
	if err != nil {
		return nil, err
	}
	list := make([]BackupInfo, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".db") {
			continue
		}
		fi, err := e.Info()
		if err != nil {
			continue
		}
		list = append(list, BackupInfo{
			Filename:  e.Name(),
			SizeBytes: fi.Size(),
			CreatedAt: fi.ModTime().In(CNLoc).Format(time.RFC3339),
		})
	}
	sort.Slice(list, func(i, j int) bool {
		return list[i].CreatedAt > list[j].CreatedAt
	})
	return list, nil
}

func (s *Store) pruneBackups(keep int) {
	list, err := s.ListBackups()
	if err != nil || len(list) <= keep {
		return
	}
	for _, b := range list[keep:] {
		_ = os.Remove(filepath.Join(s.BackupDir, b.Filename))
	}
}
