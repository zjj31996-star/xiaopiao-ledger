package db

import (
	"testing"
)

func TestStoreCRUDIdempotencyAndAnalytics(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(dir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	cats, err := store.ListCategories(false)
	if err != nil || len(cats) != 10 {
		t.Fatalf("expected 10 builtin categories, got %d (err=%v)", len(cats), err)
	}
	accs, err := store.ListAccounts(false)
	if err != nil || len(accs) != 5 {
		t.Fatalf("expected 5 builtin accounts, got %d (err=%v)", len(accs), err)
	}

	// Idempotent creation via client_tx_id
	tx1, created, err := store.CreateTransaction(CreateTxInput{
		ClientTxID:  "offline-uuid-001",
		AmountCents: 2850,
		CategoryID:  cats[0].ID,
		AccountID:   accs[0].ID,
		TxDate:      "2026-12-24",
		TxTime:      "12:30",
		Note:        "加蛋牛肉面",
		Tags:        "#午饭, 外卖, 午饭",
	})
	if err != nil || !created {
		t.Fatalf("create tx1 failed: created=%v err=%v", created, err)
	}
	if tx1.Tags != "午饭,外卖" {
		t.Fatalf("expected cleaned tags '午饭,外卖', got %q", tx1.Tags)
	}

	// Duplicate retry with same client_tx_id must not create a second row
	txDup, created2, err := store.CreateTransaction(CreateTxInput{
		ClientTxID:  "offline-uuid-001",
		AmountCents: 2850,
		CategoryID:  cats[0].ID,
		AccountID:   accs[0].ID,
		TxDate:      "2026-12-24",
	})
	if err != nil || created2 || txDup.ID != tx1.ID {
		t.Fatalf("idempotency failed: created=%v id=%d want=%d err=%v", created2, txDup.ID, tx1.ID, err)
	}

	// Second expense on same day
	tx2, _, err := store.CreateTransaction(CreateTxInput{
		ClientTxID:  "offline-uuid-002",
		AmountCents: 15000,
		CategoryID:  cats[3].ID,
		AccountID:   accs[1].ID,
		TxDate:      "2026-12-24",
		TxTime:      "19:10",
		Note:        "超市采购",
	})
	if err != nil {
		t.Fatalf("create tx2: %v", err)
	}

	// Set budget & check month summary
	if _, err := store.SetBudget("2026-12", 310000, 10000); err != nil {
		t.Fatalf("set budget: %v", err)
	}
	ms, err := store.GetMonthSummary("2026-12")
	if err != nil {
		t.Fatalf("month summary: %v", err)
	}
	if ms.TotalCents != 17850 || ms.Count != 2 {
		t.Fatalf("unexpected month total: %d count=%d", ms.TotalCents, ms.Count)
	}
	if !ms.Days[23].OverBudget || ms.Days[23].TotalCents != 17850 {
		t.Fatalf("expected Dec 24 over daily threshold 10000: %+v", ms.Days[23])
	}

	// Soft delete & restore
	if err := store.SoftDeleteTransaction(tx2.ID); err != nil {
		t.Fatalf("soft delete: %v", err)
	}
	ms2, _ := store.GetMonthSummary("2026-12")
	if ms2.TotalCents != 2850 {
		t.Fatalf("expected total 2850 after delete, got %d", ms2.TotalCents)
	}
	if _, err := store.RestoreTransaction(tx2.ID); err != nil {
		t.Fatalf("restore: %v", err)
	}

	// Online backup & export/import roundtrip
	bk, err := store.CreateBackup("test-snap")
	if err != nil || bk.SizeBytes == 0 {
		t.Fatalf("backup failed: %+v err=%v", bk, err)
	}
	bundle, err := store.ExportJSON()
	if err != nil || len(bundle.Transactions) != 2 {
		t.Fatalf("export json failed: len=%d err=%v", len(bundle.Transactions), err)
	}
	imp, skip, err := store.ImportJSON(bundle)
	if err != nil || imp != 0 || skip != 2 {
		t.Fatalf("re-import should skip duplicates: imp=%d skip=%d err=%v", imp, skip, err)
	}
}

func TestFoodAnalyticsAndDishes(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer store.Close()

	cats, _ := store.ListCategories(false)
	accs, _ := store.ListAccounts(false)

	// Food lunch & drink & non-food expense
	_, _, err = store.CreateTransaction(CreateTxInput{
		ClientTxID:  "f1",
		AmountCents: 2800,
		CategoryID:  cats[0].ID, // 餐饮
		AccountID:   accs[0].ID,
		TxDate:      "2026-12-25",
		TxTime:      "12:15",
		FoodItems:   "牛肉面 + 荷包蛋",
		MealType:    "lunch",
	})
	if err != nil {
		t.Fatalf("f1: %v", err)
	}
	_, _, err = store.CreateTransaction(CreateTxInput{
		ClientTxID:  "f2",
		AmountCents: 2200,
		CategoryID:  cats[2].ID, // 饮品
		AccountID:   accs[1].ID,
		TxDate:      "2026-12-25",
		TxTime:      "15:00",
		FoodItems:   "热桂花拿铁",
		MealType:    "drink",
	})
	if err != nil {
		t.Fatalf("f2: %v", err)
	}
	_, _, err = store.CreateTransaction(CreateTxInput{
		ClientTxID:  "f3",
		AmountCents: 3000,
		CategoryID:  cats[0].ID,
		AccountID:   accs[0].ID,
		TxDate:      "2026-12-24",
		TxTime:      "12:30",
		FoodItems:   "牛肉面",
		MealType:    "lunch",
	})
	if err != nil {
		t.Fatalf("f3: %v", err)
	}
	_, _, err = store.CreateTransaction(CreateTxInput{
		ClientTxID:  "nf1",
		AmountCents: 10000,
		CategoryID:  cats[3].ID, // 购物 (non-food)
		AccountID:   accs[0].ID,
		TxDate:      "2026-12-25",
		Note:        "围巾",
	})
	if err != nil {
		t.Fatalf("nf1: %v", err)
	}

	fa, err := store.GetFoodAnalytics("2026-12")
	if err != nil {
		t.Fatalf("food analytics: %v", err)
	}
	if fa.TotalCents != 8000 || fa.Count != 3 || fa.MonthAllCents != 18000 {
		t.Fatalf("unexpected food stats: total=%d count=%d all=%d", fa.TotalCents, fa.Count, fa.MonthAllCents)
	}
	if len(fa.TopDishes) == 0 || fa.TopDishes[0].Name != "牛肉面" || fa.TopDishes[0].Count != 2 {
		t.Fatalf("expected 牛肉面 x2 at top, got %+v", fa.TopDishes)
	}
}
