# lmcwhm 架構與驗證

本文描述 **`v0.31.0` 實際實作**，唔再將早期構想當成現狀。最後一節先係尚未完成嘅方向。

## 1. 核心決策

- **單機、單面板、root 運維**：唔做 cPanel 多租戶、Reseller、套餐或共享／獨立站點模式。
- **Go 單一 Binary**：REST API、WebSocket、CLI、MCP、背景服務及內嵌 Vue production build 由同一進程提供。
- **HAProxy 作 Edge**：統一處理 80/443、SNI、Host、TLS 終止或直通，再交 Nginx、Varnish 或後端。
- **Docker CLI 管理運行環境**：Web、runtime、資料庫及應用主要以容器執行；面板核心本身由 systemd 管理。
- **SQLite 作面板元數據**：適合單機，WAL、foreign keys、busy timeout、單一 writer connection。
- **UI、REST、CLI、MCP 共用 service 及 Action 層**：高風險操作需要明確權限及審計；快速寫入維持同步，共享配置及重型工作使用持久任务。

## 2. 運行架構

```text
Internet / Cloudflare / Linode Cloud Firewall
                    │
             HAProxy :80 / :443
                    │
       ┌────────────┼──────────────────┐
       │            │                  │
  Nginx / WAF    Varnish          TLS passthrough
       │            │                  │
 PHP / static   back to Nginx      後端自己處理 TLS
 Node / Python / Java / proxy
       │
 Docker runtime、DB、mail、FTP、CrowdSec

 lmcwhm（systemd、Go binary）
 ├─ 內嵌 Vue SPA
 ├─ /api/v1、WebSocket、/mcp/{uuid}、CLI
 ├─ SQLite + migrations
 ├─ Action / durable tasks / cron / monitor / alerts / stats workers
 └─ Docker、HAProxy、Nginx、nftables、systemd integrations
```

面板自己監聽獨立 port，預設使用安全入口；唔係一定要經 443 進入。

## 3. 實際技術選型

| 範圍 | 實作 |
|---|---|
| Go | Go 1.27.3、`go-chi/chi/v5`、Cobra |
| DB | `modernc.org/sqlite`；`internal/store/migrations` 順序執行，冇使用 sqlc／goose |
| Frontend | Vue 3、TypeScript、Vite、Naive UI、Pinia、Vue Router、vue-i18n |
| Editors / terminal | CodeMirror 6、xterm.js；唔係 Monaco |
| Charts / maps | 自製 SVG／CSS 圖表、D3 geo；唔係 uPlot |
| WS / PTY | `coder/websocket`、`creack/pty` |
| Docker | `docker` CLI 及 JSON output；唔係 Docker Engine Go SDK |
| ACME | `go-acme/lego/v4`、HTTP-01、Cloudflare DNS-01、EAB |
| Cloud APIs | 自行使用 Cloudflare／Linode HTTP API |
| Backup cloud | 自行實作 OAuth device flow 及 Drive／OneDrive resumable upload；冇使用 rclone |
| GeoIP | DB-IP Lite country／ASN，可選 city database；唔係 GeoLite2 + ip2region |
| MCP | 自行實作 JSON-RPC、Streamable HTTP 及 stdio unix-socket bridge |
| i18n | 前端 vue-i18n；後端穩定錯誤碼及 CLI 自製翻譯 |
| File sandbox | Go `os.Root`，並處理 symlink、archive traversal 及 zip-slip |

## 4. 目錄與主要模組

```text
cmd/lmcwhm/             process entrypoint、serve、CLI、maintenance
internal/
  server/               HTTP routes、middleware、OpenAPI、MCP、permissions
  store/                SQLite connection 及 append-only SQL migrations
  auth/                 users、sessions、TOTP、sub-user permissions
  site/  webenv/        sites、routing、HAProxy/Nginx/PHP/Varnish generation
  appstore/ database/   app catalog、source build、DB management/tools
  dockermgr/ dockerx/   Docker resources 及 command helpers
  files/ fileshare/     file operations、archives、sharing
  firewall/ protect/    nftables、cloud sync、lists、edge protection
  security/ secevents/  WAF、CrowdSec、traffic/security events、auto-ban
  backup/               local/cloud backup、DB import、snapshot
  cron/ tasks/          scheduled jobs 及 background task execution
  monitor/ sysinfo/     metrics、host detail、dashboard
  ai/ mcp/              read-only AI tools、MCP protocol
  ...                   acme、mail、ftp、wordpress、geoip、audit 等
web/src/                Vue views、components、stores、locales
deploy/                 install、offline bundle、Linux E2E scripts
.github/workflows/      CI、source-check、release
```

## 5. 資料與檔案位置

預設 panel home 係 `/opt/lmcwhm`，開發可用 `LMCWHM_HOME` 隔離。

- `data/panel.db`：面板設定、用戶、網站、任務、安全及應用元數據。
- `data/master.key`：AES-256-GCM 加密本機保存嘅第三方 credentials；權限 `0600`。
- `data/ssl/`：面板證書。
- `apps/`、`web/`、`backup/`、`logs/`、`geoip/`：各類運行資料。
- `recovery/state.json`：watchdog 狀態。Backup recovery key 預設喺 panel home 嘅上一級目錄，唔會打入 panel backup；用戶仍需離線保存。
- 網站預設 `/www/wwwroot/<domain>`，日誌 `/www/wwwlogs/`；新版可由面板設定調整部分根目錄。
- 檔案管理預設 root `/`，可用 `LMCWHM_FILES_ROOT` 收窄。

加密 key 同資料庫放喺同一台機只係保護靜態外洩，唔可以抵抗 root compromise；備份及還原必須同時保護兩者。

## 6. Edge、網站與應用

### Routing

- 每個 hostname 只有一個 site owner；SNI 頁係 `sites` 資料嘅 read model，冇另一份可漂移路由表。
- exact match 優先於 wildcard；較深 wildcard 優先於較淺。
- TLS terminate 由 Edge 使用域名證書；passthrough 將 ClientHello 原封轉交後端。
- HAProxy 同 Nginx 都先寫好並驗證，再決定實際需要更新嘅部分，避免一邊驗證失敗而另一邊已提前套用。純配置操作冇變化唔 reload；現有 map／ACL 優先經 Runtime API 更新，其他改動或 runtime 更新失敗先 master-worker hot reload。`ensureStack` 可能已先寫新配置，所以建站、WAF、更新及修復流程保留強制 reload，唔會因 snapshot 相同而漏套用。
- Nginx 配置有實際變更時改用快速容器重啟並等待 ready，避免 graceful reload 嘅舊 worker 長時間提供舊規則及累積記憶體；冇變更唔重啟，HAProxy 則保留 hot reload。
- Nginx vhost 同樣先驗證再套用；真實 IP、CDN trusted ranges、黑白名單及 protection exemptions 會生成入 Edge 設定。
- Client IP 以即時 TCP peer 判斷信任：Cloudflare 公網 ranges、自訂 CDN ranges，或明確啟用 Cloudflare Tunnel 後嘅 loopback cloudflared。每網站 CDN Header 唔再接受任意來源；面板、REST、MCP、登入鎖定及審計共用同一 Cloudflare／Tunnel resolver，並保留 Peer IP 同 Client IP 嘅分別。
- gRPC 網站需要繞過會阻礙 streaming body 嘅 ModSecurity 處理，唔等於全局關閉 WAF。

### Runtime 與 App Store

- PHP 每版本一個容器，內含共享 Low（ondemand）及 Busy（dynamic）pools。現有網站維持 Busy；新網站預設 Low＋Auto。Auto 每 10 分鐘按 24 小時流量、FPM queue 同 max-children 指標，以持續門檻及 6 小時冷卻判斷，唔會逐請求切換。兩個 pools 已 ready，切換只改 upstream，經 `nginx -t` 同 HUP graceful drain，失敗會還原設定。容量建議按全部已安裝版本共用同一 RAM budget。
- WP-CLI 可作 App Store 工具安裝，掛載網站目錄及唯讀 MySQL socket（`/run/mysqld`），並以常駐容器提供命令；WordPress Toolkit 優先使用，未安裝時先用內置 phar。WP-CLI 下載或個別插件／主題列表失敗只顯示警告，唔再令整個網站設定頁 500；如果 W3 Total Cache `db.php` 等 drop-in 令 WordPress bootstrap fatal，Toolkit 會用 `os.Root` 限制喺網站 `wp-content` 內唯讀掃描插件 PHP 及主題 `style.css` headers，保留名稱同版本列表，將狀態標為未知並停用相關操作，唔會載入網站 PHP 或偽造更新資料。核心完整性檢查只執行 `core verify-checksums`，喺 WordPress 載入前完成，唔會載入 W3 Total Cache 等插件或 `wp-content` drop-in。
- 網站監控頁共用 Nginx access log、CDN 真實 IP、GeoIP／ASN、WAF／防火牆事件及網站撥測。Nginx log format 額外記錄 `$request_time`／`$upstream_response_time`，SQLite 每小時及每日索引保存請求、UV、狀態、頻寬、回應時間、攔截及 Bot 驗證。全站或單站報支援 1／2／7／30 日快捷範圍，以及最近 30 日內指定單日或自訂日期範圍（歷史日期計足全日）、即時 QPS、熱門 URL／IP、國家、Bot 來源及最近請求。熱門 URL 可打開所選時段嘅網站／項目分佈（包括 Docker runtime 類型），再從每個目前 access log 最後 4 MiB 抽出最多 100 筆符合路徑嘅 raw 請求，列出来源 IP、網站、Host、狀態及回應時間；統計涵蓋完整時段，但 raw 明細受 log rotation 及讀取範圍限制。IP 詳情同時用於網站監控及安全事件，顯示 GeoIP／ASN、最近請求同安全事件；子用戶只見獲授權網站。純 TLS passthrough 項目會標記冇 HTTP 指標，唔會產生假 PV／UV。
- Node、Python、Java 項目以獨立容器及 restart policy 運行。Deploy 先複製到新 release、安裝 dependencies，再原子切換 `.lmcwhm/current`；保留三份 releases，可回滾上一版，restart 本身唔再重裝 packages。一般自訂長駐命令則可經 systemd process guardian。
- 資料庫預設只發佈到 loopback；遠端存取要同步防火牆來源限制。
- App Store catalog 內置於 binary，支援容器 image 或 source compile；source recipes 有獨立 GitHub workflow。Source install、重編譯及 patch update 共用 6 小時上限，PHP source install／update 及 extension 設定亦使用同一時限；編譯 jobs 按 CPU 及當時可用 RAM 自動限制，每個 job 預留約 1 GiB，避免細機平行編譯拖垮服務。可選 PHP extensions 包括 GeoIP（只限 7.4）、MaxMind DB、AMQP、geospatial、Solr 及 FFI；`bcmath`、`exif` 等常見模組已內建，唔會重複列出。
- App／DB 設定改動先驗證；更新及還原操作經背景任務記錄。

## 7. 認證、授權與高風險操作

- Browser：HttpOnly + SameSite=Strict session、非 GET CSRF、bcrypt、TOTP、按 IP 登入鎖定。
- PWA Push：iOS/iPadOS 16.4+ 加入主畫面後可用 Web Push。App Push 係 alert channel，裝置訂閱獨立於 login session，logout 唔會撤銷。每個 PWA installation 有穩定 client ID；browser 更換 push endpoint 時沿用原本 device ID，通知渠道唔使重新選擇。Service Worker 以 event ID／通知時間保留 10 分鐘去重記錄，避免同一訊息重複顯示。VAPID private key、endpoint 同裝置 keys 加密保存，可逐部裝置撤銷及測試。VAPID subject 使用 ACME email 或 HTTPS 面板網域，避免 `.local` contact 被 push service 拒絕。通知包含已記錄 event ID，點擊後以 `/alerts?event=<ID>` 開啟詳情；需要登入時會保留 redirect，登入後返回原記錄。
- 告警記錄同時顯示喺告警中心及消息盒子，每筆可開詳情。面板 process 啟動／重啟及 listener rebuild 以 `panel_restart` 寫入歷史，唔會強制發送通知。
- Responsive shell：`Layout.vue` 使用同一個持續掛載嘅 router-view；按 CSS viewport 選擇 Desktop（≥1024px sidebar）、Tablet（768–1023px；iPad mini 等短邊 ≥600px 嘅 touch tablet 在橫向亦保留快捷導航）及 Mobile（<768px drawer）。旋轉、split-screen 或 PWA 視窗 resize 唔會清空未儲存表單。Tablet 快捷導航同主選單共用權限及隱藏設定。Desktop 側欄以獨立 NScrollbar 常駐顯示溢出捲軸，帳戶列固定底部，手機完整選單亦使用受高度限制嘅捲動區，頂欄選單與 Logo 預留焦點外框間距。保留 Naive UI，色彩、間距、焦點及狀態按 Nuxt UI 設計原則統一；新版本唔依賴 Nuxt framework 或 Nuxt UI runtime。
- 安全頁按總覽、網絡、入侵防護及檢查分組；狀態卡只顯示於總覽，預設核心四項及需要注意嘅狀態，可展開全部。詳情側欄支援長文字換行、手機上下標籤及獨立捲動；事件列表提供可鍵盤操作嘅詳情按鈕。消息盒子窄屏採橫向分頁，元件手機 CSS 有獨立範圍，避免影響編輯器。更新確認框有密碼標籤及空值／重複提交保護，進度日誌可捲動，旋轉或切換 breakpoint 唔會關閉。
- 檔案編輯器：新偏好預設跟隨面板；明亮／黑暗／自動設定控制視窗、工具列、目錄樹、篩選輸入、分頁、CodeMirror 及狀態列。編輯器內 Naive UI 使用獨立主題 provider，避免面板深色配編輯器明亮時出現淺色檔名；保留已有 v2 主題選擇。
- 檔案表格：修改日期與時間固定分成兩行，上午／下午屬於時間行；共用表格備註提示與檔案逐行操作常駐顯示，可用鍵盤開啟備註編輯及操作。檔案回應未包含有效目錄與項目時，保留目前分頁並允許重試，避免快速重載把空回應寫入目錄狀態。
- 網站監控範圍：`/sitemonitor/ip?ip=...&domain=...` 會先驗證網站存取權，IP 彙總、原始請求及安全事件共用所選網站；未指定 domain 維持授權網站總覽。IP 摘要使用完整授權範圍彙總，唔再由最多 50 筆最近請求重算。前端報表、即時值及路徑詳情以查詢序號阻擋過期回應，切換範圍時清空舊資料與詳情。
- IP 清單狀態：網站監控、安全流量及攔截記錄的 IP 列表共用來源標籤欄。`GET /security/ip-status?ips=...`（亦有 `/sitemonitor/ip-status` alias）每批最多 64 個 IP，額外要求 security 權限；用索引查詢 IP/CIDR 候選並沿用實際防火牆優先次序，過期記錄不參與判定。封鎖標籤直接列出來源名單；多個名單只顯示首個及 +N，其餘可用 hover、鍵盤焦點或手機點按查看；系統防火牆未啟用時標記「封鎖名單」，不聲稱已攔截。IP 清單判定與 WAF／網站按請求攔截分開顯示。
- 面板終端機日誌：沿用 terminal.open 操作事件，新增認證拒絕、連線結束及啟動失敗事件；斷線後以獨立短時 context 保存結束事件。只記錄用戶、IP、目標及持續時間，唔記錄 shell 輸入輸出。日誌有獨立面板終端機分頁，`/logs/operation?category=terminal` 提供正確分類分頁；SSH 分頁有入口指引。
- 監控詳情：路徑原始請求的 IP 亦納入清單狀態批次查詢，顯示同一套來源／+N 標籤；共用 IpGeo 讓完整 IPv6 及地理標籤在欄內換行，避免蓋到相鄰欄位。DateTime 元件供檔案、監控請求／IP 詳情及計劃任務下次／上次執行與歷史記錄共用，固定日期、時間兩行，上午／下午保留在時間行。HTTP 狀態、爬蟲及來源均可開請求／IP 明細，再進入 IP 詳情。狀態查詢的 `days` 係日期數目，安全總覽的 `day` 係往前日數，與 from/to 自訂範圍分開處理。原始請求每站最多讀最後 4 MiB，可能比彙總數據短；空結果會清楚解釋。來源以 hostname 比對，爬蟲沿用統計分類，保留網站權限範圍，請求按 method／status 分組。
- 日期選擇：安全流量與網站監控共用 DatePeriodPicker，統一今日／昨日／自訂入口；安全保持單日查詢，網站監控保留 2／7／30 日與自訂範圍。PID 欄位預留七位數並保持單行。
- 網站詳情：手機設定分頁的 NSelect 由外層 padding 留間距，避免 100% 寬度再疊加 margin 溢出；選項清單高度上限跟隨可視高度並常顯捲軸，避免短視窗向上展開時越界；窄屏欄列方向跟隨同一個 media-query 狀態，旋轉保留分頁與草稿，卸載時移除監聽。SSL 欄名固定單行，統計彈窗有獨立捲軸及固定標題。WordPress 備註集中於警告圖示點開查看；真正載入失敗顯示錯誤及重試按鈕。共用彈窗內容區使用 Naive UI 實際嘅 `.n-card-content` class 限制高度及捲動。
- PWA：inline 啟動畫面支援 reduced motion；safe-area、標準 viewport、16px 手機輸入字級及約 44px 觸控目標。重新整理只更新 Service Worker，保留 registration 及 Push subscription；首次控制頁面後補存已載入 app assets，API 永不緩存。Login 隨主 bundle 載入，離線重開仍可顯示登入及離線提示。通知／入口重新認證以 sessionStorage 保存安全嘅相對 return path。`sw.js` 使用 `no-cache`，hashed assets 保持 immutable；navigation 遇 5xx 可回到已保存 shell。
- 面板設定集中系統、SSH、告警規則及通知渠道。`SettingsSystem`／`SettingsSSH` 共用原有 Toolbox API；告警中心與面板設定共用 `Alerts.vue`，設定分頁只隱藏歷史。工具箱保留進程、連線、磁碟及清理，舊 system／SSH 連結會轉到面板設定。
- 時區警告按目前 UTC offset 比較，唔會將相同 offset 誤報為不一致；`Etc/GMT` 會額外提示 POSIX 符號係反向，例如 `Etc/GMT+8` 實際係 UTC−8。手機主題、語言及面板維護由頂欄帳戶側欄提供；更新／修復／重啟直接列出，確認框在側欄關閉後開啟，進度跨 breakpoint 保持掛載，消息 badge 會顯示運行中工作及未讀更新失敗；打開告警分頁後，同一次失敗會標記已讀。TaskModal 可縮小到消息盒子，背景工作唔會取消，並可由運行中列表重新開啟即時日誌；手機頂欄亦會顯示目前面板版本。
- 數量統計使用共用 `count` 格式化千位分隔，涵蓋首頁總數及 Docker 資源卡；連接埠、版本、IP、識別碼維持原始格式。
- 計劃任務及備份計劃的執行週期以本地化文字顯示每日／每週／每月與常用間隔，保留原 Cron 於提示及編輯器。小時步進列出當日實際時間，分鐘／秒步進不整除 60 時列出每小時／分鐘的位置；帶 TZ 的任務保留指定時區。不支援準確簡述的複雜表達式標示自訂並顯示原式，不改排程資料或執行邏輯。
- Docker 容器搜尋預設收起成圖示，展開聚焦、收起清除搜尋；狀態篩選使用獨立圓角按鈕，隱藏相連 radio group 分隔線，允許換行並保留選中及鍵盤操作樣式。
- 網站列表工具列移除分類篩選，預設只顯示搜尋圖示；按下展開並聚焦，收起或 Escape 清除篩選及還原所有分類的網站。批次分類操作保留。
- 手機及平板檔案搜尋預設收起成路徑列放大鏡；點按展開並聚焦，收起或 Escape 清除篩選並還原列表。桌面保留常駐搜尋欄；每個檔案分頁有獨立搜尋狀態與控制 ID。
- 回應時間共用毫秒格式化器，按大小選擇 ms／s／min／h／d，顯示一位小數；網站監控、IP 活動及可用性監控沿用同一規則。
- 手機／平板輸入字級由 Input／InternalSelection theme 及原生欄位樣式共同維持至少 16px，涵蓋 small／tiny、篩選選單及編輯器；保留使用者縮放，避免依賴關閉 viewport 縮放限制。
- Popup 關閉按鈕以標題列為定位基準固定右上角，保持 44px 觸控範圍並為長標題留位；卡片、確認框、抽屜及自訂編輯器分別驗證位置同點按行為。
- 圖表手機樣式保持 component scoped，避免座標軸預留空間套用至檔案清單等其他頁面；回歸檢查包含先載入監控圖表，再以 SPA 導航至檔案頁。
- Gates：授權 IP → 綁定域名 → BasicAuth → 安全入口；可自訂未認證回應。安全入口 cookie 使用 HttpOnly + SameSite=Lax，讓 Cloudflare Access 等外部身份提供者完成頂層 GET 跳轉後仍能進入登入頁；cookie 保存 30 日，令 PWA 重開後仍可通過入口。呢個 cookie 只證明已通過入口，唔係登入 session。
- API Token：驗證使用 SHA-256 hash；新 Token 另用面板 master key 以 AES-256-GCM 加密保存，管理員可按需翻查。scope 為 read／operate／admin，可設 expiry、IP allowlist、編輯到期日或即時暫停／恢復。每個 Token 有獨立 UUIDv4 MCP endpoint，URL 與 Token 必須匹配；可限制只用 Kimi／DeepSeek／Claude／ChatGPT（兼容舊 Codex Token），身份來自 MCP clientInfo 及 User-Agent。舊 hash-only Token 不可翻查，只可撤銷後重建。
- WAF 自動封鎖告警：安全事件服務將封鎖原因來源獨立傳遞，WAF 主因使用 `AddWAFBan`；同一資料庫 transaction 先比對有效封鎖 IP／覆蓋 CIDR，再新增記錄，成功後才觸發 `firewall_ban`。手動／MCP／其他 auto-ban、feed／community 同步與既有封鎖續期略過。啟用規則與通知渠道後才發送，不作外部 IP 查詢。
- 子用戶：按模組及可選網站 IDs 授權；未映射嘅新 API route 預設只限管理員。
- 全局 running tasks、task history 及清除歷史只限管理員。隨機 12 字元 task ID 作為 caller 查詢自己背景工作進度嘅 capability，避免列出或讀取他人任務。
- Terminal 開啟前需要再次驗證；主機及容器 terminal 都係高權限功能。
- `/terminal` 可同時保留最多 12 個本機／SSH 分頁；切換只隱藏畫面，保留各自 xterm、PTY WebSocket 及輸出。關閉分頁、離開頁面或重新整理會關閉對應連線。等待 ticket 期間關閉分頁亦不會建立連線；分頁和密碼不寫入瀏覽器儲存。
- 沿用 terminal 權限與面板密碼重驗。`POST /terminal/ticket` 可傳 `ssh: {host,user,port}`，不能混用 container／shell／root；host 接受 DNS、IPv4／IPv6，port 預設 22。短效單次 ticket 綁定登入用戶，WebSocket 維持同源驗證。
- SSH 由面板所在主機的 OpenSSH client 發起，遠端密碼／驗證碼在 PTY 互動輸入。新主機指紋必須確認，已變更的 host key 不自動接受；使用面板服務帳戶的 known_hosts。命令採獨立 argv，略過 SSH config、停用轉發和本機命令，保留 host-key 驗證。服務器未有 ssh 時回報穩定錯誤。審計只保存連線目標、操作者及時間，不保存輸入輸出。
- 可選 `LMCWHM_PRIVILEGED_HELPER=1` 會啟動獨立 root helper subprocess，以 `0600` Unix socket 接受固定 Docker／proxy actions；呢個係 process boundary，唔代表面板已非 root 化，亦唔接受任意 shell。
- MCP AI 助手只提供 read-only tools；operate／admin MCP tools 具有真實系統修改能力，全部需要審計。Tool arguments 會按欄位 redact secrets；`run_shell` 只記錄 command SHA-256，唔記錄原文，shell output 喺串流寫入時已限制為最後 100 KiB。
- MCP 網絡調查：`list_ip_entries`／`/firewall/ips/all` 涵蓋所有名單及來源並完整分頁；`ip_geolocation` 只查本機 DB；`ip_investigation` 分開回傳目前名單命中與歷史事件；`security_events` 只讀已保存事件，不在工具中 collect／auto-ban。`cloud_firewall_rules`／`/firewall/cloud/rules` 讀 Linode 網絡規則或 Cloudflare zone IP Access Rules（含非面板管理規則），只執行上游 GET，Cloudflare 分頁不中途靜默截斷；寫入同步仍只處理自有規則。名單、UA、爬蟲及更新入口見 docs/MCP.md 覆蓋表。
- `list_api_endpoints` / `call_api` 經主 router 覆蓋所有已註冊 JSON REST 路由，按 method、模組及 Token scope 授權。通用調用以乾淨 routing context 執行真實 handler，只略過已驗證 MCP caller 嘅瀏覽器 gate；審計只記錄 method 及移除 query 後嘅 path，唔記錄 body。

<a id="firewall-hardening"></a>

### HTTP 自訂規則

- `internal/customrules`／migration 041 保存獨立規則集及修改前後快照；唔會更改舊專屬規則嘅代碼排序或 WAF 等級。HTTP 次序：現有 IP／UA／URL 黑白名單及既有 site ban → 新自訂規則 → 爬蟲／IDC → 專屬規則 → CC → Nginx WAF／網站。外層 Cloudflare Access、雲端／主機端口規則及網站登入不受通過／略過影響。
- 最多 100 條規則，依陣列次序執行；每條有穩定 ID、修訂號、主域名範圍（包含 aliases）、模式及到期時間。空網站範圍只包含已管理 HTTP 網站，唔會套用未知 Host 或 TLS 透傳。AND／OR／NOT 深度最多 6、節點最多 64；編譯後最多 64 個 OR 分支，超出拒絕而非截斷。
- 條件：可信 resolver 之後的訪客 IP／CIDR、現有 IP 名單、國家／ASN（本機 GeoIP）、Host、原始 Path／Query、URI（path + query）、URI Full（scheme + host + path + query）、Method、UA、指定 Header 及指定名稱 Cookie。URI 保留編碼及參數順序，不含 fragment，唔自動重複 URL decode。完整 URL 的 scheme 來自直連 TLS，或可信 CDN peer 唯一且有效的 X-Forwarded-Proto；歧義／未知 scheme 不匹配，包括否定條件。Cookie 名稱區分大小寫，只接受英數、`_-.~`；提供存在／缺少及值比對，空值視為存在，值比對拒絕同名重複 Cookie 的歧義；含非標準逗號的 Cookie 標頭視為未知，避免代理與應用解析不一致。值條件的否定仍要求欄位已知；缺少 Cookie 應用獨立「缺少」選項。
- 運算子：完全相符／不相符、包含／不包含、開頭／結尾、正則匹配；IP／名單／國家／ASN 使用屬於／不屬於。API 以基本 `op` 加 `negate` 表達直接否定，亦支援 AND／OR／NOT 群組。字串預設區分大小寫，Host 不分大小寫。輸入模式預設 plain，保留原有反斜線；顯式 `value_syntax=cloudflare` 支援 quoted literal（一般字串的 `\"`／`\\`）及 raw literal `r"..."`、`r#"..."#`（最多 255 個 `#`），regex RHS 使用 regex 轉義。參考 [Cloudflare 字串語法](https://developers.cloudflare.com/ruleset-engine/rules-language/values/)，此為值語法相容，唔係完整 Cloudflare expression parser。Regex 由本機 HAProxy PCRE2 執行，先經 Go regexp／結構限制驗證：最多 256 bytes，不接受反向引用、lookaround 及巢狀／含分支的重複；唔宣稱兼容全部 Rust regex。暫不提供 body、HTTP version／HTTPS 條件、洲別、Bot Score 或 Managed Challenge；不適用一般 TCP／UDP 或 TLS passthrough。
- 來源選單按爬蟲／AI 供應商、IDC／雲端公司（ASN）、國家／地區、CDN 及其他名單分組並可搜尋多選；國家顯示本地化名稱及 ISO 代碼，IDC 顯示公司名及 ASN，也可手動輸入 ASN。GeoIP／ASN 未備妥會明示，不宣稱已下載 IP 網段。`country:`／`idc:` 名單引用編譯為獨立 GeoIP／ASN 葉節點，混合來源的 NOT 保留各自 known-data guard，唔會將未知國家視為「非所選國家」。現有名單保留原有用途；`named:` 自建 IP 名單只供規則引用，不寫入全域防火牆名單。既有來源以 ID 引用有效、未到期 membership，支援 IPv4／IPv6／CIDR。缺失／空名單及未知 GeoIP／ASN 有 availability guard，否定條件唔會因此匹配所有人。更新時先清除相關 guard，再更新所有匹配 ACL，最後恢復 guard；失敗保留不可用狀態並沿用 edge 重試，唔宣稱跨 ACL 原子提交。GeoIP 更新會觸發重同步；GeoIP 範圍按資料庫版本快取。
- 新規則預設 observe；逐站 observe 亦會抑制新規則動作。Log 只記錄並繼續；Block、Pass、Redirect 終止後續自訂規則；Skip 只略過選定的 custom／dedicated／crawler／idc／cc／waf。Pass 跳過後續 WAF、CC、爬蟲、IDC、專屬規則，仍交由網站驗證及原有應用處理。非封鎖事件不構成 auto-ban 證據，新 custom source 未加入預設 auto-ban 來源。
- 每條 Block 綁定獨立頁面 ID，透過受信任 Edge 標頭及 Nginx internal location 回應所選狀態；同樣 403 可回不同頁面，不改寫網站的全域 403 mapping。跨代理版本交替期間，未知 redirect 決策回 503，避免落入原站處理。頁面沿用現有頁面庫及預設 fallback；444 無頁面。訪客傳入的決策標頭會被 Edge 清除；內部頁面不可直接讀取。頁面被規則引用時禁止刪除，並有 DB trigger 防止併發刪除。
- HTTP API：GET `/customrules`、POST `/customrules/preview`、PUT `/customrules`、GET `/customrules/history`；security 模組、禁止 site-restricted 使用者讀寫全域規則，read Token 不可寫入。Preview 不寫規則；PUT 必須附版本及伺服器簽發、綁定同一草稿的 `review_token`。舊預覽遇到併發修改回 409；修改預覽內容後不可沿用舊 token。失敗套用會以版本比對還原該次草稿，再排程回復執行層，唔覆蓋較新操作；既有雙代理驗證及設定檔 rollback 保留。未安裝 Web 時回 `saved=true, applied=false`。
- 命中以 `cr=` 欄位記錄規則 ID／修訂／實際動作，保留同一請求的多個非終止命中；不記錄 Header 條件值。沿用背景事件收集、每日 200,000 筆上限及 30 日保留，單批 custom 展開亦有相同記憶體數量上限；GET 統計不 collect 或觸發 auto-ban。規則頁提供目前保留命中、事件連結、拖動／按鈕排序、草稿預覽、獨立頁面 sandbox 預覽及還原到草稿。
- 驗證：Go 單元／API／權限測試、Playwright 假資料流程；`LMCWHM_TEST_HAPROXY=/path/to/haproxy LMCWHM_TEST_NGINX=/path/to/nginx go test ./internal/webenv -run TestCustomRulesProxyIntegration -count=1` 可在隔離開發環境執行原生 loopback 代理測試，未提供 binary 時明確 skip。不得用線上服務執行此測試。

### 防火牆加固：決策證據、來源及套用

- 對外回應與內部決策分開：保留現有 BlockStatuses、403、自訂狀態碼與自訂錯誤頁；444 仍然直接關閉連線，沒有頁面。WAF audit 的 HTTP status 不再證明攔截，需 engine Enabled/On 配合 CRS 949110／949111／959100／959101 blocking-evaluation 記錄。DetectionOnly、只有應用 403、已由 edge 拒絕或未知舊格式不算 WAF 封鎖。自訂 ModSecurity deny 規則未有上述證據時仍只列為偵測，不憑狀態碼推測。CRS 規則若被自行改寫，需要另行核對。
- Migration 035 加 `sec_events.ban_eligible`，歷史記錄預設 0，不刪除、不追認為 auto-ban 證據；新事件需 blocked/limited、有規則原因且非 IP 名單拒絕，才參與 auto-ban。已有有效相同 IP 或覆蓋 CIDR 的 auto-ban 不重寫來源、不延長／縮短期限。事件與日誌游標在同一 DB transaction 寫入；失敗不推進游標亦不觸發本批 auto-ban，重讀不會重複成功寫入的批次。每天 200,000 筆及初次讀取尾端 16 MiB 的原有上限仍保留。
- Migration 036 將 `fw_ips` 唯一鍵改為 `(ip,list,source)`，保留舊 ID／來源／期限。各 feed、CrowdSec、manual 可同時存在；刪除 ID 只刪該來源，「保留」新增 manual membership。按地址的明確 unban 仍刪除該地址所有來源。已被舊版本覆蓋的來源無法從 DB 猜回，需後續正常 feed refresh 補回。回退舊 binary 必須配合升級前 DB 備份，不能直接使用新 schema。
- 生成 nftables／edge 名單時合併相同地址，採最長期限（永久優先）；查詢仍保留各來源。手動 IP allow 永遠優先於所有 IP block，包含較細 CIDR；trust 只豁免 automatic IP block。HTTP 手動 UA allow 優先於 IP block，仍須經登入、Token、面板綁定等存取驗證。主機 input 的 TCP 80／443／目前面板 port 將 IP-list 拒絕留到應用層，端口規則及 default policy 保留；forward chain 不獲此例外，避免將任意轉發服務視為受管理 HTTP。TLS passthrough、SSH、UDP 等只能按 socket peer 判斷，無法讀取 UA 或還原加密 HTTP 內嘅訪客 IP，不能宣稱已覆蓋其應用層身份。
- Migration 039 將所有仍有效 scoped exemptions 合併到 manual IP allow：永久優先，否則保留最長到期時間；既有 manual 備註不覆蓋，原始 scope／備註／期限另保存到 `fw_exemptions_legacy`。過期豁免不復活。此升級會將原本只豁免單層嘅地址擴展為全域手動白名單，包含主機端口與 WAF；升級前必須審閱名單並備份 DB。UI 移除獨立 scope editor；舊 POST `/firewall/exemptions` 回 410，改用 `/firewall/ips`。回退必須搭配升級前 DB 備份。既有封鎖記錄不刪除，命中白名單時不執行；刪除白名單後仍有效嘅黑名單可重新生效。
- nftables 失敗傳回錯誤、保留 DB 期望狀態、每分鐘重試；完整套用及單 IP 快速更新互斥。HAProxy 每次從完整期望名單建立暫存 ACL／map，全部項目獲確認後才另行 commit；不以 delta 填入空版本，避免遺失未修改項目。完整 Web apply 與動態名單寫入互斥；失敗不 commit 部分名單，30 秒後從最新 DB 重試。這是每份 ACL 的原子更新，並非 nftables、各 ACL 及雲端之間的跨系統 transaction；告警不代表所有外層都已驗證生效。
- 對外進入 Docker `docker0`／`br-*` bridge 的 DNAT 新連線按 original destination port 套用端口規則與 default policy；容器 egress、bridge 內部流量及其他 routed traffic 沿用原行為。自訂 bridge 名稱、macvlan、host networking、非 Docker DNAT 需要另行核對其實際路徑。已有連線維持 established/related 行為。
- CC key 為 visitor IP + normalized Host，避免不同網站共用一個 IP 計數。假爬蟲只比對其供應商 feed；一般 trust 或另一爬蟲 feed 不構成身份證明，混合 all_ai feed 也不能證明供應商。缺少／過期 provider 資料回到 unverified，不直接判 fake。更新 provider ACL 時先暫停該身份檢查，避免部分更新誤封所有請求；一般 IP 封鎖仍獨立運作。
- 逐網站 auto-ban：`scope=site|global`、`mode=observe|enforce` 及 `sites[canonicalDomain]` 覆寫門檻／窗口／期限／來源／模式。新設定預設關閉、site + observe；舊設定缺少欄位時保留 global + enforce。site 模式不跨網站累加，aliases 及 wildcard 以最具體網站歸屬解析；正式封鎖只寫 `IP|canonicalSite` HAProxy map，不寫 nftables 或雲端。觀察只記錄決策；HTTP/WAF 純偵測事件不會升級為封鎖證據，CC 觀察亦然。
- `fw_auto_decisions` 保留每個 IP／網站／scope／mode 最新決策，到期後留存 30 日；API 每頁 50 筆供審查，不代表永久完整歷史。到期及取消會重新同步 edge；site WAF 首次封鎖同樣檢查其他有效黑名單（含 CIDR）後發告警，訊息標明網站範圍及 desired policy。告警不證明每個執行層已套用。
- 網站防護可逐站設 Observe：edge 將 HTTP 防護命中改記 detect，WAF 使用 DetectionOnly；明確 IP block、既有 auto-ban、網站自訂 Nginx IP／UA 限制照常執行。Enforce 沿用現有狀態碼及自訂頁面。UI 儲存前呼叫 preview 顯示前後差異；preview 本身不寫策略資料、不套用設定。預覽版本雜湊於寫入 transaction 再核對，其他操作已改動同一網站時回 409 `protect.changed`，不覆蓋新設定。新 UI／MCP 必須先預覽再附版本。舊直接 HTTP API 暫容許無版本寫入，回 Warning 並審計 `protect.legacy_unversioned`；提供 `X-Lmcwhm-Policy-Version: required` 可強制版本。
- Migration 040 保存每次成功網站設定寫入嘅 before/after 到 `protect_history`，每頁 50 筆。UI 從指定歷史改動取回 before，再走 preview／版本比對／一般 PUT，僅改該批網站；還原本身亦留新版本。舊無預覽 rollback endpoint 回 410。這不還原 IP、雲端規則或其他網站；實際 Web apply 成敗另看 task。
- `fw_decision_history` 追加建立、重複命中、更新、到期、撤銷及執行器錯誤，保留 90 日；刪除目前決策不抹除歷史。手動名單修改亦留存，套用失敗會記錄層次。所有內部決策與對外回應碼分開。
- HAProxy 覆寫 `X-Lmcwhm-Request-ID`，Nginx access 與 WAF audit 共用同一 ID，事件 API／MCP 可用 request_id 關聯；舊日誌無此欄位仍可讀。內部 GET `/healthz`、loopback、host `127.0.0.1:8080`、200、未封鎖、無 Edge ID 且只命中 CRS 920350，分類 infrastructure。其他命中保留 security；此分類不關閉或豁免任何 WAF 規則。預設安全事件過濾掉 infrastructure，可選 all 查看。
- 面板登入新增 `login_scope=account_ip|ip`。新安裝預設帳戶 + IP 門檻 5 次，另以同 IP 總上限 50 次限制跨帳戶嘗試；舊設定保留每 IP 行為。UI 可調整兩層閾值。相同 IP 並發驗證先序列化再計數，reason=locked/challenge 不加入下次鎖定窗口；總上限仍可能影響大型共用 NAT，需按實際使用量調整。
- Cloud sync 同一 service 內串行。Cloudflare 使用兩條自有 custom rules：前置 IP／UA allow skip，以及明確排除白名單嘅 IP block；非自有規則不刪除。自有舊 IP Access rules 只喺替代條件規則讀回成功後移除。regex 需相應方案，expression 超過 4096 bytes 或 API 權限不足會報錯，唔會截斷。Cloudflare 其他 IP Access、Bot Fight Mode、Access 等較前層控制可能仍攔截，唔會停用以迎合白名單。Cloudflare 自己回應 block 頁；來源站自選狀態／自訂頁仍保留。
- Linode 管理規則保留非自有規則，管理 TCP IP block 排除已聲明 HTTP 入口，交來源站判斷 UA；不額外開放端口，既有端口限制及非自有規則仍適用，其餘由 IP allow／block（TCP、UDP）處理；ICMP 等沿用該雲端既有規則，不宣稱全協議覆蓋。地址或 rule 容量超限拒絕整次套用，不截斷。啟用雲端時會同步所有 active manual（包括 UI、MCP 及臨時項目），自動 feeds／CrowdSec／site auto-ban 留在本機。臨時項目到期由每分鐘工作清理並同步；主機離線或雲端失敗時舊雲端項目可能超期留存，狀態需核對，不能保證雲端原生 TTL。
- 啟動後及每五分鐘只讀核對本機／edge 及 enabled cloud targets；按 Cloudflare zone／Linode firewall 回報 desired/actual hash、核對時間及錯誤。完成寫入亦再 GET 核對；任一目標失敗都不能 aggregate verified。名單變更時按既有背景同步流程寫入及有限重試，定期核對不會自動覆寫外部修改。讀取超出安全分頁上限明確報錯。尚未啟用或缺少目標／權限不能當成成功。
- `GET /firewall/policy` 提供分頁決策、kernel／edge／cloud 目標與已確認版本及逐雲端結果。unknown／pending／applied／error／inactive 不混為一談；舊 acknowledgement 不會掩蓋新 pending。kernel／edge apply 狀態依最近套用回應，另有 checks：kernel 以成功套用後 JSON snapshot 核對規則及固定 sets（排除 counters／handles／自動到期 sets）；edge 透過 runtime show acl／show map 核對 IP ACL 與 site bans。沒有可用 baseline 回 unknown，無 runtime 回 inactive；不宣稱已驗證網站其他規則／WAF engine。cloud 依 API 讀回；均不是端到端 packet-path 證明。網站設定 apply 仍看 task。`GET /settings/firewall-migration` 只預覽舊登入 IP scope 與 auto-ban global/enforce；管理員選擇後 POST 附版本，原子改為 account_ip、site/observe，保留其他設定、site overrides 及已有封鎖。
- 真實 IP：panel 登入、Token source restriction、MCP caller、審計及 HTTP 名單共用 resolver；來源站網站在 HAProxy 先解析再供 Nginx/WAF／日誌／CC／auto-ban 使用。Cloudflare published／已設定 ranges 或已啟用本機 Tunnel 只讀唯一有效 CF-Connecting-IP；其他可信代理按明確 header 設定，XFF 由右至左跳過可信代理，最多 10 hops，首個非可信地址為訪客。直連忽略轉發標頭；代理缺失或歧義地址回 503，不以代理代替訪客。無轉發資料嘅 loopback 健康／CLI 請求視為本機。網站自訂 headers 只適用自訂可信代理，不覆蓋已確認 Cloudflare 身份。保留 peer/client/source/known 診斷；MCP `call_api` 是 synthetic request，顯示已驗證原始 caller 而非新 socket。VPN／NAT 出口是可觀測地址，無法推算背後個人／裝置。
- 測試涵蓋逐站隔離、觀察不封鎖、NAT 登入、並發門檻、版本衝突、回復設定、桌面／手機預覽流程、舊資料庫遷移、多來源刪除／刷新、巢狀 CIDR、失敗重試、回應碼／頁面保留及 fake-spider 身份邊界。本機 Go 測試／config 字串檢查不能替代隔離 Linux 上的真實 nftables、HAProxy、Docker packet-path E2E；部署前需通過相關 CI，並獨立確認線上套用。

上游語義依據：[CRS inbound blocking rules](https://github.com/coreruleset/coreruleset/blob/v4.20.0/rules/REQUEST-949-BLOCKING-EVALUATION.conf)、[CRS outbound blocking rules](https://github.com/coreruleset/coreruleset/blob/v4.20.0/rules/RESPONSE-959-BLOCKING-EVALUATION.conf)、[HAProxy ACL transaction](https://www.haproxy.com/documentation/haproxy-runtime-api/reference/commit-acl/)、[Cloudflare IP Access actions](https://developers.cloudflare.com/waf/tools/ip-access-rules/actions/)。

## 8. 背景服務與一致性

- 所有非 GET REST 請求先經 `actionMiddleware`，專用 MCP mutation 及 cron 亦使用同一 `tasks.Action` metadata；快速操作保持同步且不改變回應。現有 `Start`、`StartLong`、`RunSync` 工作統一經 Action 執行，共享 resource 有獨立鎖，重型工作保留全局序列化或較長 timeout。
- Task 支援 queued／running／success／failed／cancelled，排隊時間亦計入 timeout；可取消，log 定期 checkpoint，owner/module 一併保存。面板重啟時，queued／running 工作標記 interrupted／failed，唔會自動重跑非冪等操作。`PersistResult` 操作可用 idempotency key 讀回已完成結果；共享 web apply 繼續使用 coalescing。
- 同一 idempotency key 喺 queued／running 時唔會重複開 task；resource 同 exclusive locks 支援 context cancellation。
- 網站防護、CDN 設定、專屬規則及黑白名單維持「回應時已套用」嘅同步 API 合約，底層共用 task 完成後先回應，並只額外加入 `task_id`；對應 Vue 元件共用 TaskModal 並防止重複提交。Vue 仍嵌入單一 binary，呢個版本冇強行改變部署或特權邊界。
- Cron 支援秒級 schedule、timeout、避免重疊、輸出及告警；SSL renew、security scan、app update check 等係內建 jobs。公共 IP 名單部分來源失敗時保留各來源舊 entries、更新其餘名單並記錄警告，只有全部已選來源失敗先將 cron 標記為 failed 及觸發通知。
- Monitor、probe、site stats、security events、CrowdSec、GeoIP refresh、mail certificate sync 各自以 goroutine 運行。`/healthz` 唔經瀏覽器 gates，只回報 DB 與 apps／web／cron 嘅 ready／not_ready；啟動未完成或失敗回 503，唔暴露內部錯誤內容。
- Container recovery 同 `service_down` 只處理 App Store 仍有安裝記錄嘅 App 容器，核心 Web／PHP 容器則按實際部署狀態處理；已 uninstall 嘅殘留 App 容器唔會觸發 restart 或通知。Recovery 事件只由 recovery 自己 resolve，定期服務掃描唔會將佢哋誤報為「Service removed」。PHP readiness 會先檢查 Busy pool，失敗時再檢查 Low pool，兼容未升級雙 pool 設定嘅舊 PHP 容器；兩個 pools 都唔可用先會進入 recovery。
- Watchdog 覆蓋 MariaDB、PHP、Varnish、Redis、PostgreSQL、MongoDB、HAProxy 同 Nginx；readiness 包括引擎指令或 published-port 連線。Failure、cooldown、attempts 同 recovering 狀態持久化，重啟唔會重設限制；獨家工作及 Docker resource lock 進行時唔介入，達上限只告警，唔 reboot 全機。
- SQLite 保持單 writer；另有最多 4 個 connections 嘅 WAL query-only read pool，先用於高讀取查詢。Migration 逐個 transaction 執行，新 migration 只應追加，唔應修改已發佈版本。

## 9. 備份、快照與更新

- 網站及目錄使用 safe archive 處理；資料庫使用引擎工具 dump／restore。
- Panel backup 以 SQLite `VACUUM INTO` 建立一致快照。
- 新 archive 喺寫入時同步計算 SHA256，並附獨立 `.manifest.json` 記錄格式、panel 版本、目標、大小、建立時間及 checksum。本地 copy 會再驗 hash；雲端 archive 會 download readback 驗證後先上傳 manifest。還原前會先讀到臨時檔並驗證，失敗唔會開始改動目標；舊備份冇 checksum 時保持兼容。
- 可選備份加密使用分段 AES-256-GCM、每份隨機 nonce prefix 同獨立 recovery key；key 檔位於 panel home 以外，唔會打入 panel backup。Manifest 同時保存明文及密文 checksum。停用只影響新備份，舊 key 保留作還原。
- 還原演練會喺臨時目錄解包網站／path／volume，檢查 panel／snapshot SQLite integrity，或喺臨時資料庫真正 import 後刪除。每次演練保存結果；`LMCWHM_BACKUP_WORKER=1` 可先用同一 binary 嘅固定 worker subprocess 驗證本地 archive。
- Drive／OneDrive 採用 device OAuth、分塊及續傳；token 加密保存。
- Snapshot 包含面板 home、App 數據及網站；複製 App 數據時短暫 pause 容器，還原後重建 web stack。
- Installer 以 `flock` 防止並發更新，先下載新 binary，官方 Release 必須取得並通過 SHA256SUMS，再備份資料、停止服務、替換、migration 及 `/healthz` 健康檢查。健康檢查最多等待 **10 分鐘**，每 30 秒顯示進度，避免大型 App／Web stack 重建超過 2 分鐘就被誤判失敗。Docker 不健康時預設 fail-closed，只有 `--repair-docker` 才允許 restart／reinstall。容器設定改變而需要重建時，會等待舊 container 釋放 port（最多 10 秒），避免 Varnish 等服務因重建競態誤報 `web.port_busy`。更新失敗會以 signature 去重寫入消息盒子告警，並顯示未讀紅色 badge。
- Rollback 預設還原 binary；`--with-data` 會同時還原舊資料，屬高風險操作。Installer 自動 rollback 後會再驗證舊版本健康狀態。

## 10. 測試與交付

### 本機

```bash
go vet ./...
go test ./...
cd web && npm run build
for f in deploy/*.sh; do bash -n "$f"; done
```

### GitHub Actions

- 每次 push／PR：Go、前端、Linux build。
- Ubuntu 22.04／24.04：fresh install、upgrade、reset-panel、rollback。
- Ubuntu 24.04：真 Docker websites、SNI、PHP、ACME/Pebble、apps、DB、files、firewall、WAF、CrowdSec 等 E2E。Apps runner 使用公開 `mirror.gcr.io` registry mirror，減少 Docker Hub unauthenticated rate limit；image tags 及測試範圍不變。
- Source-check：按相關修改及每週跑官方 images／source configure matrix。
- Tag release：測試、跨平台 build、checksums、GitHub OIDC cosign keyless 以 new bundle format 簽署 `SHA256SUMS`，發佈 binary、checksums、Sigstore bundle 及 installer。

E2E scripts 會安裝套件、操作 Docker、nftables 及 systemd，只可以在拋棄式 Ubuntu runner／VM 執行，**唔可以在使用中的 Server 執行**。

### 第三方驗收邊界

單元測試及 CI 唔代表以下項目已完成真實帳戶驗收：

- Google Drive／OneDrive、真實 Cloudflare／Linode 生產帳戶。
- Claude／OpenRouter API、Email／Telegram／Slack 等實際送達。
- docker-mailserver 實際收發、ClamAV、離線安裝包及 beta channel。PWA 已做 iPhone／iPad viewport 同 mock Web Push 測試，但真實 iOS 裝置安裝及 Apple Push 送達仍需實機驗收。
- 前端新增 Playwright suite，以 synthetic API 覆蓋全部主要路由嘅 desktop、tablet、mobile、small PWA viewport、登入、多選／改名／上傳／編輯、resize 保留狀態及 Service Worker 離線重開。CI 及 Release 都要通過；呢啲測試唔代表真實 iOS keyboard、安裝或 Apple Push 已完成實機驗收。

## 11. 效能與資源管理

- GeoIP lookup 使用 **10,000 條上限、24 小時 TTL** 嘅並發 cache；達到上限時逐出任意一條，避免長期掃描令記憶體無限增長。資料庫 reload 會清空舊 cache。
- Dashboard 嘅 hostname、OS、kernel、CPU model／core count 使用 5 分鐘快取；uptime 及動態指標仍逐次更新。Process list 先按 CPU／RSS 選取前列，再只讀取呢啲 process 嘅 user 同 command line，減少 syscall 同 allocation。
- 網站日誌 SQLite 小時及 key 寫入使用 transaction 內 prepared statements；原始 cursor、rotation 同功能行為保持不變。Race detector 覆蓋全部 Go packages。

## 12. 尚未完成／後續方向

- 多 Web Server（OpenResty、Apache、OpenLiteSpeed）。
- 多機 Agent、集中節點管理及寶塔／aaPanel 遷移工具。
- WordPress clone／staging、國家訪問限制等早期藍圖功能。
- 更完整嘅前端自動化測試、真實第三方服務驗收及災難還原演練。
- 任務模型可進一步保存 owner／module，取代單靠隨機 task ID capability 嘅查詢方式。

早期設計中嘅完整 Runtime API 路由管理、rclone、Monaco、uPlot、sqlc／goose、官方 MCP SDK、Git/HTTP App Store repository、插件 gRPC 及事件總線，唔係目前實作，不應再當成已完成架構。

- 網站暫停：Migration 038 保存每站 `stop_allow_ips` 與 `stop_html`。`stop_mode` 支援 `404`／`page`／`custom`；最多 256 個 IPv4／IPv6／CIDR，拒絕 /0，HTML 上限 64 KiB。Nginx geo 以可信 edge 已正規化的 `$remote_addr` 比對，只略過暫停 gate，WAF、名單及網站存取限制照常套用；有例外時保留正常 PHP／靜態／代理／gRPC 路由，停用 Varnish 並回應 private/no-store。專屬 HTML 分檔且 SSI 關閉，既有共用錯誤頁仍可選用。綁定域名與內容站均暫停時採兩者例外交集；有例外的 runtime 須保持運行。TLS passthrough 不接受此 HTTP 層功能。網站設定可獨立編輯暫停設定；批次暫停可明確取代例外清單，省略欄位則保留。

- Edge 完成可信代理真實 IP 解析後，以單一解析地址覆寫 `X-Forwarded-For`，不再將訪客原始 chain 追加 loopback 轉交 Nginx，避免 Nginx recursive real-IP 讀回偽造地址。暫停例外 CI 同時涵蓋偽造 header 拒絕、可信代理 IP 放行及例外仍受網站 IP 規則限制。

真實 IP 定義參考：[aaPanel WAF](https://www.aapanel.com/docs/Function/WAF.html)、[寶塔網站防護](https://docs.bt.cn/user-guide/waf/site-protection/)、[Nginx trusted proxy／recursive](https://nginx.org/en/docs/http/ngx_http_realip_module.html)。本專案採可信來源校驗，唔會無條件採用 XFF 首項。
