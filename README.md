# lmcwhm

自研單機 Linux 伺服器控制面板，定位接近 aaPanel／寶塔：**Go 單一 Binary + Vue 3 / Naive UI**，以網頁管理網站、資料庫、Docker、安全、備份及系統設定。

目前文件對應 **`v0.29.5`**。實際架構、驗證範圍及後續路線見 [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)；開發及 AI agent 工作守則見 [AGENTS.md](AGENTS.md)。

## 功能總覽

| 範圍 | 主要功能 |
|---|---|
| 面板核心 | 管理員及子用戶、模組／網站權限、bcrypt、TOTP 2FA、Session + CSRF、安全入口、授權 IP、綁定域名、BasicAuth、面板 SSL、操作日誌 |
| 網站 | PHP、靜態、Node.js、Python、Java、反向代理、TLS 直通、別名、通配符、到期停用、每站專屬暫停頁及真實 IP 例外、偽靜態、gRPC、自訂錯誤頁 |
| Edge / SSL | HAProxy 80/443、IPv4/IPv6、SNI exact/wildcard routing、Nginx、HTTP-01 / DNS-01、Let's Encrypt、LiteSSL、自訂 ACME CA、自動續期 |
| App Store | 多版本 PHP（Low／Busy 共享 pools、Auto 智能切換）、Node.js、Python、Java、MySQL、MariaDB、PostgreSQL、MongoDB、SQL Server、Redis、Memcached、WP-CLI、Adminer、phpMyAdmin；容器或 source compile、patch update、immutable project releases |
| 資料庫 | 建庫及用戶、權限、設定、Redis keys、phpMyAdmin、備份／匯入、回收站、資料表 repair／optimize／engine／comment／structure tools |
| Docker | Containers、Images、Volumes、Networks、Compose、registries、即時用量、日誌、exec terminal、綁定域名 |
| 檔案 / Terminal | `os.Root` 路徑沙盒、分塊上傳、編輯歷史、權限／擁有者、回收站、分享、全文搜尋、遠程下載、zip/tar.gz/7z/rar、CodeMirror、xterm.js PTY、多分頁、遠端 SSH 登入 |
| 安全 | nftables、Cloudflare／Linode 封鎖同步、IP/UA/URL lists、可信 IP feeds、Cloudflare／Tunnel 可信來源真實 IP、WAF + OWASP CRS、CrowdSec、自動封鎖、流量總覽、安全掃描、Webshell 掃描、防篡改 |
| 運維 | Dashboard、資源監控、日誌中心、Cron、網站報表、告警、可取消 durable tasks、FTP/SFTP、WordPress、Composer、Varnish、工具箱（系統、systemd 進程守護及撥測） |
| 備份 / 遷移 | 網站、資料庫、Docker volumes、任意目錄及面板備份；SHA256 manifest、獨立 key 加密、隔離還原演練、本地、Google Drive、OneDrive；整機快照、升級、回滾、離線安裝 |
| 整合 | Cloudflare DNS Zone Editor、郵件伺服器、REST API + OpenAPI、可加密翻查／編輯到期／暫停嘅 API Token、獨立 UUID MCP URL、指定 AI Agent、完整 MCP 工具及連線 Prompt、Claude／OpenRouter AI 助手 |
| UX | 五種語言、沿用 Naive UI 並依 Nuxt UI 設計原則統一主題、保持編輯狀態嘅響應式導航、PWA App Push（logout 後仍接收，可直達告警詳情）、深色主題、可自訂選單及品牌 Logo、包含任務及告警詳情嘅消息盒子；獨立網站監控頁提供 PV／UV、QPS、頻寬、錯誤、回應時間、GeoIP／ASN、真假 Bot、最近請求及 IP 行為，並連結網站撥測與防火牆 |

呢個係**單機管理面板**：子用戶只係操作員，唔係 cPanel tenant；目前冇 Reseller、套餐或多機 Agent。

MCP 支援 Streamable HTTP 及 SSH stdio，常用專用工具加 `list_api_endpoints` / `call_api` 可控制全部 JSON REST 功能；每個 Token 有獨立 UUID URL，可只允許 Kimi／DeepSeek／Claude／ChatGPT（兼容舊 Codex Token），介面可複製包含實際 URL 及 Token 嘅連線 Prompt。新增 IP／信任名單完整分頁、IP 國家與命中證據、UA／URL 模式及雲端防火牆實際規則唯讀工具。詳見 [MCP 設定教學](docs/MCP.md)。

告警中心可新增「WAF 自動封鎖 IP（未命中其他黑名單）」規則，選擇通知渠道後啟用：只通知由 WAF 觸發嘅新自動封鎖，而且該 IP／網段未被本機有效封鎖清單覆蓋（包含 CIDR）。手動、MCP、其他自動封鎖、清單／社群同步及續期都唔觸發。只檢查面板保存資料，唔會將 IP 傳去外部黑名單查詢。

防火牆加固：保留來源站 403、自選狀態碼與自訂錯誤頁，WAF 計數按規則證據判斷。手動 IP 黑白名單統一套用到面板／API／MCP、網站／WAF、主機及啟用嘅雲端目標；手動 IP 白名單優先於所有 IP 黑名單，HTTP 手動 UA 白名單亦優先。真實 IP 只接受可信代理提供嘅地址，XFF 由右至左核對代理鏈，唔會盲信標頭或將未確認代理當訪客。舊範圍豁免遷移成統一白名單並保留原始資料；舊登入／auto-ban 設定另提供選擇性預覽遷移。逐站觀察、版本歷史及衝突檢查、90 日決策歷史、Edge／WAF 請求關聯及內部健康檢查分類，配合各層套用狀態、逐雲端目標唯讀核對。供應商及非 HTTP 限制、升級／回退與驗證範圍見 [架構文件](docs/ARCHITECTURE.md#firewall-hardening)。

## 系統需求

- 建議 **Ubuntu 22.04 / 24.04**，root、systemd、Docker、nftables。
- 安裝腳本仍接受 Ubuntu 20.04，但其標準支援已於 2025-05 完結，只應喺 ESM 環境使用。
- 網站功能需要本機 **80 / 443**；面板使用獨立 port。FTP、郵件或資料庫遠端存取會按設定使用額外 ports。
- 本機開發支援 macOS；防火牆、systemd、容器及完整網站 E2E 必須喺隔離 Ubuntu 環境執行，**唔好喺生產 Server 跑測試腳本**。

## 本機開發

需要 Go `1.27.3`、Node.js 22 及 npm。

```bash
make web        # npm ci、TypeScript 檢查及建置 web/dist
make dev-init   # 全新 ./.dev 初始化：admin / admin12345、port 18888、入口 /console
make dev        # https://127.0.0.1:18888/console
make test       # go vet ./... + go test ./...
make linux      # Linux amd64 / arm64 binaries
```

前端熱更新：保持 `make dev`，另開：

```bash
cd web
npm run dev
# http://localhost:5173/console
```

`dev-init` 只應用於全新開發資料目錄；現有 `.dev` 內嘅帳號及設定唔應當作生產備份。

## 安裝到 VPS

以 root 執行：

```bash
curl -fsSL https://raw.githubusercontent.com/wilsonstar90/lmcwhm/main/deploy/install.sh | sudo bash
```

自訂 port、安全入口及帳號：

```bash
curl -fsSL https://raw.githubusercontent.com/wilsonstar90/lmcwhm/main/deploy/install.sh | sudo bash -s -- --port 8888 --entry /console --username admin
```

其他選項包括 `--password`、`--version v0.29.5`、`--skip-docker`、`--binary ./lmcwhm-linux-amd64`、`--channel beta` 及 `--offline <包>`。`--repair-docker` 只應喺明確接受 Docker 及所有容器中斷時使用。

新建立嘅備份會附 SHA256 及 `.manifest.json`；本地／雲端還原前會先驗證 archive，舊備份冇 checksum 時仍保持兼容。可喺告警中心啟用 App Push；亦可以喺備份頁啟用獨立 recovery key 加密及執行唔覆蓋正式資料嘅還原演練。Recovery key 必須另外離線保存。

安裝後請立即：

1. 保存隨機產生嘅密碼及安全入口，並修改預設／開發密碼。
2. 喺雲防火牆只放行必要來源及 ports。
3. 啟用面板 SSL、TOTP 2FA，按需要設定授權 IP。
4. 設定 ACME email；需要自動 DNS／DNS-01 時再設定 Cloudflare Token。
5. 另找獨立機器驗證備份還原，唔好只確認備份檔存在。

## 更新、修復及救援

重跑安裝命令會進入修復／更新模式。流程包括 `flock` 互斥、備份 `data/`、更換 binary、migration、重啟及 `/healthz` 健康檢查；啟動失敗會還原舊 binary 同資料，並再次驗證 rollback 健康狀態。官方 Release 下載必須通過 SHA256 校驗。

Docker 已安裝但不健康時，預設會停止安裝而唔會 restart 或 reinstall；只有明確使用 `--repair-docker` 才會進入可能中斷所有容器嘅修復流程。

| 命令 | 作用 |
|---|---|
| `sudo lmcwhm update` | 更新；可用 `--version` 或 `--channel beta` |
| `sudo lmcwhm rollback` | 回滾 binary；`--with-data` 同時還原更新前資料 |
| `sudo lmcwhm repair` | 重裝目前版本及修復服務 |
| `sudo lmcwhm reset-panel` | 重設安全入口、管理員密碼及面板存取限制 |
| `sudo lmcwhm firewall-off` | 鎖死自己時關閉面板管理嘅 nftables 規則 |
| `sudo lmcwhm snapshot restore <檔案或連結>` | 還原整機快照 |

以上命令會改變實際 Server；執行前必須確認目標機器、版本及備份。

## CLI

直接輸入 `lmcwhm` 顯示選單。常用子命令：

- `default`、`start|stop|restart|reload|status`、`log`
- `passwd`、`username`、`port`、`entry`、`ssl-off`、`2fa-off`
- `domain-unbind`、`ip-clear`、`basicauth-off`、`unlock`
- `update`、`repair`、`reset-panel`、`firewall-off`
- `backup list`、`backup panel`、`backup restore-panel <檔案>`
- `snapshot restore <檔案或連結>`、`mcp --stdio`

CLI 可直接讀寫 `/opt/lmcwhm/data/panel.db`，所以救援命令具有完整管理權限，必須限制 root 登入及 sudo 權限。

## 測試及 CI

本機基本驗證：

```bash
make test
cd web && npm run build
for f in deploy/*.sh; do bash -n "$f"; done
```

前端跨裝置回歸（Chromium + WebKit；含 iPhone 14 Pro Max 及 iPad mini 直／橫向；使用 synthetic API，唔連正式 Server）：

```bash
cd web
npx playwright install chromium webkit
npm run build && npm run test:ui
```

安全頁新增獨立「自訂防護規則」：黑白名單之後按次序執行，支援網站／別名範圍、巢狀條件、IP／CIDR 及名單引用、國家／ASN／HTTP 欄位（含 URI／完整網址及指定 Cookie）、正反向運算子、Cloudflare quoted／raw 字串及受限正則、通過／封鎖／僅記錄／指定略過／重新導向、每條封鎖規則獨立指定錯誤頁、觀察模式、到期、草稿預覽及版本還原。自建 IP 名單只作條件引用；現有黑白名單優先語義保留。側欄選單及網站統計彈窗有獨立捲軸；檔案日期與時間分行，備註提示及逐行操作常駐顯示，網站設定手機分頁選單在彈窗內保留左右間距，旋轉時保留分頁及草稿；網站 SSL 欄名保持單行，WordPress 備註以警告圖示開啟。檔案編輯器整個視窗支援明亮／黑暗／跟隨面板；日期入口統一今日／昨日／自訂，監控保留多日範圍。網站監控選定網站後，IP 摘要、最近請求及安全事件均限制於該網站；切換網站或日期會清走舊報表及詳情，過期查詢唔會覆蓋新結果。網站以主域名及 aliases 共用日誌，熱門頁面代表曾被請求嘅路徑，亦可能包括不存在或回傳錯誤嘅網址。網站監控爬蟲、來源及狀態碼可開請求／IP 詳情；監控路徑原始請求亦顯示 IP 狀態，完整 IPv6 與地理資料限制於欄內換行，監控與計劃任務日期／時間固定分行。IP 標籤顯示所屬封鎖／白名單，多個來源以 +N 展開。日誌另設面板終端機分頁。安全頁採分組導航，狀態卡集中總覽；帳戶側欄直接列出主題、語言及維護操作，更新彈窗、長文字詳情同消息盒子適應窄螢幕。手機檔案頁支援單擊開啟、逐項操作選單及多選；搜尋預設以放大鏡收起，點按先展開。網站列表移除分類篩選，網站及 Docker 容器搜尋改為點按圖示先展開；容器狀態篩選採可換行獨立按鈕。計劃任務及備份週期會以文字顯示每日／每週等時間；複雜自訂式保留原 Cron 供核對。上傳同編輯器支援窄螢幕及 safe area。PWA 重新整理保留 Push 訂閱，首次載入後會保存已用到嘅 app assets；離線重開顯示清楚提示，唔會緩存 API 資料。

終端支援最多 12 個本機／遠端 SSH 分頁，切換保持連線，關閉分頁或離開頁面會斷線。SSH 由面板伺服器發起，先驗證面板密碼，再在終端輸入遠端認證及確認新主機指紋；不保存密碼。數量卡加入千位逗號，回應時間按大小自動選擇 ms／s／min／h／d。

GitHub Actions：

- `ci.yml`：Go vet/test、跨裝置 Playwright UX、前端及 Linux build、Ubuntu 22.04/24.04 installer E2E、Ubuntu 24.04 sites/apps Docker E2E。
- `source-check.yml`：按修改及每週檢查 source compile recipes。
- `release.yml`：推送 `v*` tag 後測試、建置 amd64/arm64、產生 SHA256SUMS 並建立 Release。

雲帳戶、真實郵件收發、AI API、通知送達、PWA 安裝及離線包需要各自嘅外部驗收；CI 通過唔代表呢啲第三方服務已實測。

## 發佈

正式發佈只應由維護者喺確認 CI、版本內容及備份後執行：

```bash
git tag vX.Y.Z
git push origin vX.Y.Z
```

一般開發、文件修改及本機測試唔需要落 tag、push 或改版本號。
