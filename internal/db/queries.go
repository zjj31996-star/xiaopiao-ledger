package db

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

var (
	reDate  = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	reMonth = regexp.MustCompile(`^\d{4}-\d{2}$`)
	reTime  = regexp.MustCompile(`^\d{2}:\d{2}$`)
	reYear  = regexp.MustCompile(`^\d{4}$`)
)

type Category struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	TxType    string `json:"tx_type"`
	IconKey   string `json:"icon_key"`
	ColorHex  string `json:"color_hex"`
	SortOrder int    `json:"sort_order"`
	IsBuiltin bool   `json:"is_builtin"`
	Archived  bool   `json:"archived"`
}

type Account struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	IconKey   string `json:"icon_key"`
	SortOrder int    `json:"sort_order"`
	IsBuiltin bool   `json:"is_builtin"`
	Archived  bool   `json:"archived"`
}

type Transaction struct {
	ID           int64  `json:"id"`
	ClientTxID   string `json:"client_tx_id"`
	TxType       string `json:"tx_type"`
	AmountCents  int64  `json:"amount_cents"`
	CategoryID   int64  `json:"category_id"`
	CategoryName string `json:"category_name"`
	CategoryIcon string `json:"category_icon"`
	CategoryHex  string `json:"category_hex"`
	AccountID    int64  `json:"account_id"`
	AccountName  string `json:"account_name"`
	AccountIcon  string `json:"account_icon"`
	TxDate       string `json:"tx_date"`
	TxTime       string `json:"tx_time"`
	Note         string `json:"note"`
	Tags         string `json:"tags"`
	FoodItems    string `json:"food_items"`
	MealType     string `json:"meal_type"`
	ImportSource string `json:"import_source"`
	CreatedAt    string `json:"created_at"`
	UpdatedAt    string `json:"updated_at"`
}

type CreateTxInput struct {
	ClientTxID   string `json:"client_tx_id"`
	AmountCents  int64  `json:"amount_cents"`
	CategoryID   int64  `json:"category_id"`
	AccountID    int64  `json:"account_id"`
	TxDate       string `json:"tx_date"`
	TxTime       string `json:"tx_time"`
	Note         string `json:"note"`
	Tags         string `json:"tags"`
	FoodItems    string `json:"food_items"`
	MealType     string `json:"meal_type"`
	ImportSource string `json:"import_source"`
}

type UpdateTxInput struct {
	AmountCents *int64  `json:"amount_cents"`
	CategoryID  *int64  `json:"category_id"`
	AccountID   *int64  `json:"account_id"`
	TxDate      *string `json:"tx_date"`
	TxTime      *string `json:"tx_time"`
	Note        *string `json:"note"`
	Tags        *string `json:"tags"`
	FoodItems   *string `json:"food_items"`
	MealType    *string `json:"meal_type"`
}

type MealStat struct {
	MealType   string  `json:"meal_type"`
	Label      string  `json:"label"`
	TotalCents int64   `json:"total_cents"`
	Count      int     `json:"count"`
	Percent    float64 `json:"percent"`
}

type DishStat struct {
	Name       string `json:"name"`
	Count      int    `json:"count"`
	TotalCents int64  `json:"total_cents"`
	AvgCents   int64  `json:"avg_cents"`
	LastDate   string `json:"last_date"`
}

type FoodAnalytics struct {
	Month          string        `json:"month"`
	TotalCents     int64         `json:"total_cents"`
	Count          int           `json:"count"`
	MonthAllCents  int64         `json:"month_all_cents"`
	FoodSharePct   float64       `json:"food_share_pct"`
	DailyAvgCents  int64         `json:"daily_avg_cents"`
	AvgPerMeal     int64         `json:"avg_per_meal_cents"`
	ByMeal         []MealStat    `json:"by_meal"`
	TopDishes      []DishStat    `json:"top_dishes"`
	QuickDishes    []string      `json:"quick_dishes"`
	Transactions   []Transaction `json:"transactions"`
}

type Budget struct {
	Month           string `json:"month"`
	LimitCents      int64  `json:"limit_cents"`
	DailyLimitCents int64  `json:"daily_limit_cents"`
	IsOverride      bool   `json:"is_override"`
	UpdatedAt       string `json:"updated_at"`
}

type DayStat struct {
	Date        string `json:"date"`
	Day         int    `json:"day"`
	TotalCents  int64  `json:"total_cents"`
	Count       int    `json:"count"`
	OverBudget  bool   `json:"over_budget"`
	HeatLevel   int    `json:"heat_level"`
}

type CategoryStat struct {
	CategoryID   int64   `json:"category_id"`
	CategoryName string  `json:"category_name"`
	IconKey      string  `json:"icon_key"`
	ColorHex     string  `json:"color_hex"`
	TotalCents   int64   `json:"total_cents"`
	Count        int     `json:"count"`
	Percent      float64 `json:"percent"`
}

type MonthSummary struct {
	Month               string         `json:"month"`
	TotalCents          int64          `json:"total_cents"`
	Count               int            `json:"count"`
	PrevMonthCents      int64          `json:"prev_month_cents"`
	BudgetLimitCents    int64          `json:"budget_limit_cents"`
	BudgetUsedPct       float64        `json:"budget_used_pct"`
	RemainingCents      int64          `json:"remaining_cents"`
	DailyThresholdCents int64          `json:"daily_threshold_cents"`
	DailySpendableCents int64          `json:"daily_spendable_cents"`
	DailyAvgCents       int64          `json:"daily_avg_cents"`
	DaysInMonth         int            `json:"days_in_month"`
	ElapsedDays         int            `json:"elapsed_days"`
	RemainingDays       int            `json:"remaining_days"`
	TodayDate           string         `json:"today_date"`
	TodayCents          int64          `json:"today_cents"`
	Days                []DayStat      `json:"days"`
	Categories          []CategoryStat `json:"categories"`
}

type YearMonthBar struct {
	Month      string `json:"month"`
	Label      string `json:"label"`
	TotalCents int64  `json:"total_cents"`
	Count      int    `json:"count"`
}

type YearAnalytics struct {
	Year           string         `json:"year"`
	TotalCents     int64          `json:"total_cents"`
	Count          int            `json:"count"`
	MonthlyAvg     int64          `json:"monthly_avg_cents"`
	Months         []YearMonthBar `json:"months"`
	Categories     []CategoryStat `json:"categories"`
	TopExpenses    []Transaction  `json:"top_expenses"`
}

type ExportBundle struct {
	Version      string            `json:"version"`
	ExportedAt   string            `json:"exported_at"`
	Categories   []Category        `json:"categories"`
	Accounts     []Account         `json:"accounts"`
	Budgets      []Budget          `json:"budgets"`
	Settings     map[string]string `json:"settings"`
	Transactions []Transaction     `json:"transactions"`
}

func randomClientTxID() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return "srv-" + hex.EncodeToString(b)
}

func cleanTags(raw string) string {
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == '，' || r == '、' || r == ';' || r == '；'
	})
	seen := make(map[string]bool, len(parts))
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(p), "#"))
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return strings.Join(out, ",")
}

func ValidateDate(s string) bool  { return reDate.MatchString(s) }
func ValidateMonth(s string) bool { return reMonth.MatchString(s) }
func ValidateYear(s string) bool  { return reYear.MatchString(s) }

func (s *Store) ListCategories(includeArchived bool) ([]Category, error) {
	q := `SELECT id, name, tx_type, icon_key, color_hex, sort_order, is_builtin, archived FROM categories`
	if !includeArchived {
		q += ` WHERE archived = 0`
	}
	q += ` ORDER BY sort_order ASC, id ASC`
	rows, err := s.SQL.Query(q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []Category
	for rows.Next() {
		var c Category
		var builtin, arch int
		if err := rows.Scan(&c.ID, &c.Name, &c.TxType, &c.IconKey, &c.ColorHex, &c.SortOrder, &builtin, &arch); err != nil {
			return nil, err
		}
		c.IsBuiltin = builtin != 0
		c.Archived = arch != 0
		list = append(list, c)
	}
	if list == nil {
		list = []Category{}
	}
	return list, rows.Err()
}

func (s *Store) CreateCategory(name, iconKey, colorHex string) (Category, error) {
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 16 {
		return Category{}, errors.New("分类名称需为 1–16 个字符")
	}
	if iconKey == "" {
		iconKey = "i-bowl"
	}
	if colorHex == "" {
		colorHex = "#ea8662"
	}
	var maxOrder int
	_ = s.SQL.QueryRow(`SELECT COALESCE(MAX(sort_order), 0) FROM categories`).Scan(&maxOrder)
	res, err := s.SQL.Exec(
		`INSERT INTO categories(name, tx_type, icon_key, color_hex, sort_order, is_builtin, archived, created_at)
		 VALUES(?, 'expense', ?, ?, ?, 0, 0, ?)`,
		name, iconKey, colorHex, maxOrder+10, NowISO(),
	)
	if err != nil {
		return Category{}, err
	}
	id, _ := res.LastInsertId()
	return Category{
		ID:        id,
		Name:      name,
		TxType:    "expense",
		IconKey:   iconKey,
		ColorHex:  colorHex,
		SortOrder: maxOrder + 10,
	}, nil
}

func (s *Store) UpdateCategory(id int64, name, iconKey, colorHex string, sortOrder *int, archived *bool) error {
	var cur Category
	var arch int
	err := s.SQL.QueryRow(`SELECT id, name, icon_key, color_hex, sort_order, archived FROM categories WHERE id = ?`, id).
		Scan(&cur.ID, &cur.Name, &cur.IconKey, &cur.ColorHex, &cur.SortOrder, &arch)
	if err != nil {
		return err
	}
	if strings.TrimSpace(name) != "" {
		cur.Name = strings.TrimSpace(name)
	}
	if strings.TrimSpace(iconKey) != "" {
		cur.IconKey = strings.TrimSpace(iconKey)
	}
	if strings.TrimSpace(colorHex) != "" {
		cur.ColorHex = strings.TrimSpace(colorHex)
	}
	if sortOrder != nil {
		cur.SortOrder = *sortOrder
	}
	if archived != nil {
		if *archived {
			arch = 1
		} else {
			arch = 0
		}
	}
	_, err = s.SQL.Exec(
		`UPDATE categories SET name = ?, icon_key = ?, color_hex = ?, sort_order = ?, archived = ? WHERE id = ?`,
		cur.Name, cur.IconKey, cur.ColorHex, cur.SortOrder, arch, id,
	)
	return err
}

func (s *Store) ListAccounts(includeArchived bool) ([]Account, error) {
	q := `SELECT id, name, icon_key, sort_order, is_builtin, archived FROM accounts`
	if !includeArchived {
		q += ` WHERE archived = 0`
	}
	q += ` ORDER BY sort_order ASC, id ASC`
	rows, err := s.SQL.Query(q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []Account
	for rows.Next() {
		var a Account
		var builtin, arch int
		if err := rows.Scan(&a.ID, &a.Name, &a.IconKey, &a.SortOrder, &builtin, &arch); err != nil {
			return nil, err
		}
		a.IsBuiltin = builtin != 0
		a.Archived = arch != 0
		list = append(list, a)
	}
	if list == nil {
		list = []Account{}
	}
	return list, rows.Err()
}

func (s *Store) CreateAccount(name, iconKey string) (Account, error) {
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 16 {
		return Account{}, errors.New("支付方式名称需为 1–16 个字符")
	}
	if iconKey == "" {
		iconKey = "card"
	}
	var maxOrder int
	_ = s.SQL.QueryRow(`SELECT COALESCE(MAX(sort_order), 0) FROM accounts`).Scan(&maxOrder)
	res, err := s.SQL.Exec(
		`INSERT INTO accounts(name, icon_key, sort_order, is_builtin, archived, created_at)
		 VALUES(?, ?, ?, 0, 0, ?)`,
		name, iconKey, maxOrder+10, NowISO(),
	)
	if err != nil {
		return Account{}, err
	}
	id, _ := res.LastInsertId()
	return Account{
		ID:        id,
		Name:      name,
		IconKey:   iconKey,
		SortOrder: maxOrder + 10,
	}, nil
}

func (s *Store) UpdateAccount(id int64, name, iconKey string, archived *bool) error {
	var curName, curIcon string
	var arch int
	if err := s.SQL.QueryRow(`SELECT name, icon_key, archived FROM accounts WHERE id = ?`, id).
		Scan(&curName, &curIcon, &arch); err != nil {
		return err
	}
	if strings.TrimSpace(name) != "" {
		curName = strings.TrimSpace(name)
	}
	if strings.TrimSpace(iconKey) != "" {
		curIcon = strings.TrimSpace(iconKey)
	}
	if archived != nil {
		if *archived {
			arch = 1
		} else {
			arch = 0
		}
	}
	_, err := s.SQL.Exec(`UPDATE accounts SET name = ?, icon_key = ?, archived = ? WHERE id = ?`, curName, curIcon, arch, id)
	return err
}

func (s *Store) GetSetting(key string) (string, error) {
	var v string
	err := s.SQL.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

func (s *Store) SetSetting(key, value string) error {
	_, err := s.SQL.Exec(
		`INSERT INTO settings(key, value) VALUES(?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
		key, value,
	)
	return err
}

// GetPublicSettings returns non-secret user preferences.
func (s *Store) GetPublicSettings() (map[string]string, error) {
	rows, err := s.SQL.Query(`SELECT key, value FROM settings WHERE key NOT LIKE 'auth_%'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := make(map[string]string)
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		m[k] = v
	}
	return m, rows.Err()
}

func (s *Store) GetBudget(month string) (Budget, error) {
	if month == "" {
		month = "default"
	}
	var b Budget
	err := s.SQL.QueryRow(`SELECT month, limit_cents, daily_limit_cents, updated_at FROM budgets WHERE month = ?`, month).
		Scan(&b.Month, &b.LimitCents, &b.DailyLimitCents, &b.UpdatedAt)
	if err == nil {
		b.IsOverride = month != "default"
		return b, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Budget{}, err
	}
	// Fall back to default budget
	err = s.SQL.QueryRow(`SELECT limit_cents, daily_limit_cents, updated_at FROM budgets WHERE month = 'default'`).
		Scan(&b.LimitCents, &b.DailyLimitCents, &b.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Budget{Month: month}, nil
	}
	b.Month = month
	b.IsOverride = false
	return b, err
}

func (s *Store) ListBudgets() ([]Budget, error) {
	rows, err := s.SQL.Query(`SELECT month, limit_cents, daily_limit_cents, updated_at FROM budgets ORDER BY month ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Budget
	for rows.Next() {
		var b Budget
		if err := rows.Scan(&b.Month, &b.LimitCents, &b.DailyLimitCents, &b.UpdatedAt); err != nil {
			return nil, err
		}
		b.IsOverride = b.Month != "default"
		out = append(out, b)
	}
	if out == nil {
		out = []Budget{}
	}
	return out, rows.Err()
}

func (s *Store) SetBudget(month string, limitCents, dailyLimitCents int64) (Budget, error) {
	if month != "default" && !ValidateMonth(month) {
		return Budget{}, errors.New("月份格式应为 default 或 YYYY-MM")
	}
	if limitCents < 0 || dailyLimitCents < 0 {
		return Budget{}, errors.New("预算金额不能为负数")
	}
	now := NowISO()
	_, err := s.SQL.Exec(
		`INSERT INTO budgets(month, limit_cents, daily_limit_cents, updated_at)
		 VALUES(?, ?, ?, ?)
		 ON CONFLICT(month) DO UPDATE SET limit_cents = excluded.limit_cents, daily_limit_cents = excluded.daily_limit_cents, updated_at = excluded.updated_at`,
		month, limitCents, dailyLimitCents, now,
	)
	if err != nil {
		return Budget{}, err
	}
	return Budget{
		Month:           month,
		LimitCents:      limitCents,
		DailyLimitCents: dailyLimitCents,
		IsOverride:      month != "default",
		UpdatedAt:       now,
	}, nil
}

func cleanMealType(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "breakfast", "早", "早餐":
		return "breakfast"
	case "lunch", "午", "午餐", "午饭":
		return "lunch"
	case "dinner", "晚", "晚餐", "晚饭":
		return "dinner"
	case "snack", "加餐", "夜宵", "零食", "下午茶":
		return "snack"
	case "drink", "饮品", "咖啡", "奶茶":
		return "drink"
	default:
		return ""
	}
}

func cleanFoodItems(raw string) string {
	txt := strings.TrimSpace(raw)
	if len([]rune(txt)) > 120 {
		txt = string([]rune(txt)[:120])
	}
	return txt
}

func splitDishNames(raw string) []string {
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == '，' || r == '、' || r == '+' || r == '＋' || r == '/' || r == ';' || r == '；'
	})
	seen := make(map[string]bool, len(parts))
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

// CreateTransaction inserts a single expense idempotently by client_tx_id.
func (s *Store) CreateTransaction(in CreateTxInput) (Transaction, bool, error) {
	if in.AmountCents <= 0 || in.AmountCents > 9999999999 {
		return Transaction{}, false, errors.New("金额必须大于 0")
	}
	if in.TxDate == "" {
		in.TxDate = TodayCN()
	}
	if !ValidateDate(in.TxDate) {
		return Transaction{}, false, errors.New("日期格式须为 YYYY-MM-DD")
	}
	if in.TxTime == "" {
		in.TxTime = NowTimeCN()
	}
	if !reTime.MatchString(in.TxTime) {
		in.TxTime = NowTimeCN()
	}
	if in.CategoryID <= 0 {
		if err := s.SQL.QueryRow(`SELECT id FROM categories WHERE archived = 0 ORDER BY sort_order ASC, id ASC LIMIT 1`).Scan(&in.CategoryID); err != nil {
			return Transaction{}, false, errors.New("请先选择分类")
		}
	}
	if in.AccountID <= 0 {
		if err := s.SQL.QueryRow(`SELECT id FROM accounts WHERE archived = 0 ORDER BY sort_order ASC, id ASC LIMIT 1`).Scan(&in.AccountID); err != nil {
			return Transaction{}, false, errors.New("请先选择支付方式")
		}
	}
	clientID := strings.TrimSpace(in.ClientTxID)
	if clientID == "" {
		clientID = randomClientTxID()
	}
	source := strings.TrimSpace(in.ImportSource)
	if source == "" {
		source = "manual"
	}
	note := strings.TrimSpace(in.Note)
	tags := cleanTags(in.Tags)
	foodItems := cleanFoodItems(in.FoodItems)
	mealType := cleanMealType(in.MealType)
	now := NowISO()

	// Check existing idempotent entry first
	var existingID int64
	err := s.SQL.QueryRow(`SELECT id FROM transactions WHERE client_tx_id = ?`, clientID).Scan(&existingID)
	if err == nil {
		tx, err := s.GetTransactionByID(existingID)
		return tx, false, err
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Transaction{}, false, err
	}

	res, err := s.SQL.Exec(
		`INSERT INTO transactions(client_tx_id, tx_type, amount_cents, category_id, account_id, tx_date, tx_time, note, tags, food_items, meal_type, import_source, created_at, updated_at)
		 VALUES(?, 'expense', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		clientID, in.AmountCents, in.CategoryID, in.AccountID, in.TxDate, in.TxTime, note, tags, foodItems, mealType, source, now, now,
	)
	if err != nil {
		return Transaction{}, false, err
	}
	id, _ := res.LastInsertId()
	tx, err := s.GetTransactionByID(id)
	if err == nil {
		s.MaybeDailyBackup()
	}
	return tx, true, err
}

func (s *Store) GetTransactionByID(id int64) (Transaction, error) {
	var t Transaction
	err := s.SQL.QueryRow(`
SELECT t.id, t.client_tx_id, t.tx_type, t.amount_cents,
       t.category_id, c.name, c.icon_key, c.color_hex,
       t.account_id, a.name, a.icon_key,
       t.tx_date, t.tx_time, t.note, t.tags, t.food_items, t.meal_type, t.import_source, t.created_at, t.updated_at
FROM transactions t
JOIN categories c ON c.id = t.category_id
JOIN accounts a ON a.id = t.account_id
WHERE t.id = ?`, id).Scan(
		&t.ID, &t.ClientTxID, &t.TxType, &t.AmountCents,
		&t.CategoryID, &t.CategoryName, &t.CategoryIcon, &t.CategoryHex,
		&t.AccountID, &t.AccountName, &t.AccountIcon,
		&t.TxDate, &t.TxTime, &t.Note, &t.Tags, &t.FoodItems, &t.MealType, &t.ImportSource, &t.CreatedAt, &t.UpdatedAt,
	)
	return t, err
}

func (s *Store) UpdateTransaction(id int64, in UpdateTxInput) (Transaction, error) {
	cur, err := s.GetTransactionByID(id)
	if err != nil {
		return Transaction{}, err
	}
	if in.AmountCents != nil {
		if *in.AmountCents <= 0 {
			return Transaction{}, errors.New("金额必须大于 0")
		}
		cur.AmountCents = *in.AmountCents
	}
	if in.CategoryID != nil && *in.CategoryID > 0 {
		cur.CategoryID = *in.CategoryID
	}
	if in.AccountID != nil && *in.AccountID > 0 {
		cur.AccountID = *in.AccountID
	}
	if in.TxDate != nil {
		if !ValidateDate(*in.TxDate) {
			return Transaction{}, errors.New("日期格式须为 YYYY-MM-DD")
		}
		cur.TxDate = *in.TxDate
	}
	if in.TxTime != nil && reTime.MatchString(*in.TxTime) {
		cur.TxTime = *in.TxTime
	}
	if in.Note != nil {
		cur.Note = strings.TrimSpace(*in.Note)
	}
	if in.Tags != nil {
		cur.Tags = cleanTags(*in.Tags)
	}
	if in.FoodItems != nil {
		cur.FoodItems = cleanFoodItems(*in.FoodItems)
	}
	if in.MealType != nil {
		cur.MealType = cleanMealType(*in.MealType)
	}
	now := NowISO()
	_, err = s.SQL.Exec(
		`UPDATE transactions SET amount_cents = ?, category_id = ?, account_id = ?, tx_date = ?, tx_time = ?, note = ?, tags = ?, food_items = ?, meal_type = ?, updated_at = ?
		 WHERE id = ? AND deleted_at IS NULL`,
		cur.AmountCents, cur.CategoryID, cur.AccountID, cur.TxDate, cur.TxTime, cur.Note, cur.Tags, cur.FoodItems, cur.MealType, now, id,
	)
	if err != nil {
		return Transaction{}, err
	}
	s.MaybeDailyBackup()
	return s.GetTransactionByID(id)
}

func (s *Store) SoftDeleteTransaction(id int64) error {
	res, err := s.SQL.Exec(
		`UPDATE transactions SET deleted_at = ?, updated_at = ? WHERE id = ? AND deleted_at IS NULL`,
		NowISO(), NowISO(), id,
	)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (s *Store) RestoreTransaction(id int64) (Transaction, error) {
	res, err := s.SQL.Exec(
		`UPDATE transactions SET deleted_at = NULL, updated_at = ? WHERE id = ? AND deleted_at IS NOT NULL`,
		NowISO(), id,
	)
	if err != nil {
		return Transaction{}, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return Transaction{}, sql.ErrNoRows
	}
	return s.GetTransactionByID(id)
}

type TxFilter struct {
	Date       string
	Month      string
	CategoryID int64
	AccountID  int64
	Query      string
	Limit      int
	Offset     int
}

func (s *Store) ListTransactions(f TxFilter) ([]Transaction, error) {
	var where []string
	var args []any
	where = append(where, "t.deleted_at IS NULL", "t.tx_type = 'expense'")

	if f.Date != "" && ValidateDate(f.Date) {
		where = append(where, "t.tx_date = ?")
		args = append(args, f.Date)
	} else if f.Month != "" && ValidateMonth(f.Month) {
		where = append(where, "t.tx_date LIKE ?")
		args = append(args, f.Month+"-%")
	}
	if f.CategoryID > 0 {
		where = append(where, "t.category_id = ?")
		args = append(args, f.CategoryID)
	}
	if f.AccountID > 0 {
		where = append(where, "t.account_id = ?")
		args = append(args, f.AccountID)
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		like := "%" + q + "%"
		where = append(where, "(t.note LIKE ? OR t.food_items LIKE ? OR t.tags LIKE ? OR c.name LIKE ? OR a.name LIKE ?)")
		args = append(args, like, like, like, like, like)
	}

	limit := f.Limit
	if limit <= 0 || limit > 1000 {
		limit = 300
	}
	offset := f.Offset
	if offset < 0 {
		offset = 0
	}

	query := fmt.Sprintf(`
SELECT t.id, t.client_tx_id, t.tx_type, t.amount_cents,
       t.category_id, c.name, c.icon_key, c.color_hex,
       t.account_id, a.name, a.icon_key,
       t.tx_date, t.tx_time, t.note, t.tags, t.food_items, t.meal_type, t.import_source, t.created_at, t.updated_at
FROM transactions t
JOIN categories c ON c.id = t.category_id
JOIN accounts a ON a.id = t.account_id
WHERE %s
ORDER BY t.tx_date DESC, t.tx_time DESC, t.id DESC
LIMIT ? OFFSET ?`, strings.Join(where, " AND "))

	args = append(args, limit, offset)
	rows, err := s.SQL.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []Transaction
	for rows.Next() {
		var t Transaction
		if err := rows.Scan(
			&t.ID, &t.ClientTxID, &t.TxType, &t.AmountCents,
			&t.CategoryID, &t.CategoryName, &t.CategoryIcon, &t.CategoryHex,
			&t.AccountID, &t.AccountName, &t.AccountIcon,
			&t.TxDate, &t.TxTime, &t.Note, &t.Tags, &t.FoodItems, &t.MealType, &t.ImportSource, &t.CreatedAt, &t.UpdatedAt,
		); err != nil {
			return nil, err
		}
		list = append(list, t)
	}
	if list == nil {
		list = []Transaction{}
	}
	return list, rows.Err()
}

func daysInMonth(ym string) (int, string, error) {
	t, err := time.ParseInLocation("2006-01", ym, CNLoc)
	if err != nil {
		return 0, "", err
	}
	next := t.AddDate(0, 1, 0)
	prev := t.AddDate(0, -1, 0)
	days := int(next.Sub(t).Hours() / 24)
	return days, prev.Format("2006-01"), nil
}

func computeHeatLevel(cents, dailyThreshold int64) int {
	if cents <= 0 {
		return 0
	}
	base := dailyThreshold
	if base <= 0 {
		base = 10000 // ¥100 fallback scale
	}
	ratio := float64(cents) / float64(base)
	switch {
	case ratio < 0.45:
		return 1
	case ratio < 0.85:
		return 2
	case ratio <= 1.2:
		return 3
	default:
		return 4
	}
}

func (s *Store) GetMonthSummary(ym string) (MonthSummary, error) {
	if ym == "" {
		ym = CurrentMonthCN()
	}
	if !ValidateMonth(ym) {
		return MonthSummary{}, errors.New("月份格式须为 YYYY-MM")
	}
	dim, prevYM, err := daysInMonth(ym)
	if err != nil {
		return MonthSummary{}, err
	}

	budget, err := s.GetBudget(ym)
	if err != nil {
		return MonthSummary{}, err
	}

	var totalCents int64
	var count int
	if err := s.SQL.QueryRow(
		`SELECT COALESCE(SUM(amount_cents), 0), COUNT(*) FROM transactions WHERE deleted_at IS NULL AND tx_type = 'expense' AND tx_date LIKE ?`,
		ym+"-%",
	).Scan(&totalCents, &count); err != nil {
		return MonthSummary{}, err
	}

	var prevCents int64
	_ = s.SQL.QueryRow(
		`SELECT COALESCE(SUM(amount_cents), 0) FROM transactions WHERE deleted_at IS NULL AND tx_type = 'expense' AND tx_date LIKE ?`,
		prevYM+"-%",
	).Scan(&prevCents)

	today := TodayCN()
	var todayCents int64
	_ = s.SQL.QueryRow(
		`SELECT COALESCE(SUM(amount_cents), 0) FROM transactions WHERE deleted_at IS NULL AND tx_type = 'expense' AND tx_date = ?`,
		today,
	).Scan(&todayCents)

	// Daily threshold for heatmap and overspend red dot
	dailyThreshold := budget.DailyLimitCents
	if dailyThreshold <= 0 && budget.LimitCents > 0 && dim > 0 {
		dailyThreshold = budget.LimitCents / int64(dim)
	}

	// Daily breakdown
	dayMap := make(map[string]struct {
		total int64
		count int
	})
	rows, err := s.SQL.Query(
		`SELECT tx_date, COALESCE(SUM(amount_cents), 0), COUNT(*)
		 FROM transactions
		 WHERE deleted_at IS NULL AND tx_type = 'expense' AND tx_date LIKE ?
		 GROUP BY tx_date`,
		ym+"-%",
	)
	if err != nil {
		return MonthSummary{}, err
	}
	for rows.Next() {
		var d string
		var tot int64
		var cnt int
		if err := rows.Scan(&d, &tot, &cnt); err != nil {
			rows.Close()
			return MonthSummary{}, err
		}
		dayMap[d] = struct {
			total int64
			count int
		}{total: tot, count: cnt}
	}
	rows.Close()

	days := make([]DayStat, 0, dim)
	for d := 1; d <= dim; d++ {
		ds := fmt.Sprintf("%s-%02d", ym, d)
		item := dayMap[ds]
		over := dailyThreshold > 0 && item.total > dailyThreshold
		days = append(days, DayStat{
			Date:       ds,
			Day:        d,
			TotalCents: item.total,
			Count:      item.count,
			OverBudget: over,
			HeatLevel:  computeHeatLevel(item.total, dailyThreshold),
		})
	}

	// Category breakdown
	catRows, err := s.SQL.Query(`
SELECT t.category_id, c.name, c.icon_key, c.color_hex, COALESCE(SUM(t.amount_cents), 0) AS tot, COUNT(*)
FROM transactions t
JOIN categories c ON c.id = t.category_id
WHERE t.deleted_at IS NULL AND t.tx_type = 'expense' AND t.tx_date LIKE ?
GROUP BY t.category_id, c.name, c.icon_key, c.color_hex
ORDER BY tot DESC`, ym+"-%")
	if err != nil {
		return MonthSummary{}, err
	}
	cats := make([]CategoryStat, 0)
	for catRows.Next() {
		var cs CategoryStat
		if err := catRows.Scan(&cs.CategoryID, &cs.CategoryName, &cs.IconKey, &cs.ColorHex, &cs.TotalCents, &cs.Count); err != nil {
			catRows.Close()
			return MonthSummary{}, err
		}
		if totalCents > 0 {
			cs.Percent = float64(cs.TotalCents) * 100.0 / float64(totalCents)
		}
		cats = append(cats, cs)
	}
	catRows.Close()

	// Elapsed / remaining days calculation
	curYM := CurrentMonthCN()
	elapsedDays := dim
	remainingDays := 0
	if ym == curYM {
		todayDay := time.Now().In(CNLoc).Day()
		elapsedDays = todayDay
		remainingDays = dim - todayDay + 1
		if remainingDays < 1 {
			remainingDays = 1
		}
	} else if ym > curYM {
		elapsedDays = 0
		remainingDays = dim
	}

	var dailyAvg int64
	if elapsedDays > 0 {
		dailyAvg = totalCents / int64(elapsedDays)
	}

	var usedPct float64
	var remainingCents int64
	var dailySpendable int64
	if budget.LimitCents > 0 {
		usedPct = float64(totalCents) * 100.0 / float64(budget.LimitCents)
		remainingCents = budget.LimitCents - totalCents
		if remainingCents > 0 && remainingDays > 0 {
			dailySpendable = remainingCents / int64(remainingDays)
		}
	}

	return MonthSummary{
		Month:               ym,
		TotalCents:          totalCents,
		Count:               count,
		PrevMonthCents:      prevCents,
		BudgetLimitCents:    budget.LimitCents,
		BudgetUsedPct:       usedPct,
		RemainingCents:      remainingCents,
		DailyThresholdCents: dailyThreshold,
		DailySpendableCents: dailySpendable,
		DailyAvgCents:       dailyAvg,
		DaysInMonth:         dim,
		ElapsedDays:         elapsedDays,
		RemainingDays:       remainingDays,
		TodayDate:           today,
		TodayCents:          todayCents,
		Days:                days,
		Categories:          cats,
	}, nil
}

func (s *Store) GetYearAnalytics(year string) (YearAnalytics, error) {
	if year == "" {
		year = time.Now().In(CNLoc).Format("2006")
	}
	if !ValidateYear(year) {
		return YearAnalytics{}, errors.New("年份格式须为 YYYY")
	}

	var totalCents int64
	var count int
	if err := s.SQL.QueryRow(
		`SELECT COALESCE(SUM(amount_cents), 0), COUNT(*) FROM transactions WHERE deleted_at IS NULL AND tx_type = 'expense' AND tx_date LIKE ?`,
		year+"-%",
	).Scan(&totalCents, &count); err != nil {
		return YearAnalytics{}, err
	}

	mMap := make(map[string]struct {
		total int64
		count int
	})
	rows, err := s.SQL.Query(
		`SELECT substr(tx_date, 1, 7) AS ym, COALESCE(SUM(amount_cents), 0), COUNT(*)
		 FROM transactions
		 WHERE deleted_at IS NULL AND tx_type = 'expense' AND tx_date LIKE ?
		 GROUP BY ym`,
		year+"-%",
	)
	if err != nil {
		return YearAnalytics{}, err
	}
	for rows.Next() {
		var ym string
		var tot int64
		var cnt int
		if err := rows.Scan(&ym, &tot, &cnt); err != nil {
			rows.Close()
			return YearAnalytics{}, err
		}
		mMap[ym] = struct {
			total int64
			count int
		}{total: tot, count: cnt}
	}
	rows.Close()

	months := make([]YearMonthBar, 0, 12)
	activeMonths := 0
	for m := 1; m <= 12; m++ {
		ym := fmt.Sprintf("%s-%02d", year, m)
		item := mMap[ym]
		if item.total > 0 {
			activeMonths++
		}
		months = append(months, YearMonthBar{
			Month:      ym,
			Label:      fmt.Sprintf("%d月", m),
			TotalCents: item.total,
			Count:      item.count,
		})
	}

	catRows, err := s.SQL.Query(`
SELECT t.category_id, c.name, c.icon_key, c.color_hex, COALESCE(SUM(t.amount_cents), 0) AS tot, COUNT(*)
FROM transactions t
JOIN categories c ON c.id = t.category_id
WHERE t.deleted_at IS NULL AND t.tx_type = 'expense' AND t.tx_date LIKE ?
GROUP BY t.category_id, c.name, c.icon_key, c.color_hex
ORDER BY tot DESC`, year+"-%")
	if err != nil {
		return YearAnalytics{}, err
	}
	cats := make([]CategoryStat, 0)
	for catRows.Next() {
		var cs CategoryStat
		if err := catRows.Scan(&cs.CategoryID, &cs.CategoryName, &cs.IconKey, &cs.ColorHex, &cs.TotalCents, &cs.Count); err != nil {
			catRows.Close()
			return YearAnalytics{}, err
		}
		if totalCents > 0 {
			cs.Percent = float64(cs.TotalCents) * 100.0 / float64(totalCents)
		}
		cats = append(cats, cs)
	}
	catRows.Close()

	topRows, err := s.SQL.Query(`
SELECT t.id, t.client_tx_id, t.tx_type, t.amount_cents,
       t.category_id, c.name, c.icon_key, c.color_hex,
       t.account_id, a.name, a.icon_key,
       t.tx_date, t.tx_time, t.note, t.tags, t.food_items, t.meal_type, t.import_source, t.created_at, t.updated_at
FROM transactions t
JOIN categories c ON c.id = t.category_id
JOIN accounts a ON a.id = t.account_id
WHERE t.deleted_at IS NULL AND t.tx_type = 'expense' AND t.tx_date LIKE ?
ORDER BY t.amount_cents DESC, t.tx_date DESC
LIMIT 10`, year+"-%")
	if err != nil {
		return YearAnalytics{}, err
	}
	top := make([]Transaction, 0)
	for topRows.Next() {
		var t Transaction
		if err := topRows.Scan(
			&t.ID, &t.ClientTxID, &t.TxType, &t.AmountCents,
			&t.CategoryID, &t.CategoryName, &t.CategoryIcon, &t.CategoryHex,
			&t.AccountID, &t.AccountName, &t.AccountIcon,
			&t.TxDate, &t.TxTime, &t.Note, &t.Tags, &t.FoodItems, &t.MealType, &t.ImportSource, &t.CreatedAt, &t.UpdatedAt,
		); err != nil {
			topRows.Close()
			return YearAnalytics{}, err
		}
		top = append(top, t)
	}
	topRows.Close()

	var avg int64
	if activeMonths > 0 {
		avg = totalCents / int64(activeMonths)
	}

	return YearAnalytics{
		Year:        year,
		TotalCents:  totalCents,
		Count:       count,
		MonthlyAvg:  avg,
		Months:      months,
		Categories:  cats,
		TopExpenses: top,
	}, nil
}

func mealLabelCN(mt string) string {
	switch mt {
	case "breakfast":
		return "早餐"
	case "lunch":
		return "午餐"
	case "dinner":
		return "晚餐"
	case "snack":
		return "加餐夜宵"
	case "drink":
		return "饮品咖啡"
	default:
		return "其他美食"
	}
}

func (s *Store) GetFoodAnalytics(ym string) (FoodAnalytics, error) {
	if ym == "" {
		ym = CurrentMonthCN()
	}
	if !ValidateMonth(ym) {
		return FoodAnalytics{}, errors.New("月份格式须为 YYYY-MM")
	}
	dim, _, err := daysInMonth(ym)
	if err != nil {
		return FoodAnalytics{}, err
	}

	var monthAllCents int64
	_ = s.SQL.QueryRow(
		`SELECT COALESCE(SUM(amount_cents), 0) FROM transactions WHERE deleted_at IS NULL AND tx_type = 'expense' AND tx_date LIKE ?`,
		ym+"-%",
	).Scan(&monthAllCents)

	rows, err := s.SQL.Query(`
SELECT t.id, t.client_tx_id, t.tx_type, t.amount_cents,
       t.category_id, c.name, c.icon_key, c.color_hex,
       t.account_id, a.name, a.icon_key,
       t.tx_date, t.tx_time, t.note, t.tags, t.food_items, t.meal_type, t.import_source, t.created_at, t.updated_at
FROM transactions t
JOIN categories c ON c.id = t.category_id
JOIN accounts a ON a.id = t.account_id
WHERE t.deleted_at IS NULL AND t.tx_type = 'expense' AND t.tx_date LIKE ?
  AND (
    t.food_items != '' OR t.meal_type != ''
    OR c.icon_key IN ('i-bowl', 'i-cup')
    OR c.name LIKE '%餐%' OR c.name LIKE '%食%' OR c.name LIKE '%饮%' OR c.name LIKE '%饭%' OR c.name LIKE '%果%' OR c.name LIKE '%零食%' OR c.name LIKE '%外卖%'
  )
ORDER BY t.tx_date DESC, t.tx_time DESC, t.id DESC`, ym+"-%")
	if err != nil {
		return FoodAnalytics{}, err
	}
	defer rows.Close()

	txs := make([]Transaction, 0)
	var foodTotal int64
	mealBuckets := map[string]*MealStat{
		"breakfast": {MealType: "breakfast", Label: "早餐"},
		"lunch":     {MealType: "lunch", Label: "午餐"},
		"dinner":    {MealType: "dinner", Label: "晚餐"},
		"snack":     {MealType: "snack", Label: "加餐夜宵"},
		"drink":     {MealType: "drink", Label: "饮品咖啡"},
		"other":     {MealType: "other", Label: "未分餐次"},
	}
	dishMap := make(map[string]*DishStat)

	for rows.Next() {
		var t Transaction
		if err := rows.Scan(
			&t.ID, &t.ClientTxID, &t.TxType, &t.AmountCents,
			&t.CategoryID, &t.CategoryName, &t.CategoryIcon, &t.CategoryHex,
			&t.AccountID, &t.AccountName, &t.AccountIcon,
			&t.TxDate, &t.TxTime, &t.Note, &t.Tags, &t.FoodItems, &t.MealType, &t.ImportSource, &t.CreatedAt, &t.UpdatedAt,
		); err != nil {
			return FoodAnalytics{}, err
		}
		txs = append(txs, t)
		foodTotal += t.AmountCents

		mk := t.MealType
		if mk == "" {
			if t.CategoryIcon == "i-cup" || strings.Contains(t.CategoryName, "饮") {
				mk = "drink"
			} else {
				mk = "other"
			}
		}
		if b, ok := mealBuckets[mk]; ok {
			b.TotalCents += t.AmountCents
			b.Count++
		}

		// Aggregate individual dish names (fall back to note if food_items empty)
		dishSource := strings.TrimSpace(t.FoodItems)
		if dishSource == "" {
			dishSource = strings.TrimSpace(t.Note)
		}
		if dishSource != "" {
			names := splitDishNames(dishSource)
			shareCents := t.AmountCents
			if len(names) > 1 {
				shareCents = t.AmountCents / int64(len(names))
			}
			for _, name := range names {
				ds, ok := dishMap[name]
				if !ok {
					ds = &DishStat{Name: name, LastDate: t.TxDate}
					dishMap[name] = ds
				}
				ds.Count++
				ds.TotalCents += shareCents
				if t.TxDate > ds.LastDate {
					ds.LastDate = t.TxDate
				}
			}
		}
	}
	if err := rows.Err(); err != nil {
		return FoodAnalytics{}, err
	}

	mealOrder := []string{"breakfast", "lunch", "dinner", "snack", "drink", "other"}
	byMeal := make([]MealStat, 0, len(mealOrder))
	for _, k := range mealOrder {
		b := mealBuckets[k]
		if k == "other" && b.Count == 0 {
			continue
		}
		if foodTotal > 0 {
			b.Percent = float64(b.TotalCents) * 100.0 / float64(foodTotal)
		}
		byMeal = append(byMeal, *b)
	}

	topDishes := make([]DishStat, 0, len(dishMap))
	for _, ds := range dishMap {
		if ds.Count > 0 {
			ds.AvgCents = ds.TotalCents / int64(ds.Count)
		}
		topDishes = append(topDishes, *ds)
	}
	sort.Slice(topDishes, func(i, j int) bool {
		if topDishes[i].Count != topDishes[j].Count {
			return topDishes[i].Count > topDishes[j].Count
		}
		return topDishes[i].TotalCents > topDishes[j].TotalCents
	})
	if len(topDishes) > 16 {
		topDishes = topDishes[:16]
	}

	// Build smart quick-pick dishes from recent history + sensible defaults
	quickDishes := s.GetQuickDishes(12)

	curYM := CurrentMonthCN()
	elapsedDays := dim
	if ym == curYM {
		elapsedDays = time.Now().In(CNLoc).Day()
		if elapsedDays < 1 {
			elapsedDays = 1
		}
	} else if ym > curYM {
		elapsedDays = 0
	}

	var dailyAvg, avgPerMeal int64
	if elapsedDays > 0 {
		dailyAvg = foodTotal / int64(elapsedDays)
	}
	if len(txs) > 0 {
		avgPerMeal = foodTotal / int64(len(txs))
	}
	var sharePct float64
	if monthAllCents > 0 {
		sharePct = float64(foodTotal) * 100.0 / float64(monthAllCents)
	}

	return FoodAnalytics{
		Month:         ym,
		TotalCents:    foodTotal,
		Count:         len(txs),
		MonthAllCents: monthAllCents,
		FoodSharePct:  sharePct,
		DailyAvgCents: dailyAvg,
		AvgPerMeal:    avgPerMeal,
		ByMeal:        byMeal,
		TopDishes:     topDishes,
		QuickDishes:   quickDishes,
		Transactions:  txs,
	}, nil
}

// GetQuickDishes returns most frequently eaten historical dishes padded with friendly defaults.
func (s *Store) GetQuickDishes(limit int) []string {
	if limit <= 0 {
		limit = 10
	}
	counts := make(map[string]int)
	rows, err := s.SQL.Query(`SELECT food_items FROM transactions WHERE deleted_at IS NULL AND food_items != '' ORDER BY id DESC LIMIT 300`)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var fi string
			if err := rows.Scan(&fi); err == nil {
				for _, name := range splitDishNames(fi) {
					counts[name]++
				}
			}
		}
	}
	type pair struct {
		name string
		n    int
	}
	var pairs []pair
	for k, v := range counts {
		pairs = append(pairs, pair{name: k, n: v})
	}
	sort.Slice(pairs, func(i, j int) bool {
		if pairs[i].n != pairs[j].n {
			return pairs[i].n > pairs[j].n
		}
		return pairs[i].name < pairs[j].name
	})

	out := make([]string, 0, limit)
	seen := make(map[string]bool)
	for _, p := range pairs {
		if len(out) >= limit {
			break
		}
		out = append(out, p.name)
		seen[p.name] = true
	}
	defaults := []string{"牛肉面", "拿铁", "盖浇饭", "麻辣烫", "早餐豆浆包子", "奶茶", "水果", "轻食沙拉", "烧烤", "小零食"}
	for _, d := range defaults {
		if len(out) >= limit {
			break
		}
		if !seen[d] {
			out = append(out, d)
			seen[d] = true
		}
	}
	return out
}

func (s *Store) ExportJSON() (ExportBundle, error) {
	cats, err := s.ListCategories(true)
	if err != nil {
		return ExportBundle{}, err
	}
	accs, err := s.ListAccounts(true)
	if err != nil {
		return ExportBundle{}, err
	}
	budgets, err := s.ListBudgets()
	if err != nil {
		return ExportBundle{}, err
	}
	settings, err := s.GetPublicSettings()
	if err != nil {
		return ExportBundle{}, err
	}
	txs, err := s.ListTransactions(TxFilter{Limit: 100000})
	if err != nil {
		return ExportBundle{}, err
	}
	return ExportBundle{
		Version:      "1.1.0",
		ExportedAt:   NowISO(),
		Categories:   cats,
		Accounts:     accs,
		Budgets:      budgets,
		Settings:     settings,
		Transactions: txs,
	}, nil
}

// ImportJSON idempotently merges a backup bundle without duplicating existing client_tx_id rows.
func (s *Store) ImportJSON(bundle ExportBundle) (imported int, skipped int, err error) {
	// Ensure categories & accounts by name mapping
	curCats, err := s.ListCategories(true)
	if err != nil {
		return 0, 0, err
	}
	catByName := make(map[string]int64, len(curCats))
	for _, c := range curCats {
		catByName[c.Name] = c.ID
	}
	for _, c := range bundle.Categories {
		if _, ok := catByName[c.Name]; !ok && strings.TrimSpace(c.Name) != "" {
			created, err := s.CreateCategory(c.Name, c.IconKey, c.ColorHex)
			if err == nil {
				catByName[created.Name] = created.ID
			}
		}
	}

	curAccs, err := s.ListAccounts(true)
	if err != nil {
		return 0, 0, err
	}
	accByName := make(map[string]int64, len(curAccs))
	for _, a := range curAccs {
		accByName[a.Name] = a.ID
	}
	for _, a := range bundle.Accounts {
		if _, ok := accByName[a.Name]; !ok && strings.TrimSpace(a.Name) != "" {
			created, err := s.CreateAccount(a.Name, a.IconKey)
			if err == nil {
				accByName[created.Name] = created.ID
			}
		}
	}

	for _, b := range bundle.Budgets {
		if b.Month == "default" || ValidateMonth(b.Month) {
			_, _ = s.SetBudget(b.Month, b.LimitCents, b.DailyLimitCents)
		}
	}

	for _, t := range bundle.Transactions {
		if t.AmountCents <= 0 || !ValidateDate(t.TxDate) {
			skipped++
			continue
		}
		catID := catByName[t.CategoryName]
		if catID == 0 {
			catID = t.CategoryID
		}
		accID := accByName[t.AccountName]
		if accID == 0 {
			accID = t.AccountID
		}
		src := t.ImportSource
		if src == "" {
			src = "json_import"
		}
		_, created, err := s.CreateTransaction(CreateTxInput{
			ClientTxID:   t.ClientTxID,
			AmountCents:  t.AmountCents,
			CategoryID:   catID,
			AccountID:    accID,
			TxDate:       t.TxDate,
			TxTime:       t.TxTime,
			Note:         t.Note,
			Tags:         t.Tags,
			FoodItems:    t.FoodItems,
			MealType:     t.MealType,
			ImportSource: src,
		})
		if err != nil {
			skipped++
			continue
		}
		if created {
			imported++
		} else {
			skipped++
		}
	}
	return imported, skipped, nil
}
