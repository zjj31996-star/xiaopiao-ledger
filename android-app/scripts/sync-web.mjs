import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const srcDir = path.resolve(__dirname, "..", "..", "frontend");
const dstDir = path.resolve(__dirname, "..", "www");

fs.rmSync(dstDir, { recursive: true, force: true });
fs.mkdirSync(dstDir, { recursive: true });

fs.copyFileSync(path.join(srcDir, "icon.svg"), path.join(dstDir, "icon.svg"));

// Optional build-time defaults (ONLY inject in private repos or local personal builds, NEVER commit secrets):
const defaultUrl = (process.env.XIAOPIAO_DEFAULT_URL || "").trim().replace(/\/+$/, "");
const defaultPass = (process.env.XIAOPIAO_DEFAULT_PASS || "").trim();

const launcherHtml = `<!DOCTYPE html>
<html lang="zh-CN">
<head>
  <meta charset="UTF-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1.0, maximum-scale=1.0, user-scalable=no, viewport-fit=cover" />
  <title>小票本</title>
  <style>
    * { box-sizing: border-box; }
    body {
      margin: 0; min-height: 100vh; display: flex; align-items: center; justify-content: center;
      padding: 24px;
      background-color: #f3e7d3;
      background-image: radial-gradient(rgba(59,43,32,0.14) 1px, transparent 1.1px);
      background-size: 18px 18px;
      color: #3b2b20;
      font-family: "PingFang SC", "HarmonyOS Sans SC", "MiSans", sans-serif;
    }
    .card {
      position: relative; width: 100%; max-width: 390px;
      background: #fffaf0;
      border: 2px solid #3b2b20;
      border-radius: 16px 6px 14px 7px / 7px 14px 6px 16px;
      padding: 28px 22px 24px; text-align: center;
      box-shadow: 4px 5px 0 #3b2b20;
    }
    .tape {
      position: absolute; width: 84px; height: 22px; left: 50%; margin-left: -42px; top: -11px;
      transform: rotate(-3deg);
      background: repeating-linear-gradient(90deg, rgba(216,108,71,.36) 0 8px, transparent 8px 16px),
                  repeating-linear-gradient(0deg, rgba(216,108,71,.36) 0 8px, transparent 8px 16px),
                  rgba(255,244,228,.86);
    }
    img { width: 68px; height: 68px; border-radius: 16px; margin-bottom: 12px; }
    h1 { margin: 0 0 6px; font-size: 22px; font-family: "Kaiti SC", "STKaiti", serif; }
    p { margin: 0 0 16px; font-size: 13px; color: #6b5443; line-height: 1.55; }
    input {
      width: 100%; padding: 12px 14px;
      border: 1.8px solid #3b2b20;
      border-radius: 12px 5px 11px 6px / 6px 11px 5px 12px;
      background: #eedcb9; color: #3b2b20; font-size: 14px; outline: none; margin-bottom: 10px;
    }
    input:focus { border-color: #d86c47; }
    button {
      width: 100%; padding: 12px;
      border: 2px solid #3b2b20;
      border-radius: 255px 20px 225px 22px / 22px 225px 20px 255px;
      background: #f5be49; color: #3b2b20; font-size: 15px; font-weight: 700; cursor: pointer;
      box-shadow: 3px 3px 0 #3b2b20;
    }
    .ghost {
      background: #fffaf0; color: #6b5443; margin-top: 10px; box-shadow: 2px 2px 0 #3b2b20;
    }
    .msg { font-size: 12.5px; color: #c23f34; margin-top: 10px; min-height: 18px; }
    .hidden { display: none; }
  </style>
</head>
<body>
  <div id="loadingBox" class="card hidden">
    <div class="tape"></div>
    <img src="./icon.svg" alt="小票本" />
    <h1>小票本</h1>
    <p id="loadStatus">正在打开你的手账本...</p>
    <button class="ghost" onclick="showSetup()">修改服务器设置</button>
  </div>

  <div id="setupBox" class="card hidden">
    <div class="tape"></div>
    <img src="./icon.svg" alt="小票本" />
    <h1>一步直连手账本</h1>
    <p>粘贴电脑端「手机一键登录链接」，或直接填服务器地址 + 口令（只需填一次，以后打开直接进）。</p>
    <input id="urlInput" type="url" placeholder="服务器地址 或 一键登录链接（含 #autologin=）" />
    <input id="passInput" type="password" placeholder="手账口令（粘贴一键链接或未设口令可留空）" />
    <button id="btnGo" onclick="connectAndSave()">连接并直接进入手账</button>
    <div id="errMsg" class="msg"></div>
  </div>

  <script>
    const KEY_URL = "xp_live_server_url";
    const KEY_PAIRED = "xp_live_paired_once";
    const BUILTIN_URL = ${JSON.stringify(defaultUrl)};
    const BUILTIN_PASS = ${JSON.stringify(defaultPass)};

    function parseInput(raw) {
      let txt = (raw || "").trim();
      if (!txt) return { baseUrl: "", token: "" };
      if (!/^https?:\\/\\//i.test(txt)) txt = "https://" + txt;
      let token = "";
      const hashIdx = txt.indexOf("#");
      if (hashIdx >= 0) {
        const hash = txt.slice(hashIdx + 1);
        const m = hash.match(/autologin=([^&]+)/i);
        if (m) {
          try { token = decodeURIComponent(m[1]).trim(); } catch {}
        }
        txt = txt.slice(0, hashIdx);
      }
      txt = txt.replace(/\\/+$/, "");
      return { baseUrl: txt, token };
    }

    function showSetup(err) {
      document.getElementById("loadingBox").classList.add("hidden");
      document.getElementById("setupBox").classList.remove("hidden");
      document.getElementById("urlInput").value = localStorage.getItem(KEY_URL) || BUILTIN_URL || "";
      document.getElementById("errMsg").textContent = err || "";
      document.getElementById("btnGo").disabled = false;
    }

    async function loginAndRedirect(baseUrl, password, existingToken) {
      document.getElementById("setupBox").classList.add("hidden");
      document.getElementById("loadingBox").classList.remove("hidden");
      document.getElementById("loadStatus").textContent = "正在连接并自动登录...";

      if (existingToken) {
        localStorage.setItem(KEY_URL, baseUrl);
        localStorage.setItem(KEY_PAIRED, "1");
        window.location.replace(baseUrl + "/#autologin=" + encodeURIComponent(existingToken));
        return;
      }

      if (password) {
        try {
          const ctrl = new AbortController();
          const t = setTimeout(() => ctrl.abort(), 8000);
          const resp = await fetch(baseUrl + "/api/auth/login", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ password, device_name: "小票本 Android" }),
            signal: ctrl.signal
          });
          clearTimeout(t);
          if (!resp.ok) {
            const errData = await resp.json().catch(() => ({}));
            throw new Error(errData.error || ("登录失败 HTTP " + resp.status));
          }
          const data = await resp.json();
          localStorage.setItem(KEY_URL, baseUrl);
          localStorage.setItem(KEY_PAIRED, "1");
          if (data.token) {
            window.location.replace(baseUrl + "/#autologin=" + encodeURIComponent(data.token));
            return;
          }
        } catch (e) {
          showSetup("自动登录失败：" + (e.message || e));
          return;
        }
      }

      localStorage.setItem(KEY_URL, baseUrl);
      window.location.replace(baseUrl + "/");
    }

    async function connectAndSave() {
      const btn = document.getElementById("btnGo");
      const errEl = document.getElementById("errMsg");
      const parsed = parseInput(document.getElementById("urlInput").value);
      const pass = (document.getElementById("passInput").value || "").trim();
      if (!parsed.baseUrl) {
        errEl.textContent = "请填写服务器地址或粘贴一键登录链接";
        return;
      }
      btn.disabled = true;
      errEl.textContent = "正在检测服务器连通性...";
      try {
        const ctrl = new AbortController();
        const t = setTimeout(() => ctrl.abort(), 8000);
        const resp = await fetch(parsed.baseUrl + "/api/health", { signal: ctrl.signal });
        clearTimeout(t);
        if (!resp.ok) throw new Error("HTTP " + resp.status);
        await loginAndRedirect(parsed.baseUrl, pass, parsed.token);
      } catch (e) {
        btn.disabled = false;
        errEl.textContent = "连接失败（请确认地址、HTTPS 证书或网络）：" + (e.message || e);
      }
    }

    (function boot() {
      const savedUrl = localStorage.getItem(KEY_URL);
      const alreadyPaired = localStorage.getItem(KEY_PAIRED) === "1";
      if (savedUrl) {
        if (!alreadyPaired && BUILTIN_PASS && savedUrl === BUILTIN_URL) {
          loginAndRedirect(savedUrl, BUILTIN_PASS, "");
        } else {
          document.getElementById("loadingBox").classList.remove("hidden");
          window.location.replace(savedUrl + "/");
        }
        return;
      }
      if (BUILTIN_URL) {
        loginAndRedirect(BUILTIN_URL, BUILTIN_PASS, "");
        return;
      }
      showSetup();
    })();
  </script>
</body>
</html>
`;

fs.writeFileSync(path.join(dstDir, "index.html"), launcherHtml, "utf8");
console.log("Synced Android launcher shell to", dstDir, defaultUrl ? "(with built-in direct-login target)" : "(generic public shell)");
