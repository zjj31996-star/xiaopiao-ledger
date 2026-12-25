# 小票本 · XiaoPiao Ledger

暖色手绘风的个人每日消费手账，支持 **安卓 APK + 电脑网页** 实时同步，专为低内存单核 VPS 打造。

## 一、核心亮点

- **极低内存占用**：纯 Go 单文件二进制 + SQLite (WAL)，默认 `GOMEMLIMIT=28MiB`，`systemd` 限额 `MemoryMax=48M`，与现有服务同机运行毫无压力。
- **浓手绘 · 暖色手账审美**：
  - 点阵复古手账纸、奶油撕边小票、扒边小橘猫、格纹/波点/斜纹纸胶带、朱砂「已记」印章、彩铅斜线涂色月历热力图、溢色水彩分类贴纸。
  - 电脑端呈现为「摊开的金属活页手账本」（左页月历 + 预算便签 + 分类占比；右页当日小票 + 常驻快捷记账）；手机端为手账流 + 底部悬浮胶囊导航 + 3 秒手绘计算器键盘。
  - 内置 **深色「烛光夜账」模式** 与 **「浓手绘 / 简约手账」装饰开关**。
- **3 秒手动记花费 + 离线队列**：
  - 金额以整数「分」落库杜绝浮点误差；数字键盘内置 `＋ / －` 简单运算。
  - 地铁/弱网下照常记账，前端以唯一 `client_tx_id` 暂存本地队列，联网自动幂等批量同步，不丢账也不重复。
  - 误删支持一键「撤销」恢复；内置每日首笔写入自动 SQLite 快照备份（保留 14 天）+ CSV（Excel UTF-8 BOM）/ JSON 导入导出。
- **安卓永久热更新 APK**：
  - 公开仓库不含任何私人域名与账本数据；首次打开 APK 绑定你的 HTTPS 域名后，以后更新服务端即可自动热更新界面，无需重装 APK。

---

## 二、海外 VPS 一分钟部署（单二进制，零运行时依赖）

### 1. 下载单文件二进制（以 `linux-amd64` 为例）
```bash
sudo mkdir -p /opt/xiaopiao-ledger/data
cd /opt/xiaopiao-ledger
curl -L -o xiaopiao-ledger https://github.com/zjj31996-star/xiaopiao-ledger/releases/download/latest/xiaopiao-ledger-linux-amd64
chmod +x xiaopiao-ledger
```

### 2. 配置手账主口令（强烈建议公网部署时设置）
```bash
cat <<'EOF' > /opt/xiaopiao-ledger/.env
XIAOPIAO_MASTER_PASS=替换成你的私人强口令
EOF
chmod 600 /opt/xiaopiao-ledger/.env
```
*(若暂不写 `.env`，首次打开网页后也可以在「设置 → 口令保护」中随时设置口令。)*

### 3. 注册 `systemd` 服务（内存硬封顶 `48M`）
将 [`deploy/xiaopiao.service`](./deploy/xiaopiao.service) 复制到 `/etc/systemd/system/xiaopiao.service`：
```bash
sudo systemctl daemon-reload
sudo systemctl enable --now xiaopiao
sudo systemctl status xiaopiao
```

### 4. 追加 Caddy 自动 HTTPS 反代
在现有的 `Caddyfile` 末尾追加 [`deploy/Caddyfile`](./deploy/Caddyfile) 的 3 行配置并重载 Caddy：
```caddyfile
pay.你的域名.com {
    reverse_proxy 127.0.0.1:18910
}
```
```bash
sudo systemctl reload caddy
```

---

## 三、安卓手机安装

1. 前往本仓库 **Releases (`latest`)** 页面直接下载 `XiaoPiao-android.apk` 并安装。
2. 首次打开输入你的服务器地址（如 `https://pay.你的域名.com`）并输入手账口令，之后永久自动同步最新手账界面。

---

## 四、本地开发与编译

```bash
# 直接运行（默认监听 http://127.0.0.1:18910，数据保存在 ./data/ledger.db）
go run .

# 开发前端时热加载磁盘文件（无需重新编译 Go）
XIAOPIAO_FRONTEND_DIR=./frontend go run .

# 运行全部测试
go vet ./... && go test ./...
node --check frontend/app.js
```

> 协作与安全规范请参见 [`AGENTS.md`](./AGENTS.md)。
