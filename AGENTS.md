# XiaoPiao Ledger AI Collaboration & Engineering Guide (AGENTS.md)

This repository contains **小票本 (XiaoPiao Ledger)**, an ultra-lightweight daily expense journal for Android APK + Desktop Web. Any AI assistant working on this repository MUST follow these rules.

## 1. Product Scope & Visual Identity
- **V1.0 Core Scope**: Fast 3-second manual **expense tracking**, calendar heatmap, daily torn-edge receipt view, category analytics, monthly budget & "daily spendable" guide, offline sync queue, and JSON/CSV backup export.
- **Visual Direction ("浓手绘 · 暖色手账")**:
  - Intentionally distinct from WealthPilot.
  - Warm dot-grid sketchbook paper (`#f3e7d3`), cream receipt (`#fffaf0`), kraft sticky notes (`#eedcb9`), cocoa ink (`#3b2b20`), marigold accent (`#f5be49`), terracotta pencil-hatched heatmap (`#d86c47`), vermilion seal red (`#c23f34`).
  - Supports Dark "烛光夜账" theme and a "浓手绘 / 简约手账" decoration toggle.
  - Never rely on color alone for meaning; use `tabular-nums` on all currency figures.

## 2. Repository Structure
- `main.go`: Go entrypoint, `//go:embed frontend` with optional `XIAOPIAO_FRONTEND_DIR` live override, graceful shutdown.
- `internal/db/`: SQLite (WAL) schema, idempotent migrations, CRUD, analytics, online backup & CSV/JSON export.
- `internal/auth/`: Master password hashing, SHA-256 device tokens, IP login rate limiter.
- `internal/api/`: Go standard-library `net/http` router, middleware, and REST handlers.
- `frontend/`: Zero-build vanilla HTML/CSS/JS PWA (`index.html`, `styles.css`, `app.js`, `manifest.json`, `sw.js`, `icon.svg`). Do NOT introduce heavy bundlers or frontend frameworks.
- `android-app/`: Capacitor permanent auto-updating WebView wrapper. Regular frontend/backend updates apply immediately via live web loading—no APK rebuild needed unless `android-app/` changes.
- `deploy/`: `Caddyfile` and `xiaopiao.service` (`MemoryMax=48M`).

## 3. Hard Guardrails (Memory, Security & Stability)
1. **No Secrets or Personal Data**: NEVER commit passwords, API tokens, private domain names, VPS IPs, or personal ledger databases (`data/`, `backups/`, `*.db`, `.env*` stay gitignored).
2. **Ultra-Low Memory Footprint**: Production runs on a constrained 1-core / <1GB RAM VPS alongside other services. Avoid heavy dependencies, unbounded in-memory caches, or background goroutine leaks. Keep `MemoryMax=48M` realistic.
3. **Integer Cents Only**: Always store and compute monetary amounts in integer cents (`amount_cents`) to eliminate floating-point rounding bugs.
4. **Idempotent Migrations & Writes**:
   - Every schema change in `internal/db/` MUST use idempotent `CREATE TABLE IF NOT EXISTS` or guarded column checks (`PRAGMA table_info`).
   - Transaction creation MUST respect `UNIQUE(client_tx_id)` so offline queue retries never create duplicate entries.
5. **Preserve Subjective vs. Factual Fields**: Never fabricate notes (`note`) or tags when importing data.

## 4. Verification Before Finishing
- Run Go tests & vet: `go vet ./... && go test ./...`
- Run JS syntax check: `node --check frontend/app.js`
- Keep diffs clean, preserve LF line endings, and verify both desktop (`>=1024px`) and mobile (`~390px`) layouts.
