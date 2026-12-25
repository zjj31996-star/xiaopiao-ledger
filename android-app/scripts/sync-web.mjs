import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const srcDir = path.resolve(__dirname, "..", "..", "frontend");
const dstDir = path.resolve(__dirname, "..", "www");

fs.rmSync(dstDir, { recursive: true, force: true });
fs.mkdirSync(dstDir, { recursive: true });

fs.copyFileSync(path.join(srcDir, "icon.svg"), path.join(dstDir, "icon.svg"));

// Permanent Auto-Updating WebView Launcher Shell:
// User enters their private VPS HTTPS URL once -> saved in localStorage
// -> loads the live latest hand-drawn journal UI directly inside Android WebView
// (zero private domain leaked in public GitHub, zero future APK reinstalls needed).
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
      position: relative; width: 100%; max-width: 380px;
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
    p { margin: 0 0 18px; font-size: 13px; color: #6b5443; line-height: 1.55; }
    input {
      width: 100%; padding: 12px 14px;
      border: 1.8px solid #3b2b20;
      border-radius: 12px 5px 11px 6px / 6px 11px 5px 12px;
      background: #eedcb9; color: #3b2b20; font-size: 14px; outline: none; margin-bottom: 12px;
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
    <button class="ghost" onclick="showSetup()">修改服务器地址</button>
  </div>

  <div id="setupBox" class="card hidden">
    <div class="tape"></div>
    <img src="./icon.svg" alt="小票本" />
    <h1>绑定你的手账服务器</h1>
    <p>只需填写一次你的 VPS 地址。绑定后每次打开自动加载最新版手账界面，无需重装 APK。</p>
    <input id="urlInput" type="url" placeholder="https://pay.你的域名.com" />
    <button id="btnGo" onclick="connectAndSave()">连接并打开手账本</button>
    <div id="errMsg" class="msg"></div>
  </div>

  <script>
    const KEY = "xp_live_server_url";

    function normalizeUrl(raw) {
      let u = (raw || "").trim().replace(/\\/+$/, "");
      if (u && !/^https?:\\/\\//i.test(u)) u = "https://" + u;
      return u;
    }

    function showSetup(err) {
      document.getElementById("loadingBox").classList.add("hidden");
      document.getElementById("setupBox").classList.remove("hidden");
      document.getElementById("urlInput").value = localStorage.getItem(KEY) || "";
      document.getElementById("errMsg").textContent = err || "";
    }

    async function launch(url) {
      document.getElementById("setupBox").classList.add("hidden");
      document.getElementById("loadingBox").classList.remove("hidden");
      document.getElementById("loadStatus").textContent = "正在连接最新手账界面...";
      window.location.replace(url + "/");
    }

    async function connectAndSave() {
      const btn = document.getElementById("btnGo");
      const errEl = document.getElementById("errMsg");
      const url = normalizeUrl(document.getElementById("urlInput").value);
      if (!url) {
        errEl.textContent = "请先填写服务器地址";
        return;
      }
      btn.disabled = true;
      errEl.textContent = "正在检测服务器连通性...";
      try {
        const ctrl = new AbortController();
        const t = setTimeout(() => ctrl.abort(), 8000);
        const resp = await fetch(url + "/api/health", { signal: ctrl.signal });
        clearTimeout(t);
        if (!resp.ok) throw new Error("HTTP " + resp.status);
        localStorage.setItem(KEY, url);
        launch(url);
      } catch (e) {
        btn.disabled = false;
        errEl.textContent = "连接失败（请确认地址、HTTPS 证书或网络）：" + (e.message || e);
      }
    }

    const saved = localStorage.getItem(KEY);
    if (saved) {
      launch(saved);
    } else {
      showSetup();
    }
  </script>
</body>
</html>
`;

fs.writeFileSync(path.join(dstDir, "index.html"), launcherHtml, "utf8");
console.log("Synced Android launcher shell to", dstDir);
