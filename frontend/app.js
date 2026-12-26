(() => {
  "use strict";

  const TOKEN_KEY = "xp_device_token";
  const QUEUE_KEY = "xp_offline_queue_v1";
  const CACHE_KEY = "xp_bootstrap_cache_v1";

  const WEEKDAYS_SHORT = ["日", "一", "二", "三", "四", "五", "六"];
  const WEEKDAYS_FULL = ["周日", "周一", "周二", "周三", "周四", "周五", "周六"];
  const MEAL_META = {
    breakfast: { label: "早餐", emoji: "🌅" },
    lunch: { label: "午餐", emoji: "☀️" },
    dinner: { label: "晚餐", emoji: "🌙" },
    snack: { label: "加餐夜宵", emoji: "🍢" },
    drink: { label: "饮品咖啡", emoji: "☕" },
    other: { label: "未分餐次", emoji: "🍽" },
  };

  const state = {
    view: "journal",
    today: "",
    currentMonth: "",
    selectedMonth: "",
    selectedDate: "",
    categories: [],
    allCategories: [],
    accounts: [],
    allAccounts: [],
    settings: {},
    defaultBudget: { limit_cents: 300000, daily_limit_cents: 0 },
    monthSummary: null,
    dayTxs: [],
    quickDishes: [],
    // Food module state
    foodData: null,
    foodMealFilter: "",
    foodDishFilter: "",
    // Desktop inline quick-add
    inlineCatId: 0,
    // Modal quick-add / edit
    editTxId: null,
    modalExpr: "",
    modalCatId: 0,
    modalAccId: 0,
    modalMealType: "",
    modalTags: new Set(),
    modalExtrasOpen: false,
    modalDishOpen: false,
    // Ledger
    ledgerMonthScope: "month",
    ledgerCatId: 0,
    ledgerAccId: 0,
    ledgerQuery: "",
    // Stats
    statsPeriod: "month",
    statsYear: "",
    // Auth
    authRequired: false,
    envPassLocked: false,
    // Toast undo timer
    toastTimer: null,
    clientVersion: "",
    isRefreshing: false,
    lastAutoSyncAt: 0,
    pendingUndoId: null,
  };

  const $ = (id) => document.getElementById(id);
  const esc = (s) =>
    String(s ?? "")
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;");

  /* ===================== Currency & Date Helpers ===================== */

  function fmtYuan(cents) {
    return (Number(cents || 0) / 100).toLocaleString("zh-CN", {
      minimumFractionDigits: 2,
      maximumFractionDigits: 2,
    });
  }

  function fmtWhole(cents) {
    return Math.round(Number(cents || 0) / 100).toLocaleString("zh-CN");
  }

  function fmtBigHTML(cents) {
    const abs = Math.max(0, Math.round(Number(cents || 0)));
    const whole = Math.floor(abs / 100).toLocaleString("zh-CN");
    const dec = String(abs % 100).padStart(2, "0");
    return `${whole}<sup class="cents">.${dec}</sup>`;
  }

  function parseDateParts(dateStr) {
    const [y, m, d] = dateStr.split("-").map(Number);
    return new Date(y, m - 1, d);
  }

  function formatDateLocal(dt) {
    const y = dt.getFullYear();
    const m = String(dt.getMonth() + 1).padStart(2, "0");
    const d = String(dt.getDate()).padStart(2, "0");
    return `${y}-${m}-${d}`;
  }

  function shiftMonth(ym, delta) {
    const [y, m] = ym.split("-").map(Number);
    const d = new Date(y, m - 1 + delta, 1);
    return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}`;
  }

  function shiftDate(dateStr, deltaDays) {
    const dt = parseDateParts(dateStr);
    dt.setDate(dt.getDate() + deltaDays);
    return formatDateLocal(dt);
  }

  function nowTimeStr() {
    const d = new Date();
    return `${String(d.getHours()).padStart(2, "0")}:${String(d.getMinutes()).padStart(2, "0")}`;
  }

  function genClientTxId() {
    if (window.crypto && crypto.randomUUID) return "xp-" + crypto.randomUUID();
    return "xp-" + Date.now().toString(36) + "-" + Math.random().toString(36).slice(2, 10);
  }

  // Safe arithmetic expression parser supporting only + and - (no eval)
  function evalAmountCents(expr) {
    const clean = String(expr || "").replace(/\s+/g, "").replace(/＋/g, "+").replace(/－/g, "-");
    if (!clean) return 0;
    const tokens = clean.match(/[+-]?(\d+(\.\d*)?|\.\d+)/g);
    if (!tokens) return 0;
    let total = 0;
    for (const tk of tokens) {
      const n = parseFloat(tk);
      if (Number.isFinite(n)) total += n;
    }
    return Math.round(total * 100);
  }

  /* ===================== Storage & Offline Queue ===================== */

  function getToken() {
    return localStorage.getItem(TOKEN_KEY) || "";
  }

  function setToken(tok) {
    if (tok) localStorage.setItem(TOKEN_KEY, tok);
    else localStorage.removeItem(TOKEN_KEY);
  }

  function readQueue() {
    try {
      const raw = localStorage.getItem(QUEUE_KEY);
      const arr = raw ? JSON.parse(raw) : [];
      return Array.isArray(arr) ? arr : [];
    } catch {
      return [];
    }
  }

  function writeQueue(arr) {
    try {
      localStorage.setItem(QUEUE_KEY, JSON.stringify(arr));
    } catch {}
    renderSyncBadge();
  }

  function enqueueOffline(item) {
    const q = readQueue();
    q.push(item);
    writeQueue(q);
  }

  async function flushOfflineQueue(silent = false) {
    const q = readQueue();
    if (!q.length) {
      renderSyncBadge();
      return 0;
    }
    try {
      const res = await apiFetch("/api/transactions/batch", {
        method: "POST",
        body: JSON.stringify({ items: q }),
      });
      const okSet = new Set((res.results || []).filter((r) => r.ok).map((r) => r.client_tx_id));
      const remain = q.filter((it) => !okSet.has(it.client_tx_id));
      writeQueue(remain);
      if (okSet.size > 0) {
        if (!silent) showToast(`已自动同步 ${okSet.size} 笔离线小票 ✓`);
        await refreshCurrentMonthAndDay();
      }
      return okSet.size;
    } catch {
      if (!silent) showToast("网络还没恢复，记录仍安全保存在本地");
      return 0;
    }
  }

  function renderSyncBadge() {
    const q = readQueue();
    const badge = $("syncBadgeBtn");
    const statusBox = $("offlineQueueStatus");
    if (q.length > 0) {
      badge.classList.remove("hidden");
      $("syncBadgeText").textContent = `待同步 ${q.length}`;
      if (statusBox) statusBox.textContent = `当前有 ${q.length} 笔离线记录等待联网同步（已生成防重单号）`;
    } else {
      badge.classList.add("hidden");
      if (statusBox) statusBox.textContent = "所有消费记录均已同步到服务器 ✓";
    }
  }

  /* ===================== API Client ===================== */

  function appUrl(p) {
    const clean = String(p || "").replace(/^\/+/, "");
    return new URL(clean, document.baseURI).toString();
  }

  async function apiFetch(url, opts = {}) {
    const headers = Object.assign({ "Content-Type": "application/json" }, opts.headers || {});
    const tok = getToken();
    if (tok) headers["Authorization"] = "Bearer " + tok;

    const resp = await fetch(appUrl(url), Object.assign({ cache: "no-store" }, opts, { headers, credentials: "same-origin" }));
    if (resp.status === 401) {
      showAuthOverlay();
      throw new Error("UNAUTHORIZED");
    }
    const text = await resp.text();
    let data = {};
    try {
      data = text ? JSON.parse(text) : {};
    } catch {
      data = { error: text };
    }
    if (!resp.ok) {
      throw new Error(data.error || `请求失败 (${resp.status})`);
    }
    return data;
  }

  /* ===================== Theme & Hand-Drawn Mode ===================== */

  function applyAppearance() {
    const prefTheme = state.settings.theme || "light";
    let eff = prefTheme;
    if (prefTheme === "auto") {
      eff = window.matchMedia && window.matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light";
    }
    document.documentElement.setAttribute("data-theme", eff);
    const meta = $("metaThemeColor");
    if (meta) meta.setAttribute("content", eff === "dark" ? "#1e1814" : "#f3e7d3");
    const themeIcon = $("themeIcon");
    if (themeIcon) themeIcon.innerHTML = `<use href="#${eff === "dark" ? "d-moon" : "d-sun"}"/>`;

    const hd = state.settings.handdrawn_level || "rich";
    document.documentElement.setAttribute("data-handdrawn", hd);

    const title = state.settings.journal_title || "小票本";
    $("brandTitle").textContent = title;
    document.title = `${title} · 每日消费手账`;
  }

  function renderBinderCoils() {
    const el = $("coilsLayer");
    if (!el) return;
    el.innerHTML = [96, 206, 316, 426, 536, 646]
      .map(
        (top) => `
      <svg class="coil-ring" style="top:${top}px" viewBox="0 0 56 20">
        <circle cx="9" cy="10" r="4.5" fill="#4a382b" stroke="#2c1f16" stroke-width="1.2"/>
        <circle cx="47" cy="10" r="4.5" fill="#4a382b" stroke="#2c1f16" stroke-width="1.2"/>
        <path d="M9 10 C18 1 38 1 47 10" fill="none" stroke="#c8a074" stroke-width="4.5" stroke-linecap="round"/>
        <path d="M9 10 C18 1 38 1 47 10" fill="none" stroke="#3b2b20" stroke-width="1.4" stroke-linecap="round"/>
      </svg>`
      )
      .join("");
  }

  /* ===================== Sticker & Row Helpers ===================== */

  function stickerHTML(iconKey, colorHex, opts = {}) {
    const sm = opts.sm ? " sm" : "";
    const sel = opts.selected ? " selected" : "";
    return `
      <div class="w-sticker${sm}${sel}">
        <span class="wash" style="background:${esc(colorHex || "#ea8662")}"></span>
        <span class="frame"></span>
        <svg><use href="#${esc(iconKey || "i-bowl")}"/></svg>
      </div>`;
  }

  function getCategory(id) {
    return (
      state.categories.find((c) => c.id === Number(id)) ||
      state.allCategories.find((c) => c.id === Number(id)) ||
      state.categories[0] || { id: 1, name: "餐饮", icon_key: "i-bowl", color_hex: "#ea8662" }
    );
  }

  function getAccount(id) {
    return (
      state.accounts.find((a) => a.id === Number(id)) ||
      state.allAccounts.find((a) => a.id === Number(id)) ||
      state.accounts[0] || { id: 1, name: "微信", icon_key: "wechat" }
    );
  }

  // Merge offline queued txs for a given date/month so user sees instant feedback
  function getMergedDayTxs(dateStr) {
    const serverList = state.dayTxs.slice();
    const seen = new Set(serverList.map((t) => t.client_tx_id));
    const queued = readQueue()
      .filter((q) => q.tx_date === dateStr && !seen.has(q.client_tx_id))
      .map((q) => {
        const cat = getCategory(q.category_id);
        const acc = getAccount(q.account_id);
        return {
          id: 0,
          client_tx_id: q.client_tx_id,
          amount_cents: q.amount_cents,
          category_id: cat.id,
          category_name: cat.name,
          category_icon: cat.icon_key,
          category_hex: cat.color_hex,
          account_id: acc.id,
          account_name: acc.name,
          tx_date: q.tx_date,
          tx_time: q.tx_time || "12:00",
          note: q.note || "",
          tags: q.tags || "",
          food_items: q.food_items || "",
          meal_type: q.meal_type || "",
          _pending: true,
        };
      });
    return [...queued.reverse(), ...serverList];
  }

  function isFoodCategory(cat) {
    if (!cat) return false;
    if (cat.icon_key === "i-bowl" || cat.icon_key === "i-cup") return true;
    return /[餐食饮饭果零食外卖咖啡奶茶]/.test(cat.name || "");
  }

  function guessMealType(cat, timeStr) {
    if (cat && (cat.icon_key === "i-cup" || /饮品|咖啡|奶茶/.test(cat.name || ""))) {
      return "drink";
    }
    const hour = Number((timeStr || nowTimeStr()).split(":")[0] || 12);
    if (hour >= 5 && hour < 10) return "breakfast";
    if (hour >= 10 && hour < 14) return "lunch";
    if (hour >= 14 && hour < 17) return "snack";
    if (hour >= 17 && hour < 21) return "dinner";
    return "snack";
  }

  function txRowHTML(tx, idx, totalLen, isNew = false) {
    const foodText = (tx.food_items || "").trim();
    const noteText = (tx.note || "").trim();
    const title = foodText || noteText || tx.category_name;
    const mealInfo = tx.meal_type && MEAL_META[tx.meal_type] ? MEAL_META[tx.meal_type] : null;
    const mealBadge = mealInfo ? `<span class="meal-tag hand">${mealInfo.emoji} ${mealInfo.label}</span>` : "";

    const subParts = [esc(tx.tx_time)];
    if (foodText || noteText) subParts.unshift(esc(tx.category_name));
    if (foodText && noteText && noteText !== foodText) {
      subParts.push(esc(noteText));
    }
    const tagsHtml = tx.tags
      ? tx.tags
          .split(",")
          .filter(Boolean)
          .map((tg) => `<span class="tag-mini hand">#${esc(tg)}</span>`)
          .join("")
      : "";
    const pendingBadge = tx._pending ? `<span class="pending-pill">待同步</span>` : "";
    const dataAttr = tx.id ? `data-tx-id="${tx.id}"` : "";
    return `
      <button type="button" class="tx-row${isNew ? " new-print" : ""}" ${dataAttr}>
        ${stickerHTML(tx.category_icon, tx.category_hex)}
        <div class="tx-main">
          <div class="tx-title">${mealBadge}${esc(title)}</div>
          <div class="tx-sub mono">${subParts.join(" · ")} ${tagsHtml} ${pendingBadge}</div>
        </div>
        <div class="tx-amt num">${fmtYuan(tx.amount_cents)}</div>
      </button>
      ${idx < totalLen - 1 ? '<div class="p-dash"></div>' : ""}`;
  }

  /* ===================== Auto-Login Hash Handoff & Bootstrap ===================== */

  function consumeAutoLoginHash() {
    const hash = window.location.hash || "";
    const m = hash.match(/autologin=([^&]+)/i);
    if (!m) return false;
    try {
      const tok = decodeURIComponent(m[1]).trim();
      if (tok) {
        setToken(tok);
        if (window.history && window.history.replaceState) {
          window.history.replaceState(null, "", window.location.pathname + window.location.search);
        }
        return true;
      }
    } catch {}
    return false;
  }

  async function initApp() {
    const justAutoLogged = consumeAutoLoginHash();
    renderBinderCoils();
    bindEvents();
    registerSW();

    // Load cached bootstrap immediately for fast offline startup
    try {
      const cached = localStorage.getItem(CACHE_KEY);
      if (cached) {
        hydrateBootstrap(JSON.parse(cached), true);
      }
    } catch {}

    try {
      const status = await apiFetch("/api/auth/status");
      state.authRequired = !!status.auth_required;
      state.envPassLocked = !!status.env_pass_locked;
      if (status.auth_required && !status.authenticated) {
        showAuthOverlay();
        return;
      }
      await loadBootstrap();
      await flushOfflineQueue(true);
      if (justAutoLogged) {
        showToast("已自动登录手账本 ✓");
      }
    } catch (err) {
      if (err.message !== "UNAUTHORIZED") {
        renderSyncBadge();
        showToast("当前处于离线模式，仍可先记账，联网后自动同步");
      }
    }
  }

  async function loadBootstrap() {
    const data = await apiFetch("/api/bootstrap");
    if (state.clientVersion && data.version && data.version !== state.clientVersion) {
      if ("caches" in window) {
        try {
          const keys = await caches.keys();
          await Promise.all(keys.map((k) => caches.delete(k)));
        } catch {}
      }
      window.location.reload();
      return;
    }
    if (data.version) state.clientVersion = data.version;
    try {
      localStorage.setItem(CACHE_KEY, JSON.stringify(data));
    } catch {}
    hydrateBootstrap(data, false);
  }

  async function refreshAllData(manual = true) {
    if (state.isRefreshing) return;
    if (!$("authOverlay").classList.contains("hidden")) return;
    state.isRefreshing = true;
    state.lastAutoSyncAt = Date.now();
    const btn = $("refreshDataBtn");
    if (btn) btn.classList.add("spinning");
    try {
      if (readQueue().length > 0 && navigator.onLine) {
        await flushOfflineQueue(true);
      }
      await loadBootstrap();
      if (state.view === "food") await loadFoodView();
      else if (state.view === "calendar") renderCalendarView();
      else if (state.view === "ledger") await loadLedgerView();
      else if (state.view === "stats") await loadStatsView();
      else if (state.view === "settings") await loadSettingsView();
      if (manual) showToast("数据已更新 ✓");
    } catch (err) {
      if (manual && err?.message !== "UNAUTHORIZED") {
        showToast("刷新失败，请检查网络");
      }
    } finally {
      state.isRefreshing = false;
      if (btn) btn.classList.remove("spinning");
    }
  }

  function hydrateBootstrap(data, isCached) {
    const prevToday = state.today;
    const prevCurrentMonth = state.currentMonth;
    const localToday = formatDateLocal(new Date());
    const dataToday = data.today || localToday;
    const cacheStaleDay = isCached && dataToday !== localToday;

    const newToday = cacheStaleDay ? localToday : dataToday;
    const newCurrentMonth = cacheStaleDay
      ? localToday.slice(0, 7)
      : (data.current_month || newToday.slice(0, 7));

    const wasOnPrevToday = !state.selectedDate || (prevToday && state.selectedDate === prevToday);
    const wasOnPrevMonth = !state.selectedMonth || (prevCurrentMonth && state.selectedMonth === prevCurrentMonth);

    state.today = newToday;
    state.currentMonth = newCurrentMonth;

    if (wasOnPrevToday) {
      state.selectedDate = newToday;
      const dIn = $("inlineDateInput");
      if (dIn) dIn.value = newToday;
    }
    if (wasOnPrevMonth) {
      state.selectedMonth = newCurrentMonth;
    }
    if (!state.statsYear || (prevToday && state.statsYear === prevToday.slice(0, 4) && newToday.slice(0, 4) !== prevToday.slice(0, 4))) {
      state.statsYear = newToday.slice(0, 4);
    }

    state.categories = data.categories || [];
    state.accounts = data.accounts || [];
    state.settings = data.settings || {};
    state.defaultBudget = data.default_budget || { limit_cents: 300000, daily_limit_cents: 0 };
    state.quickDishes = data.quick_dishes || ["牛肉面", "拿铁", "盖浇饭", "麻辣烫", "奶茶", "水果"];
    state.authRequired = !!data.auth_required;
    state.envPassLocked = !!data.env_pass_locked;

    if (!state.inlineCatId && state.categories.length) state.inlineCatId = state.categories[0].id;
    if (!state.modalCatId && state.categories.length) state.modalCatId = state.categories[0].id;
    const defAcc = Number(state.settings.default_account || 0);
    if (!state.modalAccId) {
      state.modalAccId = state.accounts.some((a) => a.id === defAcc)
        ? defAcc
        : (state.accounts[0]?.id || 1);
    }

    if (state.selectedMonth === state.currentMonth && data.month_summary) {
      if (!cacheStaleDay || data.month_summary.month === state.selectedMonth) {
        state.monthSummary = data.month_summary;
      }
    }
    if (state.selectedDate === state.today) {
      if (cacheStaleDay) {
        state.dayTxs = [];
      } else if (data.today_txs) {
        state.dayTxs = data.today_txs;
      }
    }

    applyAppearance();
    renderMonthHeader();
    renderInlineQuickAddControls();
    renderJournal();
    renderSyncBadge();

    if (!isCached && (state.selectedMonth !== state.currentMonth || state.selectedDate !== state.today)) {
      refreshCurrentMonthAndDay();
    }
  }

  async function refreshCurrentMonthAndDay() {
    try {
      const [ms, txRes] = await Promise.all([
        apiFetch(`/api/month/${state.selectedMonth}`),
        apiFetch(`/api/transactions?date=${state.selectedDate}`),
      ]);
      state.monthSummary = ms;
      state.dayTxs = txRes.transactions || [];
    } catch {}
    renderMonthHeader();
    renderJournal();
    if (state.view === "food") loadFoodView();
    if (state.view === "calendar") renderCalendarView();
    if (state.view === "ledger") loadLedgerView();
    if (state.view === "stats") loadStatsView();
  }

  async function selectDate(dateStr) {
    state.selectedDate = dateStr;
    const ym = dateStr.slice(0, 7);
    const monthChanged = ym !== state.selectedMonth;
    state.selectedMonth = ym;
    $("inlineDateInput").value = dateStr;

    try {
      if (monthChanged) {
        const [ms, txRes] = await Promise.all([
          apiFetch(`/api/month/${ym}`),
          apiFetch(`/api/transactions?date=${dateStr}`),
        ]);
        state.monthSummary = ms;
        state.dayTxs = txRes.transactions || [];
      } else {
        const txRes = await apiFetch(`/api/transactions?date=${dateStr}`);
        state.dayTxs = txRes.transactions || [];
      }
    } catch {
      state.dayTxs = [];
    }
    renderMonthHeader();
    renderJournal();
    if (state.view === "calendar") renderCalendarView();
  }

  async function changeMonth(delta) {
    state.selectedMonth = shiftMonth(state.selectedMonth, delta);
    if (state.selectedMonth === state.currentMonth) {
      state.selectedDate = state.today;
    } else {
      state.selectedDate = state.selectedMonth + "-01";
    }
    $("inlineDateInput").value = state.selectedDate;
    await refreshCurrentMonthAndDay();
  }

  /* ===================== Render: Header & Journal ===================== */

  function renderMonthHeader() {
    const [y, m] = (state.selectedMonth || "2026-12").split("-");
    $("monthLabelBtn").textContent = `${y}年 · ${Number(m)}月`;
  }

  function renderJournal(animateStamp = false) {
    const ms = state.monthSummary;
    const [selY, selM] = (state.selectedMonth || "2026-12").split("-");
    const monthNum = Number(selM);

    // 1. Desktop Left Page: Monthly Total + Budget Sticky + Pencil Progress + Heatmap + Category Bar
    if (ms) {
      const pendingMonthCents = readQueue()
        .filter((q) => q.tx_date && q.tx_date.startsWith(state.selectedMonth))
        .reduce((s, q) => s + q.amount_cents, 0);
      const totalCents = ms.total_cents + pendingMonthCents;

      $("deskMonthKicker").textContent = `${monthNum} 月一共花了`;
      $("deskMonthTotal").innerHTML = fmtBigHTML(totalCents);

      // Budget sticky note & progress bar
      const limit = ms.budget_limit_cents || 0;
      const fillRect = $("deskBudgetFill");
      const marker = $("deskBudgetMarker");
      if (limit > 0) {
        const pct = Math.round((totalCents * 100) / limit);
        const clamped = Math.min(100, (totalCents * 100) / limit);
        const remain = limit - totalCents;
        const perDay = remain > 0 && ms.remaining_days > 0 ? Math.floor(remain / ms.remaining_days) : 0;

        $("deskBudgetLine1").textContent = `本月预算 ¥${fmtWhole(limit)}（已用 ${pct}%）`;
        if (remain >= 0) {
          $("deskBudgetLine2").innerHTML = `本月剩余 <span class="brush-hl num bold">¥${fmtWhole(remain)}</span>`;
        } else {
          $("deskBudgetLine2").innerHTML = `已超预算 <span class="num bold" style="color:var(--stamp)">¥${fmtWhole(-remain)}</span>`;
        }
        const barW = Math.round((clamped / 100) * 500);
        fillRect.setAttribute("width", String(barW));
        fillRect.setAttribute("fill", remain < 0 ? "url(#hatch-over)" : "url(#hatch-gold)");
        marker.setAttribute("d", `M${barW} 0 V18`);
      } else {
        $("deskBudgetLine1").textContent = "暂未设月度预算";
        $("deskBudgetLine2").innerHTML = `点击设置 <span class="brush-hl">月预算</span>`;
        fillRect.setAttribute("width", "0");
        marker.setAttribute("d", "M0 0 V18");
      }

      // Desktop Calendar Grid
      renderCalendarGrid($("deskCalendarGrid"), ms);

      // Category Ratio Bar
      renderCategoryBar($("deskCatBar"), $("deskCatLegend"), ms.categories, $("deskTopCatHint"));
    }

    // 2. Mobile Week Strip & Selected Day Summary
    renderMobileWeekStrip();
    const mergedTxs = getMergedDayTxs(state.selectedDate);
    const dayTotal = mergedTxs.reduce((s, t) => s + t.amount_cents, 0);
    const dt = parseDateParts(state.selectedDate);
    const mdLabel = `${dt.getMonth() + 1}/${String(dt.getDate()).padStart(2, "0")} ${WEEKDAYS_FULL[dt.getDay()]}`;

    $("mobileDayKicker").textContent = state.selectedDate === state.today ? "今天花了" : `${mdLabel} 花了`;
    $("mobileDayTotal").innerHTML = fmtBigHTML(dayTotal);

    if (ms) {
      const mTotal = ms.total_cents;
      const limit = ms.budget_limit_cents || 0;
      if (limit > 0 && mTotal > limit) {
        $("mobileMonthMeta").innerHTML = `本月 <b class="num">¥${fmtYuan(mTotal)}</b> · <b style="color:var(--stamp)">超预算 ¥${fmtWhole(mTotal - limit)}</b>`;
      } else {
        $("mobileMonthMeta").innerHTML = `本月累计 <b class="num">¥${fmtYuan(mTotal)}</b> · 共 ${ms.count} 笔`;
      }
      $("mobileMoodNote").innerHTML = dayTotal === 0 ? "今天零消费<br/>太棒啦~" : `记下每笔<br/>温暖日常~`;
    }

    // 3. Daily Torn-Edge Receipt (shared by desktop right page & mobile)
    $("receiptDateTitle").textContent = mdLabel + (state.selectedDate === state.today ? " · 今天" : "");
    $("receiptNo").textContent = `NO.${String(dt.getMonth() + 1).padStart(2, "0")}${String(dt.getDate()).padStart(2, "0")}`;
    $("receiptTotal").textContent = fmtYuan(dayTotal);
    $("stampDate").textContent = `${String(dt.getMonth() + 1).padStart(2, "0")}.${String(dt.getDate()).padStart(2, "0")}`;

    const rowsEl = $("receiptRows");
    const stampEl = $("receiptStamp");
    if (mergedTxs.length === 0) {
      rowsEl.innerHTML = `
        <div class="empty-receipt">
          <div class="hand">这天的小票还是空白的 ✏️</div>
          <button type="button" class="sk-pill pop-sm btn-primary hand" id="emptyQuickAddBtn">记第一笔花费</button>
        </div>`;
      stampEl.classList.add("empty-hide");
      const btn = $("emptyQuickAddBtn");
      if (btn) btn.addEventListener("click", () => openEntryModal(null));
    } else {
      rowsEl.innerHTML = mergedTxs.map((t, i) => txRowHTML(t, i, mergedTxs.length, animateStamp && i === 0)).join("");
      stampEl.classList.remove("empty-hide");
      if (animateStamp) {
        stampEl.classList.remove("stamping");
        void stampEl.offsetWidth;
        stampEl.classList.add("stamping");
      }
      rowsEl.querySelectorAll(".tx-row[data-tx-id]").forEach((btn) => {
        btn.addEventListener("click", () => {
          const id = Number(btn.dataset.txId);
          const found = mergedTxs.find((x) => x.id === id);
          if (found) openEntryModal(found);
        });
      });
    }
  }

  function renderCalendarGrid(container, ms) {
    if (!container || !ms) return;
    const first = parseDateParts(ms.month + "-01");
    // Monday-first offset (0=Mon .. 6=Sun)
    const offset = (first.getDay() + 6) % 7;

    // Include pending offline totals in day cells
    const pendingByDate = {};
    for (const q of readQueue()) {
      if (q.tx_date && q.tx_date.startsWith(ms.month)) {
        pendingByDate[q.tx_date] = (pendingByDate[q.tx_date] || 0) + q.amount_cents;
      }
    }

    let html = "";
    for (let i = 0; i < offset; i++) html += "<div></div>";

    for (const d of ms.days) {
      const cents = d.total_cents + (pendingByDate[d.date] || 0);
      const future = d.date > state.today;
      const isSelected = d.date === state.selectedDate;
      const isToday = d.date === state.today;
      let lv = d.heat_level;
      if (pendingByDate[d.date] && cents > 0 && lv === 0) lv = 1;
      const fill = future ? "none" : lv > 0 ? `url(#hatch-${lv})` : "var(--sheet)";
      const darkText = lv >= 4 && !future;
      const over = !future && ms.daily_threshold_cents > 0 && cents > ms.daily_threshold_cents;

      const ringStroke = darkText ? "var(--mari)" : "var(--stamp)";
      const ringSvg = isSelected
        ? `<svg class="cal-today-ring" viewBox="0 0 68 58" preserveAspectRatio="none">
             <path d="M9 48 C1 30 4 6 34 4 S 67 14 64 34 S 40 56 15 52 S 2 34 8 15"
                   fill="none" stroke="${ringStroke}" stroke-width="3.2" stroke-linecap="round" />
           </svg>`
        : "";

      html += `
        <button type="button" class="cal-cell${darkText ? " dark-text" : ""}${future ? " future" : ""}${isSelected ? " selected" : ""}" data-date="${d.date}">
          <svg class="cal-cell-bg" viewBox="0 0 60 48" preserveAspectRatio="none">
            <rect x="1.5" y="1.5" width="57" height="45" rx="7" fill="${fill}"
                  stroke="${future ? "var(--ink-4)" : isToday ? "var(--ink)" : "var(--ink)"}"
                  stroke-width="${isToday ? "2.1" : "1.5"}" ${future ? 'stroke-dasharray="4 3"' : ""}/>
          </svg>
          ${ringSvg}
          ${over ? '<span class="cal-over-dot" title="超出日均线"></span>' : ""}
          <span class="cal-cell-num num">${d.day}</span>
          ${!future && cents > 0 ? `<span class="cal-cell-amt num">${fmtWhole(cents)}</span>` : ""}
        </button>`;
    }

    container.innerHTML = html;
    container.querySelectorAll(".cal-cell").forEach((cell) => {
      cell.addEventListener("click", () => selectDate(cell.dataset.date));
    });
  }

  function renderMobileWeekStrip() {
    const el = $("mobileWeekStrip");
    if (!el || !state.selectedDate) return;
    const selDt = parseDateParts(state.selectedDate);
    const monOffset = (selDt.getDay() + 6) % 7;
    const monday = new Date(selDt);
    monday.setDate(selDt.getDate() - monOffset);

    const dayTotals = {};
    if (state.monthSummary) {
      for (const d of state.monthSummary.days) dayTotals[d.date] = d;
    }
    for (const q of readQueue()) {
      if (!dayTotals[q.tx_date]) dayTotals[q.tx_date] = { total_cents: 0, heat_level: 1 };
      dayTotals[q.tx_date].total_cents += q.amount_cents;
    }

    let maxCents = 10000;
    const weekDates = [];
    for (let i = 0; i < 7; i++) {
      const dt = new Date(monday);
      dt.setDate(monday.getDate() + i);
      const ds = formatDateLocal(dt);
      const c = dayTotals[ds]?.total_cents || 0;
      if (c > maxCents) maxCents = c;
      weekDates.push({ ds, dt, cents: c, lv: dayTotals[ds]?.heat_level || (c > 0 ? 1 : 0) });
    }

    el.innerHTML = weekDates
      .map((item) => {
        const future = item.ds > state.today;
        const isSel = item.ds === state.selectedDate;
        const h = future ? 6 : item.cents > 0 ? Math.max(8, Math.round((item.cents / maxCents) * 30)) : 5;
        const fill = future ? "none" : isSel ? "url(#hatch-gold)" : item.cents > 0 ? `url(#hatch-${Math.max(1, item.lv)})` : "var(--sheet)";
        const ring = isSel
          ? `<svg class="week-ring" viewBox="0 0 50 96" preserveAspectRatio="none">
               <path d="M10 88 C2 64 2 20 23 6 S 49 24 45 58 S 31 94 12 88 S 4 50 11 22"
                     fill="none" stroke="var(--stamp)" stroke-width="2.6" stroke-linecap="round"/>
             </svg>`
          : "";
        return `
          <button type="button" class="week-day${future ? " future" : ""}" data-date="${item.ds}">
            ${ring}
            <span class="w-name hand">${WEEKDAYS_SHORT[item.dt.getDay()]}</span>
            <span class="w-num num">${item.dt.getDate()}</span>
            <div class="w-bar-box">
              <svg width="15" height="${h + 2}" viewBox="0 0 15 ${h + 2}">
                <rect x="1" y="1" width="13" height="${h}" rx="3.5" fill="${fill}"
                      stroke="${future ? "var(--ink-4)" : "var(--ink)"}" stroke-width="1.4"
                      ${future ? 'stroke-dasharray="3 2"' : ""}/>
              </svg>
            </div>
          </button>`;
      })
      .join("");

    el.querySelectorAll(".week-day").forEach((b) => {
      b.addEventListener("click", () => selectDate(b.dataset.date));
    });
  }

  function renderCategoryBar(barEl, legendEl, cats, hintEl) {
    if (!barEl) return;
    if (!cats || !cats.length) {
      barEl.innerHTML = `<div style="width:100%;background:var(--sheet)"></div>`;
      if (legendEl) legendEl.innerHTML = `<span class="muted">本月还没有消费记录</span>`;
      if (hintEl) hintEl.textContent = "记一笔看看吧";
      return;
    }
    barEl.innerHTML = cats
      .map((c) => `<div class="cat-bar-seg" style="width:${Math.max(c.percent, 2).toFixed(1)}%;background:${esc(c.color_hex)}" title="${esc(c.category_name)} ${c.percent.toFixed(1)}%"></div>`)
      .join("");
    if (legendEl) {
      legendEl.innerHTML = cats
        .slice(0, 6)
        .map((c) => `<span><b style="color:${esc(c.color_hex)}">●</b> ${esc(c.category_name)} ${Math.round(c.percent)}%</span>`)
        .join("");
    }
    if (hintEl) {
      hintEl.textContent = `${cats[0].category_name}最多`;
    }
  }

  /* ===================== Desktop Inline Quick-Add ===================== */

  function renderInlineQuickAddControls() {
    const catRow = $("inlineCatRow");
    if (catRow) {
      catRow.innerHTML = state.categories
        .slice(0, 8)
        .map(
          (c) => `
          <button type="button" class="cat-pick-btn${c.id === state.inlineCatId ? " selected" : ""}" data-cat-id="${c.id}">
            ${stickerHTML(c.icon_key, c.color_hex, { sm: true, selected: c.id === state.inlineCatId })}
            <span>${esc(c.name)}</span>
          </button>`
        )
        .join("");
      catRow.querySelectorAll(".cat-pick-btn").forEach((b) => {
        b.addEventListener("click", () => {
          state.inlineCatId = Number(b.dataset.catId);
          renderInlineQuickAddControls();
        });
      });
    }

    const inlineCat = getCategory(state.inlineCatId);
    const isFood = isFoodCategory(inlineCat);
    const mealSel = $("inlineMealSelect");
    if (mealSel) {
      mealSel.classList.toggle("hidden", !isFood);
    }
    const noteIn = $("inlineNoteInput");
    if (noteIn) {
      noteIn.placeholder = isFood ? "吃了什么？如牛肉面、冰美式" : "写一句备注...";
    }

    const dIn = $("inlineDateInput");
    if (dIn && !dIn.value) dIn.value = state.selectedDate || state.today;
  }

  async function submitInlineQuickAdd() {
    const amtRaw = $("inlineAmountInput").value.trim();
    const cents = evalAmountCents(amtRaw);
    if (cents <= 0) {
      showToast("先输入一个大于 0 的金额吧");
      $("inlineAmountInput").focus();
      return;
    }
    const cat = getCategory(state.inlineCatId || state.categories[0]?.id || 1);
    const isFood = isFoodCategory(cat);
    const nowT = nowTimeStr();
    const rawMeal = $("inlineMealSelect")?.value || "";
    const textVal = $("inlineNoteInput").value.trim();
    const foodItems = isFood ? textVal : "";
    const noteVal = isFood ? "" : textVal;
    const mealType = isFood ? (rawMeal || guessMealType(cat, nowT)) : "";

    const payload = {
      client_tx_id: genClientTxId(),
      amount_cents: cents,
      category_id: cat.id,
      account_id: state.accounts[0]?.id || 1,
      tx_date: $("inlineDateInput").value || state.selectedDate || state.today,
      tx_time: nowT,
      note: noteVal,
      tags: "",
      food_items: foodItems,
      meal_type: mealType,
    };
    $("inlineAmountInput").value = "";
    $("inlineNoteInput").value = "";
    if ($("inlineMealSelect")) $("inlineMealSelect").value = "";
    await saveExpensePayload(payload);
  }

  /* ===================== 3-Second Modal & Keypad ===================== */

  function openEntryModal(txToEdit, opts = {}) {
    state.editTxId = txToEdit ? txToEdit.id : null;
    state.modalTags = new Set();
    state.modalExtrasOpen = false;
    state.modalDishOpen = false;

    if (txToEdit) {
      $("entryModalTitle").textContent = "修改花费";
      $("entryDeleteBtn").classList.remove("hidden");
      $("entrySaveBtn").textContent = "保存修改 ✓";
      state.modalExpr = (txToEdit.amount_cents / 100).toFixed(2).replace(/\.00$/, "");
      state.modalCatId = txToEdit.category_id;
      state.modalAccId = txToEdit.account_id;
      state.modalMealType = txToEdit.meal_type || "";
      $("entryDateInput").value = txToEdit.tx_date;
      $("entryTimeInput").value = txToEdit.tx_time || nowTimeStr();
      const editIsFood = isFoodCategory(getCategory(state.modalCatId)) || Boolean(txToEdit.food_items);
      if (editIsFood) {
        $("entryPrimaryInput").value = txToEdit.food_items || txToEdit.note || "";
        $("entryExtraNoteInput").value = txToEdit.food_items && txToEdit.note ? txToEdit.note : "";
        if ($("entryExtraNoteInput").value) state.modalExtrasOpen = true;
      } else {
        $("entryPrimaryInput").value = txToEdit.note || "";
        $("entryExtraNoteInput").value = "";
      }
      if (txToEdit.tags) {
        txToEdit.tags.split(",").filter(Boolean).forEach((t) => state.modalTags.add(t));
        if (state.modalTags.size > 0) state.modalExtrasOpen = true;
      }
    } else {
      $("entryModalTitle").textContent = opts.foodMode ? "记一顿饭" : "记一笔";
      $("entryDeleteBtn").classList.add("hidden");
      $("entrySaveBtn").textContent = "啪！记下 ✓";
      state.modalExpr = "";
      if (opts.foodMode) {
        const foodCat = state.categories.find((c) => isFoodCategory(c)) || state.categories[0];
        if (foodCat) state.modalCatId = foodCat.id;
      } else if (!state.modalCatId && state.categories.length) {
        state.modalCatId = state.categories[0].id;
      }
      const defAcc = Number(state.settings.default_account || state.accounts[0]?.id || 1);
      state.modalAccId = state.accounts.some((a) => a.id === defAcc) ? defAcc : (state.accounts[0]?.id || 1);
      const nowT = nowTimeStr();
      $("entryDateInput").value = state.selectedDate || state.today;
      $("entryTimeInput").value = nowT;
      $("entryPrimaryInput").value = opts.prefillDish || "";
      $("entryExtraNoteInput").value = "";
      const selCat = getCategory(state.modalCatId);
      state.modalMealType = isFoodCategory(selCat) ? (opts.mealType || guessMealType(selCat, nowT)) : "";
    }

    renderModalState();
    $("entryModal").classList.remove("hidden");
  }

  function closeEntryModal() {
    $("entryModal").classList.add("hidden");
    state.editTxId = null;
    state.modalExtrasOpen = false;
    state.modalDishOpen = false;
  }

  function renderModalState() {
    // Amount display
    $("entryExprDisplay").textContent = state.modalExpr || "0.00";

    // Sync active state of Today / Yesterday quick buttons
    const curDate = $("entryDateInput").value;
    const todayStr = state.today || formatDateLocal(new Date());
    const yestStr = shiftDate(todayStr, -1);
    $("entryTodayBtn").classList.toggle("active", curDate === todayStr);
    $("entryYesterdayBtn").classList.toggle("active", curDate === yestStr);

    const selCat = getCategory(state.modalCatId);

    // Category sticker grid
    const grid = $("entryCatGrid");
    grid.innerHTML = state.categories
      .map(
        (c) => `
        <button type="button" class="cat-pick-btn${c.id === state.modalCatId ? " selected" : ""}" data-cat-id="${c.id}">
          ${stickerHTML(c.icon_key, c.color_hex, { selected: c.id === state.modalCatId })}
          <span class="${c.id === state.modalCatId ? "brush-hl" : ""}">${esc(c.name)}</span>
        </button>`
      )
      .join("");
    grid.querySelectorAll(".cat-pick-btn").forEach((b) => {
      b.addEventListener("click", () => {
        state.modalCatId = Number(b.dataset.catId);
        const c = getCategory(state.modalCatId);
        if (isFoodCategory(c) && !state.modalMealType) {
          state.modalMealType = guessMealType(c, $("entryTimeInput").value);
        }
        renderModalState();
      });
    });

    // Lightweight meal strip & unified input placeholder
    const showFood = isFoodCategory(selCat);
    const mealRow = $("entryMealRow");
    mealRow.classList.toggle("hidden", !showFood);
    if (showFood) {
      mealRow.querySelectorAll(".meal-seg").forEach((p) => {
        p.classList.toggle("active", p.dataset.meal === state.modalMealType);
      });
    }

    const primaryInp = $("entryPrimaryInput");
    primaryInp.placeholder = showFood ? "吃了什么？如牛肉面、拿铁（可选）" : "写一句备注（可选）";

    // Contextual quick-dish chips (shown only on input focus or when extras drawer is opened)
    const dishBox = $("entryDishSuggest");
    const showDishes = showFood && (state.modalDishOpen || state.modalExtrasOpen);
    dishBox.classList.toggle("hidden", !showDishes);
    if (showDishes) {
      const curFoodVal = primaryInp.value.trim();
      const dishes = (state.quickDishes && state.quickDishes.length ? state.quickDishes : ["牛肉面", "拿铁", "盖浇饭", "麻辣烫", "奶茶", "水果"]).slice(0, 6);
      dishBox.innerHTML = dishes
        .map(
          (d) =>
            `<button type="button" class="dish-quick-btn hand${curFoodVal.includes(d) ? " picked" : ""}" data-dish="${esc(d)}">${esc(d)}</button>`
        )
        .join("");
      dishBox.querySelectorAll(".dish-quick-btn").forEach((btn) => {
        btn.addEventListener("mousedown", (e) => e.preventDefault());
        btn.addEventListener("click", () => {
          const dish = btn.dataset.dish;
          const cur = primaryInp.value.trim();
          if (!cur) {
            primaryInp.value = dish;
          } else if (!cur.includes(dish)) {
            primaryInp.value = `${cur}、${dish}`;
          }
          renderModalState();
        });
      });
    }

    // Collapsible extras drawer (tags + optional extra note for food)
    const extraNoteInp = $("entryExtraNoteInput");
    const extraCount = state.modalTags.size + (showFood && extraNoteInp.value.trim() ? 1 : 0);
    const moreBtn = $("entryMoreBtn");
    moreBtn.textContent = extraCount > 0 ? `#${extraCount}` : "#";
    moreBtn.classList.toggle("active", state.modalExtrasOpen || extraCount > 0);
    moreBtn.setAttribute("aria-expanded", state.modalExtrasOpen ? "true" : "false");

    const extrasPanel = $("entryExtrasPanel");
    extrasPanel.classList.toggle("hidden", !state.modalExtrasOpen);
    extraNoteInp.classList.toggle("hidden", !showFood);

    if (state.modalExtrasOpen) {
      const quickList = (state.settings.quick_tags || "午饭,外卖,通勤,聚餐,日杂,咖啡")
        .split(/[,，、]+/)
        .map((x) => x.trim())
        .filter(Boolean)
        .slice(0, 6);
      const tagBox = $("entryQuickTags");
      tagBox.innerHTML = quickList
        .map(
          (tg) =>
            `<button type="button" class="qtag-btn hand${state.modalTags.has(tg) ? " active" : ""}" data-tag="${esc(tg)}"># ${esc(tg)}</button>`
        )
        .join("");
      tagBox.querySelectorAll(".qtag-btn").forEach((b) => {
        b.addEventListener("click", () => {
          const tg = b.dataset.tag;
          if (state.modalTags.has(tg)) state.modalTags.delete(tg);
          else state.modalTags.add(tg);
          renderModalState();
        });
      });
    }
  }

  function handleKeypadPress(key) {
    if (key === "save") {
      submitEntryModal();
      return;
    }
    if (key === "back") {
      state.modalExpr = state.modalExpr.slice(0, -1);
      $("entryExprDisplay").textContent = state.modalExpr || "0.00";
      return;
    }
    if (key === "+" || key === "-") {
      if (!state.modalExpr) return;
      if (/[+-]$/.test(state.modalExpr)) {
        state.modalExpr = state.modalExpr.slice(0, -1) + key;
      } else {
        state.modalExpr += key;
      }
      $("entryExprDisplay").textContent = state.modalExpr;
      return;
    }
    // Digit or dot: enforce max 2 decimal places in current operand
    const lastPart = state.modalExpr.split(/[+-]/).pop() || "";
    if (key === ".") {
      if (lastPart.includes(".")) return;
      state.modalExpr += lastPart === "" ? "0." : ".";
    } else {
      if (lastPart.includes(".") && lastPart.split(".")[1].length >= 2) return;
      if (lastPart === "0") state.modalExpr = state.modalExpr.slice(0, -1) + key;
      else if (state.modalExpr.length < 18) state.modalExpr += key;
    }
    $("entryExprDisplay").textContent = state.modalExpr || "0.00";
  }

  async function submitEntryModal() {
    const cents = evalAmountCents(state.modalExpr);
    if (cents <= 0) {
      showToast("先按数字输入金额吧");
      return;
    }
    const txDate = $("entryDateInput").value || state.selectedDate || state.today;
    const txTime = $("entryTimeInput").value || nowTimeStr();
    const tags = Array.from(state.modalTags).join(",");
    const selCat = getCategory(state.modalCatId);
    const isFood = isFoodCategory(selCat);
    const primaryText = $("entryPrimaryInput").value.trim();
    const extraNote = $("entryExtraNoteInput").value.trim();
    const foodItems = isFood ? primaryText : "";
    const note = isFood ? extraNote : primaryText;
    const mealType = isFood ? (state.modalMealType || guessMealType(selCat, txTime)) : "";

    if (state.editTxId) {
      try {
        await apiFetch(`/api/transactions/${state.editTxId}`, {
          method: "PUT",
          body: JSON.stringify({
            amount_cents: cents,
            category_id: state.modalCatId,
            account_id: state.modalAccId,
            tx_date: txDate,
            tx_time: txTime,
            note,
            tags,
            food_items: foodItems,
            meal_type: mealType,
          }),
        });
        closeEntryModal();
        showToast("修改已保存 ✓");
        state.selectedDate = txDate;
        state.selectedMonth = txDate.slice(0, 7);
        await refreshCurrentMonthAndDay();
      } catch (err) {
        showToast(err.message);
      }
      return;
    }

    const payload = {
      client_tx_id: genClientTxId(),
      amount_cents: cents,
      category_id: state.modalCatId,
      account_id: state.modalAccId,
      tx_date: txDate,
      tx_time: txTime,
      note,
      tags,
      food_items: foodItems,
      meal_type: mealType,
    };
    closeEntryModal();
    await saveExpensePayload(payload);
  }

  async function saveExpensePayload(payload) {
    if (navigator.vibrate) {
      try {
        navigator.vibrate(15);
      } catch {}
    }

    state.selectedDate = payload.tx_date;
    state.selectedMonth = payload.tx_date.slice(0, 7);

    try {
      await apiFetch("/api/transactions", {
        method: "POST",
        body: JSON.stringify(payload),
      });
      await refreshCurrentMonthAndDay();
      renderJournal(true);
      showToast(`已记下 ¥${fmtYuan(payload.amount_cents)} ✓`);
    } catch (err) {
      if (err.message === "UNAUTHORIZED") return;
      // Network failure -> save cleanly into offline queue
      enqueueOffline(payload);
      renderJournal(true);
      showToast(`离线已暂存 ¥${fmtYuan(payload.amount_cents)}，联网后自动同步`);
    }
  }

  async function deleteEditingTx() {
    if (!state.editTxId) return;
    const id = state.editTxId;
    try {
      await apiFetch(`/api/transactions/${id}`, { method: "DELETE" });
      closeEntryModal();
      await refreshCurrentMonthAndDay();
      showToast("已撕掉这笔小票", "撤销", async () => {
        try {
          await apiFetch(`/api/transactions/${id}/restore`, { method: "POST" });
          await refreshCurrentMonthAndDay();
          showToast("已粘贴恢复 ✓");
        } catch {}
      });
    } catch (err) {
      showToast(err.message);
    }
  }

  /* ===================== Mobile Calendar View ===================== */

  function renderCalendarView() {
    const ms = state.monthSummary;
    if (!ms) return;
    const [, m] = ms.month.split("-");
    $("calMonthKicker").textContent = `${Number(m)} 月一共花了`;
    $("calMonthTotal").innerHTML = fmtBigHTML(ms.total_cents);

    const limit = ms.budget_limit_cents || 0;
    const fill = $("calBudgetFill");
    if (limit > 0) {
      const pct = Math.min(100, (ms.total_cents * 100) / limit);
      const remain = limit - ms.total_cents;
      const perDay = remain > 0 && ms.remaining_days > 0 ? Math.floor(remain / ms.remaining_days) : 0;
      $("calBudgetLine1").textContent = `预算 ¥${fmtWhole(limit)}（${Math.round(ms.budget_used_pct)}%）`;
      $("calBudgetLine2").innerHTML =
        remain >= 0
          ? `剩余 <span class="brush-hl num bold">¥${fmtWhole(remain)}</span>`
          : `超预算 <b style="color:var(--stamp)">¥${fmtWhole(-remain)}</b>`;
      fill.setAttribute("width", String(Math.round(pct * 5)));
      fill.setAttribute("fill", remain < 0 ? "url(#hatch-over)" : "url(#hatch-gold)");
    } else {
      $("calBudgetLine1").textContent = "未设预算";
      $("calBudgetLine2").textContent = `共 ${ms.count} 笔`;
      fill.setAttribute("width", "0");
    }

    renderCalendarGrid($("mobileCalendarGrid"), ms);

    const dt = parseDateParts(state.selectedDate);
    const merged = getMergedDayTxs(state.selectedDate);
    const daySum = merged.reduce((s, t) => s + t.amount_cents, 0);
    $("calSelectedTitle").textContent = `${dt.getMonth() + 1}/${dt.getDate()} ${WEEKDAYS_FULL[dt.getDay()]} · ¥${fmtYuan(daySum)}`;
    const box = $("calDayRows");
    if (!merged.length) {
      box.innerHTML = `<div class="muted text-sm" style="text-align:center;padding:12px">这天没有花费记录</div>`;
    } else {
      box.innerHTML = merged.map((t, i) => txRowHTML(t, i, merged.length)).join("");
      box.querySelectorAll(".tx-row[data-tx-id]").forEach((b) => {
        b.addEventListener("click", () => {
          const found = merged.find((x) => x.id === Number(b.dataset.txId));
          if (found) openEntryModal(found);
        });
      });
    }
  }

  /* ===================== Ledger View ===================== */

  function populateLedgerFilters() {
    const catSel = $("ledgerCatSelect");
    catSel.innerHTML =
      `<option value="0">全部分类</option>` +
      state.categories.map((c) => `<option value="${c.id}">${esc(c.name)}</option>`).join("");
    catSel.value = String(state.ledgerCatId || 0);

    $("ledgerScopeSelect").value = state.ledgerMonthScope;
    $("ledgerSearchInput").value = state.ledgerQuery;
  }

  async function loadLedgerView() {
    populateLedgerFilters();
    const params = new URLSearchParams();
    if (state.ledgerMonthScope === "month") params.set("month", state.selectedMonth);
    if (state.ledgerCatId > 0) params.set("category_id", String(state.ledgerCatId));
    if (state.ledgerQuery.trim()) params.set("q", state.ledgerQuery.trim());
    params.set("limit", "500");

    try {
      const data = await apiFetch(`/api/transactions?${params.toString()}`);
      const list = data.transactions || [];
      const scopeLabel = state.ledgerMonthScope === "month" ? state.selectedMonth : "全部时间";
      $("ledgerSummaryMeta").textContent = `${scopeLabel} 共 ${list.length} 笔 · 合计 ¥${fmtYuan(data.total_cents)}`;

      const groupsEl = $("ledgerGroups");
      if (!list.length) {
        groupsEl.innerHTML = `<div class="sheet-card sk-thin empty-receipt"><div class="hand">没有找到符合条件的小票</div></div>`;
        return;
      }

      const byDate = new Map();
      for (const tx of list) {
        if (!byDate.has(tx.tx_date)) byDate.set(tx.tx_date, []);
        byDate.get(tx.tx_date).push(tx);
      }

      let html = "";
      for (const [dStr, items] of byDate.entries()) {
        const dt = parseDateParts(dStr);
        const sum = items.reduce((s, x) => s + x.amount_cents, 0);
        html += `
          <div class="ledger-day-card sk-thin">
            <div class="ledger-day-head mono">
              <span>${dStr} ${WEEKDAYS_FULL[dt.getDay()]}（${items.length} 笔）</span>
              <b class="num">¥${fmtYuan(sum)}</b>
            </div>
            <div>${items.map((t, i) => txRowHTML(t, i, items.length)).join("")}</div>
          </div>`;
      }
      groupsEl.innerHTML = html;
      groupsEl.querySelectorAll(".tx-row[data-tx-id]").forEach((b) => {
        b.addEventListener("click", () => {
          const found = list.find((x) => x.id === Number(b.dataset.txId));
          if (found) openEntryModal(found);
        });
      });
    } catch (err) {
      if (err.message !== "UNAUTHORIZED") showToast("加载流水失败");
    }
  }

  /* ===================== Stats View ===================== */

  async function loadStatsView() {
    document.querySelectorAll(".seg-btn").forEach((b) => {
      b.classList.toggle("active", b.dataset.period === state.statsPeriod);
    });
    $("statsYearSwitcher").style.display = state.statsPeriod === "year" ? "flex" : "none";
    $("statsYearLabel").textContent = `${state.statsYear}年`;

    const url =
      state.statsPeriod === "year"
        ? `/api/analytics/overview?period=year&year=${state.statsYear}`
        : `/api/analytics/overview?period=month&month=${state.selectedMonth}`;

    try {
      const data = await apiFetch(url);
      if (state.statsPeriod === "year") {
        const ya = data.year_analytics;
        $("statsTotalLabel").textContent = `${ya.year} 年总支出`;
        $("statsTotalAmt").innerHTML = fmtBigHTML(ya.total_cents);
        $("statsCompareBadges").innerHTML = `<span class="stat-pill hand">共 ${ya.count} 笔消费</span>`;
        $("statsAvgLabel").textContent = "有消费月份 · 月均";
        $("statsAvgAmt").textContent = `¥${fmtYuan(ya.monthly_avg_cents)}`;
        $("statsCountLine").textContent = `${ya.year} 全年统计`;
        $("statsBarTitle").textContent = "每月花费柱状图";
        $("statsBarHint").textContent = "手绘彩铅月度趋势";
        renderSVGBarChart(
          $("statsBarChart"),
          ya.months.map((m) => ({ label: m.label, value: m.total_cents, highlight: m.month === state.currentMonth })),
          0
        );
        renderCategoryRank(ya.categories, ya.total_cents);
        renderTopExpenses(ya.top_expenses || []);
      } else {
        const ms = data.month_summary;
        const [, m] = ms.month.split("-");
        $("statsTotalLabel").textContent = `${Number(m)} 月总支出`;
        $("statsTotalAmt").innerHTML = fmtBigHTML(ms.total_cents);

        let cmpHtml = `<span class="stat-pill hand">共 ${ms.count} 笔</span>`;
        if (ms.prev_month_cents > 0) {
          const diffPct = Math.round(((ms.total_cents - ms.prev_month_cents) * 100) / ms.prev_month_cents);
          const sign = diffPct > 0 ? "+" : "";
          cmpHtml += `<span class="stat-pill num">较上月 ${sign}${diffPct}%</span>`;
        }
        if (ms.budget_limit_cents > 0) {
          cmpHtml += `<span class="stat-pill num">预算已用 ${Math.round(ms.budget_used_pct)}%</span>`;
        }
        $("statsCompareBadges").innerHTML = cmpHtml;

        $("statsAvgLabel").textContent = "本月日均花费";
        $("statsAvgAmt").textContent = `¥${fmtYuan(ms.daily_avg_cents)}`;
        $("statsCountLine").textContent = `已过 ${ms.elapsed_days} 天 · 剩余 ${ms.remaining_days} 天`;
        $("statsBarTitle").textContent = "每日花费趋势";
        $("statsBarHint").textContent =
          ms.daily_threshold_cents > 0 ? `虚线 = 日均线 ¥${fmtWhole(ms.daily_threshold_cents)}` : "每日支出分布";

        renderSVGBarChart(
          $("statsBarChart"),
          ms.days.map((d) => ({
            label: d.day === 1 || d.day % 5 === 0 || d.day === ms.days_in_month ? String(d.day) : "",
            tip: `${d.date} ¥${fmtYuan(d.total_cents)}`,
            value: d.total_cents,
            highlight: d.date === state.today,
            over: d.over_budget,
          })),
          ms.daily_threshold_cents
        );
        renderCategoryRank(ms.categories, ms.total_cents);
        renderTopExpenses(data.top_expenses || []);
      }
    } catch (err) {
      if (err.message !== "UNAUTHORIZED") showToast("加载统计失败");
    }
  }

  function renderSVGBarChart(container, bars, thresholdCents) {
    const W = 680;
    const H = 175;
    const padL = 8;
    const padR = 8;
    const padT = 18;
    const padB = 26;
    const plotW = W - padL - padR;
    const plotH = H - padT - padB;
    const maxVal = Math.max(1000, thresholdCents || 0, ...bars.map((b) => b.value));

    const step = plotW / Math.max(1, bars.length);
    const barW = Math.max(6, Math.min(28, step * 0.62));

    let rects = "";
    bars.forEach((b, i) => {
      const x = padL + i * step + (step - barW) / 2;
      const h = b.value > 0 ? Math.max(3, (b.value / maxVal) * plotH) : 0;
      const y = padT + plotH - h;
      const fill = b.highlight ? "url(#hatch-gold)" : b.over ? "url(#hatch-4)" : "url(#hatch-2)";
      if (h > 0) {
        rects += `<rect x="${x.toFixed(1)}" y="${y.toFixed(1)}" width="${barW.toFixed(1)}" height="${h.toFixed(1)}" rx="3" fill="${fill}" stroke="var(--ink)" stroke-width="1.2"><title>${esc(b.tip || `${b.label} ¥${fmtYuan(b.value)}`)}</title></rect>`;
      }
      if (b.label) {
        rects += `<text x="${(x + barW / 2).toFixed(1)}" y="${H - 8}" text-anchor="middle" font-size="11" fill="var(--ink-3)">${esc(b.label)}</text>`;
      }
    });

    let lineHtml = "";
    if (thresholdCents > 0) {
      const ly = padT + plotH - (thresholdCents / maxVal) * plotH;
      lineHtml = `<line x1="${padL}" y1="${ly.toFixed(1)}" x2="${W - padR}" y2="${ly.toFixed(1)}" stroke="var(--stamp)" stroke-width="1.5" stroke-dasharray="5 4" />`;
    }

    container.innerHTML = `
      <svg viewBox="0 0 ${W} ${H}" style="width:100%;min-width:340px;height:auto;display:block">
        <line x1="${padL}" y1="${padT + plotH}" x2="${W - padR}" y2="${padT + plotH}" stroke="var(--ink)" stroke-width="1.5" />
        ${rects}
        ${lineHtml}
      </svg>`;
  }

  function renderCategoryRank(cats, totalCents) {
    renderCategoryBar($("statsCatBar"), null, cats, null);
    const listEl = $("statsCatList");
    if (!cats || !cats.length) {
      listEl.innerHTML = `<div class="muted text-sm" style="padding:12px 0">暂无消费分类数据</div>`;
      return;
    }
    listEl.innerHTML = cats
      .map(
        (c) => `
      <button type="button" class="cat-rank-item" data-cat-id="${c.category_id}">
        ${stickerHTML(c.icon_key, c.color_hex, { sm: true })}
        <div class="cat-rank-mid">
          <div style="display:flex;justify-content:space-between;font-size:13.5px">
            <span class="bold">${esc(c.category_name)} <span class="muted text-xs">${c.count} 笔</span></span>
            <span class="num bold">¥${fmtYuan(c.total_cents)} <span class="muted text-xs">${c.percent.toFixed(1)}%</span></span>
          </div>
          <div class="cat-rank-bar-bg">
            <div class="cat-rank-bar-fill" style="width:${Math.max(2, c.percent).toFixed(1)}%;background:${esc(c.color_hex)}"></div>
          </div>
        </div>
      </button>`
      )
      .join("");
    listEl.querySelectorAll(".cat-rank-item").forEach((b) => {
      b.addEventListener("click", () => {
        state.ledgerCatId = Number(b.dataset.catId);
        state.ledgerMonthScope = state.statsPeriod === "month" ? "month" : "all";
        switchView("ledger");
      });
    });
  }

  function renderTopExpenses(list) {
    const el = $("statsTopList");
    if (!list.length) {
      el.innerHTML = `<div class="muted text-sm" style="padding:12px 0">暂无消费记录</div>`;
      return;
    }
    el.innerHTML = list
      .map(
        (t) => `
      <button type="button" class="tx-row" data-tx-id="${t.id}" style="padding:7px 4px">
        ${stickerHTML(t.category_icon, t.category_hex, { sm: true })}
        <div class="tx-main">
          <div class="tx-title">${esc(t.food_items || t.note || t.category_name)}</div>
          <div class="tx-sub mono">${esc(t.tx_date)} · ${esc(t.category_name)}</div>
        </div>
        <div class="tx-amt num">¥${fmtYuan(t.amount_cents)}</div>
      </button>`
      )
      .join("");
    el.querySelectorAll(".tx-row[data-tx-id]").forEach((b) => {
      b.addEventListener("click", () => {
        const found = list.find((x) => x.id === Number(b.dataset.txId));
        if (found) openEntryModal(found);
      });
    });
  }

  /* ===================== Settings View ===================== */

  async function loadSettingsView() {
    renderSyncBadge();
    $("setDefBudgetInput").value = state.defaultBudget.limit_cents ? (state.defaultBudget.limit_cents / 100).toString() : "0";
    $("setDefDailyInput").value = state.defaultBudget.daily_limit_cents ? (state.defaultBudget.daily_limit_cents / 100).toString() : "";
    $("setThemeSelect").value = state.settings.theme || "light";
    $("setHanddrawnSelect").value = state.settings.handdrawn_level || "rich";
    $("setTitleInput").value = state.settings.journal_title || "小票本";
    $("setTagsInput").value = state.settings.quick_tags || "午饭,外卖,通勤,聚餐,日杂,咖啡";

    try {
      const [catRes, bkRes, devRes] = await Promise.all([
        apiFetch("/api/categories?all=1"),
        apiFetch("/api/backups"),
        apiFetch("/api/auth/devices"),
      ]);
      state.allCategories = catRes.categories || [];

      $("setCatList").innerHTML = state.allCategories
        .map(
          (c) => `
        <span class="manage-chip sk-thin${c.archived ? " archived" : ""}">
          <span style="width:12px;height:12px;border-radius:4px;background:${esc(c.color_hex)};border:1px solid var(--ink)"></span>
          <span>${esc(c.name)}</span>
          <button type="button" class="chip-act" data-cat-toggle="${c.id}" data-arch="${c.archived ? "0" : "1"}">${c.archived ? "恢复" : "隐藏"}</button>
        </span>`
        )
        .join("");
      $("setCatList").querySelectorAll("[data-cat-toggle]").forEach((b) => {
        b.addEventListener("click", async () => {
          await apiFetch(`/api/categories/${b.dataset.catToggle}`, {
            method: "PUT",
            body: JSON.stringify({ archived: b.dataset.arch === "1" }),
          });
          await loadBootstrap();
          await loadSettingsView();
        });
      });

      const backups = bkRes.backups || [];
      $("serverBackupList").innerHTML = backups.length
        ? backups
            .slice(0, 6)
            .map(
              (bk) =>
                `<div class="backup-row mono"><span>${esc(bk.filename)}</span><span>${(bk.size_bytes / 1024).toFixed(1)} KB</span></div>`
            )
            .join("")
        : `<div class="text-xs muted">每天首笔写入时会自动生成 SQLite 快照，最多保留 14 天</div>`;

      // Auth & Devices
      if (state.envPassLocked) {
        $("authStatusHint").textContent = "已启用服务器环境变量 XIAOPIAO_MASTER_PASS 口令保护（如需改密请修改 VPS .env）";
        $("passFormBox").classList.add("hidden");
        $("savePassBtn").classList.add("hidden");
      } else {
        $("authStatusHint").textContent = state.authRequired
          ? "已启用口令保护（可在此修改口令或留空关闭）"
          : "当前未设置口令（公网部署强烈建议设置一个手账口令）";
        $("passFormBox").classList.remove("hidden");
        $("savePassBtn").classList.remove("hidden");
      }
      $("logoutBtn").classList.toggle("hidden", !state.authRequired);

      const devs = devRes.devices || [];
      $("deviceList").innerHTML = devs
        .map(
          (d) => `
        <div class="backup-row">
          <span>${esc(d.device_name)}${d.is_current ? ' <b class="brush-hl">本机</b>' : ""}</span>
          <button type="button" class="chip-act danger-btn" data-revoke-dev="${d.id}">吊销</button>
        </div>`
        )
        .join("");
      $("deviceList").querySelectorAll("[data-revoke-dev]").forEach((b) => {
        b.addEventListener("click", async () => {
          await apiFetch(`/api/auth/devices/${b.dataset.revokeDev}`, { method: "DELETE" });
          showToast("已吊销该设备");
          await loadSettingsView();
        });
      });
    } catch (err) {
      if (err.message !== "UNAUTHORIZED") showToast("加载设置项失败");
    }
  }

  /* ===================== Auth Overlay ===================== */

  function showAuthOverlay() {
    $("authOverlay").classList.remove("hidden");
    $("authErr").textContent = "";
    setTimeout(() => $("authPassInput").focus(), 60);
  }

  function hideAuthOverlay() {
    $("authOverlay").classList.add("hidden");
  }

  /* ===================== Food Journal Module ===================== */

  async function loadFoodView() {
    try {
      const data = await apiFetch(`/api/analytics/food?month=${state.selectedMonth}`);
      state.foodData = data;
      if (data.quick_dishes && data.quick_dishes.length) {
        state.quickDishes = data.quick_dishes;
      }
      renderFoodView();
    } catch (err) {
      if (err.message !== "UNAUTHORIZED") showToast("加载美食手账失败");
    }
  }

  function renderFoodView() {
    const fa = state.foodData;
    if (!fa) return;
    const [, m] = fa.month.split("-");
    $("foodMonthKicker").textContent = `${Number(m)} 月干饭一共花了`;
    $("foodMonthTotal").innerHTML = fmtBigHTML(fa.total_cents);

    $("foodMetaBadges").innerHTML = `
      <span class="stat-pill num">占总消费 ${fa.food_share_pct.toFixed(1)}%</span>
      <span class="stat-pill num">日均 ¥${fmtYuan(fa.daily_avg_cents)}</span>
      <span class="stat-pill num">餐均 ¥${fmtYuan(fa.avg_per_meal_cents)}</span>
      <span class="stat-pill hand">共 ${fa.count} 顿</span>
    `;

    // Top dishes wall
    const dishEl = $("foodTopDishes");
    if (!fa.top_dishes || !fa.top_dishes.length) {
      dishEl.innerHTML = `<div class="muted text-xs">记一笔带「吃了什么」的美食，这里就会自动生成你的吃货榜单 🍜</div>`;
      $("foodDishCountHint").textContent = "等待第一顿";
    } else {
      $("foodDishCountHint").textContent = state.foodDishFilter ? `已筛：${state.foodDishFilter}` : "点菜名可筛选";
      dishEl.innerHTML = fa.top_dishes
        .map(
          (d) => `
          <button type="button" class="dish-rank-chip hand${state.foodDishFilter === d.name ? " active" : ""}" data-dish-filter="${esc(d.name)}">
            <span>${esc(d.name)}</span>
            <span class="dish-rank-meta mono">×${d.count} · ¥${fmtWhole(d.total_cents)}</span>
          </button>`
        )
        .join("");
      dishEl.querySelectorAll(".dish-rank-chip").forEach((b) => {
        b.addEventListener("click", () => {
          const name = b.dataset.dishFilter;
          state.foodDishFilter = state.foodDishFilter === name ? "" : name;
          renderFoodView();
        });
      });
    }

    // Meal cards
    const mealGrid = $("foodMealGrid");
    mealGrid.innerHTML = (fa.by_meal || [])
      .map((mb) => {
        const meta = MEAL_META[mb.meal_type] || MEAL_META.other;
        const active = state.foodMealFilter === mb.meal_type;
        return `
          <button type="button" class="meal-card sk-thin${active ? " active" : ""}" data-meal-filter="${esc(mb.meal_type)}">
            <div class="meal-card-top">
              <span class="hand bold">${meta.emoji} ${esc(mb.label)}</span>
              <span class="mono text-xs muted">${mb.count} 笔</span>
            </div>
            <div class="meal-card-amt num">¥${fmtYuan(mb.total_cents)}</div>
            <div class="meal-card-bar"><span style="width:${Math.min(100, Math.max(mb.total_cents > 0 ? 4 : 0, mb.percent)).toFixed(1)}%"></span></div>
          </button>`;
      })
      .join("");
    mealGrid.querySelectorAll(".meal-card").forEach((b) => {
      b.addEventListener("click", () => {
        const mk = b.dataset.mealFilter;
        state.foodMealFilter = state.foodMealFilter === mk ? "" : mk;
        renderFoodView();
      });
    });

    const hasFilter = Boolean(state.foodMealFilter || state.foodDishFilter);
    $("foodClearFilterBtn").classList.toggle("hidden", !hasFilter);

    // Filter transactions for daily food menu wall
    let filtered = (fa.transactions || []).slice();
    if (state.foodMealFilter) {
      filtered = filtered.filter((t) => {
        const eff = t.meal_type || (t.category_icon === "i-cup" || (t.category_name || "").includes("饮") ? "drink" : "other");
        return eff === state.foodMealFilter;
      });
    }
    if (state.foodDishFilter) {
      filtered = filtered.filter(
        (t) => (t.food_items || "").includes(state.foodDishFilter) || (t.note || "").includes(state.foodDishFilter)
      );
    }

    const filterLabels = [];
    if (state.foodMealFilter && MEAL_META[state.foodMealFilter]) filterLabels.push(MEAL_META[state.foodMealFilter].label);
    if (state.foodDishFilter) filterLabels.push(state.foodDishFilter);
    $("foodLogTitle").textContent = filterLabels.length ? `🍜 干饭手账 · ${filterLabels.join(" / ")}` : "🍜 每日干饭手账";
    $("foodLogCount").textContent = `共 ${filtered.length} 笔`;

    const groupsEl = $("foodLogGroups");
    if (!filtered.length) {
      groupsEl.innerHTML = `
        <div class="sheet-card sk-thin empty-receipt">
          <div class="hand">还没有对应的美食记录 🥢</div>
          <button type="button" class="sk-pill pop-sm btn-primary hand" id="emptyFoodAddBtn">记一顿好吃的</button>
        </div>`;
      const btn = $("emptyFoodAddBtn");
      if (btn) btn.addEventListener("click", () => openEntryModal(null, { foodMode: true, mealType: state.foodMealFilter || "" }));
      return;
    }

    const byDate = new Map();
    for (const tx of filtered) {
      if (!byDate.has(tx.tx_date)) byDate.set(tx.tx_date, []);
      byDate.get(tx.tx_date).push(tx);
    }
    let html = "";
    for (const [dStr, items] of byDate.entries()) {
      const dt = parseDateParts(dStr);
      const sum = items.reduce((s, x) => s + x.amount_cents, 0);
      html += `
        <div class="ledger-day-card sk-thin">
          <div class="ledger-day-head mono">
            <span>${dStr} ${WEEKDAYS_FULL[dt.getDay()]}（${items.length} 餐）</span>
            <b class="num">¥${fmtYuan(sum)}</b>
          </div>
          <div>${items.map((t, i) => txRowHTML(t, i, items.length)).join("")}</div>
        </div>`;
    }
    groupsEl.innerHTML = html;
    groupsEl.querySelectorAll(".tx-row[data-tx-id]").forEach((b) => {
      b.addEventListener("click", () => {
        const found = filtered.find((x) => x.id === Number(b.dataset.txId));
        if (found) openEntryModal(found);
      });
    });
  }

  /* ===================== View Switching & Toast ===================== */

  function switchView(name) {
    state.view = name;
    document.querySelectorAll(".view").forEach((v) => v.classList.toggle("active", v.id === `view-${name}`));
    document.querySelectorAll(".desk-tab, .dock-btn").forEach((b) => {
      b.classList.toggle("active", b.dataset.view === name);
    });
    if (name === "journal") renderJournal();
    if (name === "food") loadFoodView();
    if (name === "calendar") renderCalendarView();
    if (name === "ledger") loadLedgerView();
    if (name === "stats") loadStatsView();
    if (name === "settings") loadSettingsView();
    window.scrollTo({ top: 0, behavior: "instant" });
  }

  function showToast(msg, actionLabel = "", actionFn = null) {
    clearTimeout(state.toastTimer);
    $("toastText").textContent = msg;
    const actBtn = $("toastActionBtn");
    if (actionLabel && actionFn) {
      actBtn.textContent = actionLabel;
      actBtn.classList.remove("hidden");
      actBtn.onclick = () => {
        actBtn.classList.add("hidden");
        $("toastBar").classList.add("hidden");
        actionFn();
      };
    } else {
      actBtn.classList.add("hidden");
      actBtn.onclick = null;
    }
    $("toastBar").classList.remove("hidden");
    state.toastTimer = setTimeout(() => $("toastBar").classList.add("hidden"), actionLabel ? 5200 : 2400);
  }

  /* ===================== Event Wiring ===================== */

  function bindEvents() {
    // Navigation tabs
    document.querySelectorAll(".desk-tab, .dock-btn").forEach((btn) => {
      btn.addEventListener("click", () => switchView(btn.dataset.view));
    });
    $("mobileCalBtn").addEventListener("click", () => switchView(state.view === "calendar" ? "journal" : "calendar"));
    $("mobileLedgerBtn").addEventListener("click", () => switchView(state.view === "ledger" ? "journal" : "ledger"));
    $("brandBtn").addEventListener("click", () => {
      if (state.today) selectDate(state.today);
      switchView("journal");
    });

    // Food module actions
    $("foodQuickAddBtn").addEventListener("click", () =>
      openEntryModal(null, { foodMode: true, mealType: state.foodMealFilter || "", prefillDish: state.foodDishFilter || "" })
    );
    $("foodClearFilterBtn").addEventListener("click", () => {
      state.foodMealFilter = "";
      state.foodDishFilter = "";
      renderFoodView();
    });

    // Month switcher
    $("prevMonthBtn").addEventListener("click", () => changeMonth(-1));
    $("nextMonthBtn").addEventListener("click", () => changeMonth(1));
    $("monthLabelBtn").addEventListener("click", () => {
      if (state.today) selectDate(state.today);
    });

    // Theme quick toggle
    $("themeToggleBtn").addEventListener("click", async () => {
      const cur = document.documentElement.getAttribute("data-theme") === "dark" ? "dark" : "light";
      const next = cur === "dark" ? "light" : "dark";
      state.settings.theme = next;
      applyAppearance();
      try {
        await apiFetch("/api/settings", { method: "PUT", body: JSON.stringify({ theme: next }) });
      } catch {}
    });

    // Refresh, foreground auto-sync & midnight date rollover
    $("refreshDataBtn").addEventListener("click", () => refreshAllData(true));
    const triggerAutoSync = () => {
      if (document.visibilityState === "hidden") return;
      if (!$("entryModal").classList.contains("hidden")) return;
      const dayChanged = Boolean(state.today && formatDateLocal(new Date()) !== state.today);
      if (!dayChanged && Date.now() - state.lastAutoSyncAt < 4000) return;
      refreshAllData(false);
    };
    document.addEventListener("visibilitychange", triggerAutoSync);
    window.addEventListener("focus", triggerAutoSync);
    setInterval(() => {
      if (state.today && formatDateLocal(new Date()) !== state.today) {
        triggerAutoSync();
      }
    }, 60000);

    // Sync badge click
    $("syncBadgeBtn").addEventListener("click", () => flushOfflineQueue(false));
    window.addEventListener("online", () => flushOfflineQueue(false));

    // Quick-add triggers
    $("deskAddBtn").addEventListener("click", () => openEntryModal(null, { foodMode: state.view === "food" }));
    $("mobileAddBtn").addEventListener("click", () => openEntryModal(null, { foodMode: state.view === "food" }));
    $("deskBudgetSticky").addEventListener("click", () => switchView("settings"));
    $("calBudgetSticky").addEventListener("click", () => switchView("settings"));
    $("calJumpJournalBtn").addEventListener("click", () => switchView("journal"));

    // Desktop inline quick-add
    $("inlineSaveBtn").addEventListener("click", submitInlineQuickAdd);
    $("inlineAmountInput").addEventListener("keydown", (e) => {
      if (e.key === "Enter") {
        e.preventDefault();
        submitInlineQuickAdd();
      }
    });
    $("inlineNoteInput").addEventListener("keydown", (e) => {
      if (e.key === "Enter") {
        e.preventDefault();
        submitInlineQuickAdd();
      }
    });

    // Entry modal controls
    $("entryCloseBtn").addEventListener("click", closeEntryModal);
    $("entryModal").addEventListener("click", (e) => {
      if (e.target === $("entryModal")) closeEntryModal();
    });
    $("entryTodayBtn").addEventListener("click", () => {
      $("entryDateInput").value = state.today || formatDateLocal(new Date());
      renderModalState();
    });
    $("entryYesterdayBtn").addEventListener("click", () => {
      $("entryDateInput").value = shiftDate(state.today || formatDateLocal(new Date()), -1);
      renderModalState();
    });
    $("entryDateInput").addEventListener("change", () => renderModalState());
    $("entryMealRow").querySelectorAll(".meal-seg").forEach((pill) => {
      pill.addEventListener("click", () => {
        state.modalMealType = state.modalMealType === pill.dataset.meal ? "" : pill.dataset.meal;
        renderModalState();
      });
    });
    $("entryPrimaryInput").addEventListener("focus", () => {
      if (isFoodCategory(getCategory(state.modalCatId)) && !state.modalDishOpen) {
        state.modalDishOpen = true;
        renderModalState();
      }
    });
    $("entryPrimaryInput").addEventListener("keydown", (e) => {
      if (e.key === "Enter") {
        e.preventDefault();
        submitEntryModal();
      }
    });
    $("entryMoreBtn").addEventListener("click", () => {
      state.modalExtrasOpen = !state.modalExtrasOpen;
      renderModalState();
    });
    $("entryExtraNoteInput").addEventListener("input", () => {
      const showFood = isFoodCategory(getCategory(state.modalCatId));
      const extraCount = state.modalTags.size + (showFood && $("entryExtraNoteInput").value.trim() ? 1 : 0);
      $("entryMoreBtn").textContent = extraCount > 0 ? `#${extraCount}` : "#";
      $("entryMoreBtn").classList.toggle("active", state.modalExtrasOpen || extraCount > 0);
    });
    $("entryDeleteBtn").addEventListener("click", deleteEditingTx);
    $("entryKeypad").querySelectorAll(".key-btn").forEach((b) => {
      b.addEventListener("click", () => handleKeypadPress(b.dataset.key));
    });

    // One-tap mobile pairing link generator
    $("genPairLinkBtn").addEventListener("click", async () => {
      try {
        const res = await apiFetch("/api/auth/issue-device", {
          method: "POST",
          body: JSON.stringify({ device_name: "手机一键直连" }),
        });
        const base = new URL("./", document.baseURI).href;
        const link = `${base}#autologin=${encodeURIComponent(res.token)}`;
        const out = $("pairLinkOutput");
        out.value = link;
        out.classList.remove("hidden");
        out.select();
        if (navigator.clipboard && navigator.clipboard.writeText) {
          await navigator.clipboard.writeText(link).catch(() => {});
        }
        showToast("已生成并复制手机一键登录链接 ✓");
        await loadSettingsView();
      } catch (err) {
        showToast(err.message);
      }
    });

    // Ledger filters
    let searchTimer = null;
    $("ledgerSearchInput").addEventListener("input", (e) => {
      state.ledgerQuery = e.target.value;
      clearTimeout(searchTimer);
      searchTimer = setTimeout(loadLedgerView, 220);
    });
    $("ledgerScopeSelect").addEventListener("change", (e) => {
      state.ledgerMonthScope = e.target.value;
      loadLedgerView();
    });
    $("ledgerCatSelect").addEventListener("change", (e) => {
      state.ledgerCatId = Number(e.target.value);
      loadLedgerView();
    });
    $("ledgerResetBtn").addEventListener("click", () => {
      state.ledgerCatId = 0;
      state.ledgerQuery = "";
      state.ledgerMonthScope = "month";
      loadLedgerView();
    });
    $("ledgerExportCsvBtn").addEventListener("click", () => {
      const m = state.ledgerMonthScope === "month" ? `?month=${state.selectedMonth}` : "";
      window.location.href = appUrl(`/api/export/csv${m}`);
    });

    // Stats period switcher
    document.querySelectorAll(".seg-btn").forEach((b) => {
      b.addEventListener("click", () => {
        state.statsPeriod = b.dataset.period;
        loadStatsView();
      });
    });
    $("prevYearBtn").addEventListener("click", () => {
      state.statsYear = String(Number(state.statsYear) - 1);
      loadStatsView();
    });
    $("nextYearBtn").addEventListener("click", () => {
      state.statsYear = String(Number(state.statsYear) + 1);
      loadStatsView();
    });

    // Settings actions
    $("saveDefBudgetBtn").addEventListener("click", async () => {
      const lim = Math.round(Number($("setDefBudgetInput").value || 0) * 100);
      const daily = Math.round(Number($("setDefDailyInput").value || 0) * 100);
      try {
        const res = await apiFetch("/api/budgets/default", {
          method: "PUT",
          body: JSON.stringify({ limit_cents: lim, daily_limit_cents: daily }),
        });
        state.defaultBudget = res.budget;
        await refreshCurrentMonthAndDay();
        showToast("默认月预算已更新 ✓");
      } catch (err) {
        showToast(err.message);
      }
    });
    $("saveCurMonthBudgetBtn").addEventListener("click", async () => {
      const lim = Math.round(Number($("setDefBudgetInput").value || 0) * 100);
      const daily = Math.round(Number($("setDefDailyInput").value || 0) * 100);
      try {
        await apiFetch(`/api/budgets/${state.selectedMonth}`, {
          method: "PUT",
          body: JSON.stringify({ limit_cents: lim, daily_limit_cents: daily }),
        });
        await refreshCurrentMonthAndDay();
        showToast(`已设置 ${state.selectedMonth} 专属预算 ✓`);
      } catch (err) {
        showToast(err.message);
      }
    });
    $("saveAppearanceBtn").addEventListener("click", async () => {
      const patch = {
        theme: $("setThemeSelect").value,
        handdrawn_level: $("setHanddrawnSelect").value,
        journal_title: $("setTitleInput").value.trim() || "小票本",
        quick_tags: $("setTagsInput").value.trim(),
      };
      try {
        const res = await apiFetch("/api/settings", { method: "PUT", body: JSON.stringify(patch) });
        state.settings = res.settings;
        applyAppearance();
        showToast("手账外观已保存 ✓");
      } catch (err) {
        showToast(err.message);
      }
    });
    $("addCatBtn").addEventListener("click", async () => {
      const name = $("newCatName").value.trim();
      if (!name) return;
      try {
        await apiFetch("/api/categories", {
          method: "POST",
          body: JSON.stringify({
            name,
            icon_key: $("newCatIcon").value,
            color_hex: $("newCatColor").value,
          }),
        });
        $("newCatName").value = "";
        await loadBootstrap();
        await loadSettingsView();
        showToast(`已新增分类「${name}」✓`);
      } catch (err) {
        showToast(err.message);
      }
    });

    // Backups & export/import
    $("retrySyncBtn").addEventListener("click", () => flushOfflineQueue(false));
    $("exportCsvAllBtn").addEventListener("click", () => (window.location.href = appUrl("/api/export/csv")));
    $("exportJsonBtn").addEventListener("click", () => (window.location.href = appUrl("/api/export/json")));
    $("importJsonInput").addEventListener("change", async (e) => {
      const file = e.target.files?.[0];
      if (!file) return;
      try {
        const txt = await file.text();
        const res = await apiFetch("/api/import/json", { method: "POST", body: txt });
        showToast(`导入完成：新增 ${res.imported} 笔，跳过重复 ${res.skipped} 笔`);
        await loadBootstrap();
      } catch (err) {
        showToast("导入失败：" + err.message);
      } finally {
        e.target.value = "";
      }
    });
    $("createServerBackupBtn").addEventListener("click", async () => {
      try {
        const res = await apiFetch("/api/backups", { method: "POST" });
        showToast(`已生成快照 ${res.backup.filename}`);
        await loadSettingsView();
      } catch (err) {
        showToast(err.message);
      }
    });

    // Auth form & password update
    $("authForm").addEventListener("submit", async (e) => {
      e.preventDefault();
      $("authErr").textContent = "";
      try {
        const res = await apiFetch("/api/auth/login", {
          method: "POST",
          body: JSON.stringify({
            password: $("authPassInput").value,
            device_name: $("authDeviceInput").value.trim() || navigator.userAgent.slice(0, 28),
          }),
        });
        setToken(res.token || "");
        $("authPassInput").value = "";
        hideAuthOverlay();
        await loadBootstrap();
        await flushOfflineQueue(true);
      } catch (err) {
        $("authErr").textContent = err.message === "UNAUTHORIZED" ? "口令不对，再检查一下" : err.message;
      }
    });
    $("savePassBtn").addEventListener("click", async () => {
      try {
        const res = await apiFetch("/api/auth/password", {
          method: "PUT",
          body: JSON.stringify({
            current_password: $("curPassInput").value,
            new_password: $("newPassInput").value,
          }),
        });
        if (res.token) setToken(res.token);
        state.authRequired = !!res.auth_required;
        $("curPassInput").value = "";
        $("newPassInput").value = "";
        showToast(state.authRequired ? "手账口令已更新 ✓" : "已关闭口令保护");
        await loadSettingsView();
      } catch (err) {
        showToast(err.message);
      }
    });
    $("logoutBtn").addEventListener("click", async () => {
      try {
        await apiFetch("/api/auth/logout", { method: "POST" });
      } catch {}
      setToken("");
      showAuthOverlay();
    });

    // Desktop keyboard shortcuts
    window.addEventListener("keydown", (e) => {
      const tag = (document.activeElement?.tagName || "").toUpperCase();
      const typing = tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT";
      const modalOpen = !$("entryModal").classList.contains("hidden");

      if (e.key === "Escape" && modalOpen) {
        closeEntryModal();
        return;
      }
      if (modalOpen && !typing) {
        if (/^[0-9.+-]$/.test(e.key)) {
          e.preventDefault();
          handleKeypadPress(e.key);
        } else if (e.key === "Backspace") {
          e.preventDefault();
          handleKeypadPress("back");
        } else if (e.key === "Enter") {
          e.preventDefault();
          handleKeypadPress("save");
        }
        return;
      }
      if (typing || !$("authOverlay").classList.contains("hidden")) return;

      if (e.key === "n" || e.key === "N") {
        e.preventDefault();
        openEntryModal(null);
      } else if (state.view === "journal" && e.key === "ArrowLeft" && state.selectedDate) {
        selectDate(shiftDate(state.selectedDate, -1));
      } else if (state.view === "journal" && e.key === "ArrowRight" && state.selectedDate) {
        selectDate(shiftDate(state.selectedDate, 1));
      }
    });
  }

  function registerSW() {
    if ("serviceWorker" in navigator && location.protocol.startsWith("http")) {
      navigator.serviceWorker.register(appUrl("sw.js")).catch(() => {});
    }
  }

  document.addEventListener("DOMContentLoaded", initApp);
})();