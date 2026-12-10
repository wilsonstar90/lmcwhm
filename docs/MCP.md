# MCP：用 Kimi、DeepSeek、Claude、ChatGPT 管理 lmcwhm

lmcwhm 內建 MCP server，支援 **Streamable HTTP** 及 **SSH stdio**。常用功能有專用工具；`list_api_endpoints` + `call_api` 亦會暴露面板實際註冊的 REST 路由，因此網站、SSL、App Store、資料庫、Docker、檔案、Cron、安全、備份、撥測、WordPress、郵件、面板設定等都可由 AI 操作。

## 1. 準備連線

在面板「AI 助手 → MCP」建立 Token：

| Scope | 權限 |
|---|---|
| `read` | 唯讀工具及非管理路由的 GET |
| `operate` | 加上一般網站、Docker、資料庫、安全、備份等操作；不可修改面板管理設定 |
| `admin` | 全部功能，包括面板管理及 root shell |

可按需要設定來源 IP、到期日及指定 AI Agent（任何 Agent、Kimi、DeepSeek、Claude 或 ChatGPT）。經 Cloudflare Tunnel 使用時，在「防火牆 → CDN 真實 IP」開啟 Tunnel，Token 來源 IP 就會按真實 Client IP 判斷。每個 Token 都有獨立 UUIDv4，HTTP URL 格式是 `https://對外面板網址/mcp/<uuid>`；URL 同 Token 必須屬於同一組，錯誤組合、不完整路徑及舊 `/mcp` 入口一律回應 404。介面以目前面板主機產生標準 HTTPS（443）網址，移除面板端口；正式入口為 `https://lmcwhm.lmc.ltd/mcp/{uuid}`。反向代理／Tunnel 必須將 `/mcp/` 轉發至面板。**不要**加安全入口 `/console`。建議使用有效 TLS 憑證；若客戶端不接受自簽憑證，請改用 SSH stdio，不要關閉憑證驗證。

介面「AI 助手 → MCP」的每個 Token 都有「Token / Prompt」管理視窗：管理員可翻查完整 Token，並複製按 Token scope 及 Agent 產生的連線 Prompt；Prompt 會直接列出實際 MCP URL 同 API Token。新 Token 以面板 master key 加密保存；舊 hash-only Token 無法翻查，需要撤銷後重建。Token 可編輯 Agent、到期日、即時暫停／恢復或撤銷。

指定 Agent 的 Token 只顯示及鎖定該 Agent 的連線 Prompt；任何 Agent 的 Token 可選擇 Kimi、DeepSeek、Claude、ChatGPT。新 Token 使用 `chatgpt` 值；舊 `codex` Token 保留 Codex (legacy) 設定，不自動改名或放寬。Token 名稱只是標籤，不決定 Agent 限制。ChatGPT 桌面版共用 Codex host，`chatgpt` 限制接受 ChatGPT 或 Codex client identity。這個檢查依賴自報 clientInfo／User-Agent，不能當作已驗證的身分。

Prompt 會提供 Cloudflare 排查指引（僅適用於使用 Cloudflare 的部署）：遇到 403 應檢查 WAF、Bot Fight Mode、Cloudflare Access 及來源 IP 限制；遇到 520／522／524 應檢查 origin、面板端口及 proxy timeout。長時間操作應使用背景 task，不用關閉 TLS 或安全規則。

lmcwhm 會對缺失／錯誤 Bearer Token、UUID 不匹配、到期／暫停或來源 IP 不符回傳 404，不能單憑 404 判定路由不存在。Agent 不符則回傳 JSON-RPC `AI agent is not allowed for this token`。對外 MCP URL 不附 `:8443`，統一使用 HTTPS 443；Cloudflare Access 不支援 URL 帶端口。未取得失敗請求的錯誤與記錄前，不能確定是哪一層造成連線失敗。

把 Token 放進啟動實際客戶端／host process 前的環境，不要提交到 Git；在其他 terminal export 不會更新已啟動的桌面程式：

```bash
export LMCWHM_TOKEN='lmc_...'
```

## 2. Kimi Code

編輯 `~/.kimi-code/mcp.json`，或在專案使用 `.kimi-code/mcp.json`：

```json
{
  "mcpServers": {
    "lmcwhm": {
      "url": "https://server.example.com/mcp/93ee7937-ba25-4a48-8ec9-3e92edf6534f",
      "bearerTokenEnvVar": "LMCWHM_TOKEN",
      "toolTimeoutMs": 900000
    }
  }
}
```

SSH stdio（不需 API Token，但 SSH root 身份等同 `admin`）：

```json
{
  "mcpServers": {
    "lmcwhm": {
      "command": "ssh",
      "args": ["root@server.example.com", "lmcwhm", "mcp", "--stdio"]
    }
  }
}
```

新增設定後開新 session，再用 `/mcp` 檢查連線。

## 3. Claude Code

將以下 entry 合併至專案 `.mcp.json`，保留其他伺服器。保留字面值 `${LMCWHM_TOKEN}`，由 Claude Code 啟動時展開，避免 shell 展開後把完整 secret 保存到設定：

```json
{
  "mcpServers": {
    "lmcwhm": {
      "type": "http",
      "url": "https://server.example.com/mcp/93ee7937-ba25-4a48-8ec9-3e92edf6534f",
      "headers": { "Authorization": "Bearer ${LMCWHM_TOKEN}" }
    }
  }
}
```

這是 Claude Code 設定，不適用於 Claude 網頁版或 Desktop。

或經 SSH，不在 Claude 設定保存 Token：

```bash
claude mcp add lmcwhm -- ssh root@server.example.com lmcwhm mcp --stdio
```

用 `claude mcp list` 檢查連線。

## 4. ChatGPT 桌面版（與 Codex CLI／IDE 共用設定）

在 Settings → MCP servers 新增 Streamable HTTP 伺服器，或編輯 `~/.codex/config.toml`：

```toml
[mcp_servers.lmcwhm]
url = "https://server.example.com/mcp/93ee7937-ba25-4a48-8ec9-3e92edf6534f"
bearer_token_env_var = "LMCWHM_TOKEN"
tool_timeout_sec = 900
default_tools_approval_mode = "writes"
```

SSH stdio：

```toml
[mcp_servers.lmcwhm]
command = "ssh"
args = ["root@server.example.com", "lmcwhm", "mcp", "--stdio"]
tool_timeout_sec = 900
default_tools_approval_mode = "writes"
```

重新載入 MCP 連線後，用 ChatGPT 桌面版 `/mcp` 或 `codex mcp list` 檢查。ChatGPT 網頁／hosted chats 使用插件，不讀取本機 `config.toml` 或環境變數。現有 lmcwhm 使用靜態 Bearer Token，沒有 OAuth discovery／登入流程；網頁插件需要兼容的認證整合，不能選 OAuth／免認證後直接貼 Token 代替，也不能將 Token 放進 URL。

## 5. DeepSeek

DeepSeek 是模型供應商，MCP 設定取決於實際 host application。先確認客戶端支援 Streamable HTTP，再使用面板提供嘅完整 UUID URL，並以 `Authorization: Bearer $LMCWHM_TOKEN` 驗證。介面嘅 DeepSeek 連線 Prompt 已包含實際 URL 同 Token；不可假設其他 host 支援 Kimi 的 `bearerTokenEnvVar`。DeepSeek-only Token 要求 host 自報 DeepSeek 身份；不要偽裝身份繞過限制。

## 6. 工具用法

優先使用語意明確的專用工具，例如 `server_overview`、`list_sites`、`issue_certificate`、`container_action`、`ban_ip`、`run_backup`。背景工作會回傳 `task_id`，再用 `get_task` 查進度。

找不到專用工具時：

1. 用 `list_api_endpoints` 搜尋，例如 `{"module":"database"}` 或 `{"search":"mail"}`。
2. 把路由中的 `{id}`、`{domain}` 等換成實際值。
3. 用 `call_api` 調用；`path` 可寫 `/sites` 或 `/api/v1/sites`。

```json
{"path": "/system/summary"}
```

```json
{"path": "/logs/site", "query": {"domain": "example.com", "kind": "error", "lines": "200"}}
```

```json
{"method": "POST", "path": "/cron/12/run", "body": {}}
```

回應包含 HTTP `status`、`ok` 及 JSON `body`。API 錯誤會保留原狀態碼及穩定錯誤碼。每次工具調用都寫入操作日誌；`call_api` 只記錄 method 和移除 query 後的 path，不記錄可能含密碼的 body。其他工具會按欄位 redact secrets；`run_shell` 只記錄 command SHA-256，不記錄原文。

## 7. 安全及限制

- 先以 `read` Token 驗證連線，只給自動化流程所需的最小 scope。
- `operate`、`admin`、`call_api` 的非 GET 調用及 `run_shell` 可改變真實 Server；保持客戶端的人工審批。Shell stdout／stderr 只保留最後 100 KiB，避免大量輸出耗盡面板記憶體。
- MCP 每次調用使用現有 handler 的輸入驗證、業務邏輯及模組權限，不是繞過 API 的 shell 模擬。
- `call_api` 適合 JSON API。大型下載會截斷；binary 下載及互動 Web Terminal／WebSocket 應使用面板、CLI 或 SSH。
- 撤銷外洩 Token 可在面板刪除並重新建立；stdio 的安全性取決於 SSH 帳號及 sudo/root 權限。

客戶端官方說明：[Kimi Code MCP](https://www.kimi.com/code/docs/en/kimi-code-cli/customization/mcp.html)、[Claude Code MCP](https://docs.anthropic.com/en/docs/claude-code/mcp)、[ChatGPT／Codex MCP](https://learn.chatgpt.com/docs/extend/mcp)、[ChatGPT 插件認證](https://developers.openai.com/plugins/build/auth)、[Cloudflare 端口](https://developers.cloudflare.com/fundamentals/reference/network-ports/)。

## 防火牆、IP 名單與事件覆蓋

MCP 專用唯讀入口與既有 JSON API 共用資料與權限；未有專用寫入工具的功能用 `list_api_endpoints` 發現，再經 `call_api` 調用。讀取需要 `read`；新增、修改、刪除、刷新、同步需要 `operate` 或 `admin`，執行前說明影響並取得確認。

| 功能 | 專用讀取工具／API | 修改／更新入口 |
|---|---|---|
| 本機防火牆、端口及生效規則 | `firewall_status`；`GET /firewall` 包含 live ruleset | `PUT /firewall`、`POST /firewall/rules`、`PUT /firewall/rules/{id}`、`POST /firewall/rules/{id}/delete`；有 confirm 回應時沿用確認窗口 |
| 所有 IP 名單 | `list_ip_entries`；`GET /firewall/ips/all`；含 block／allow／trust、manual／feed／autoban／CrowdSec／MCP 等來源 | `/firewall/ips` 新增、`/{id}` 修改、`/{id}/delete` 刪除；`/import`、`/clear` 管理手動名單；自動黑名單要先 `/{id}/keep` 才可作手動編輯 |
| IP 記錄、攔截原因及命中規則 | `security_events`、`ip_investigation`；`GET /security/events`、`/security/ip`、`/security/activity`、`/security/ip-status`；`waf_events`、`crowdsec_alerts` | 攔截事件為證據；相關規則用 `/protect/rules`、WAF 設定及 CRS disabled API 修改 |
| IP 國家、ASN、組織 | `ip_geolocation`（唯讀、本機 DB）；既有 `POST /geoip/lookup` 由通用 method-scope 判為 operate | `POST /geoip/update` 更新 GeoIP DB，不是修改 IP 實際國家 |
| 雲端防火牆實際規則 | `cloud_firewall_rules`；`GET /firewall/cloud/rules`，Linode inbound／outbound 或 Cloudflare 指定 zone IP Access Rules | 沿用 `/firewall` 雲端設定、`/firewall/sync`、Linode attach、Cloudflare level；同步只管理面板擁有的規則，讀取亦可見其他管理員建立的規則 |
| 爬蟲／CDN IP | `list_ip_feeds` 看 catalog、群組、訂閱、來源、數量、更新工作；`list_ip_entries` 以 `list=trust`、`source=feed:googlebot` 等讀實際 IP／CIDR | `PUT /firewall/feeds` 修改訂閱／自訂來源，`POST /firewall/feeds/refresh` 更新；GET feeds 的 running／status／jobs 查進度。先讀現值並保留未修改的 enabled／custom 設定 |
| 爬蟲 UA、UA／URL 黑白名單 | `list_security_patterns`；`GET /protect/settings` 的 crawlers 是 UA token，與爬蟲 IP 範圍分開 | `/firewall/patterns` CRUD／import／clear；`PUT /protect/settings` 修改 crawlers，先讀現值保留其他設定 |

`list_ip_entries` 及 `/firewall/ips/all` 接受 `list`、`source`、`q`、`offset`、`limit`（最多 500）、`include_expired`；回傳 `items/total/offset/limit/has_more`。持續取下一頁直到 `has_more=false`。舊 `list_ip_rules` 保留相容，最多 500 筆；完整查詢改用新工具。手動 IP、下載來源及自動封鎖有不同擁有者：官方／自訂 feed 的 IP 由來源重建，不將信任爬蟲改成會放行所有連接埠的手動 allow。要改爬蟲 IP 集合，管理其訂閱／自訂 trust feed；要改偵測爬蟲的 UA，管理 protect settings。

`ip_investigation` 將目前名單命中／優先次序、GeoIP 資料及最近 30 日已保存事件分開回傳。`security_events` 可按 IP、source、action、site、keyword、Unix from/to 及 offset/limit 翻頁。事件保留上限由現有約 30 日收集／清理機制決定；未記錄的 kernel drops、已輪替刪除的日誌或雲端平台事件不能推斷成完整流量。新專用讀取工具不主動 collect，避免查詢觸發 auto-ban。GeoIP 沒有已安裝資料時會回傳 database status，不虛構國家。

Cloudflare 規則必須指定 `provider=cloudflare`、`zone_id`，使用 `page/size`，持續跟隨 `next_page` 至 0；這個入口讀 zone IP Access Rules，並不聲稱覆蓋所有 Cloudflare WAF／Rulesets／Access 產品。Linode 使用 `provider=linode`，可指定 `firewall_id`，否則讀面板已設定的 firewall。上游 API 或權限失敗會保留失敗狀態，不回傳假空規則。

`ban_ip` 建立 unified manual membership，與 UI 手動名單相同，包含臨時項目，會同步到 enabled cloud targets；並非所有 automatic feed／CrowdSec／site auto-ban 都推送雲端。手動 IP allow、HTTP UA allow 優先，實際各層／各目標結果請讀 `/firewall/policy`。

防火牆分範圍策略與分階段啟用亦經 `call_api` 使用真實 REST handler：

| 功能 | 端點及內容 |
| --- | --- |
| 豁免、決策、套用狀態 | `GET /firewall/policy?offset=0`；decisions 每頁 50 筆，以 `total` 翻頁；cloud 含逐目標 hash／核對時間／錯誤；舊 exemptions 已遷移到 manual allow |
| 統一 IP 白名單 | `POST /firewall/ips`：`ip`、`list=allow`、`minutes`、`remark`；舊 `POST /firewall/exemptions` 回 410 |
| 刪除豁免／自動決策 | `POST /firewall/exemptions/{id}/delete`、`POST /firewall/decisions/{id}/delete`；不刪其他來源 |
| Auto-ban 策略 | `GET/PUT /security/autoban`：保留現值，編輯 `scope`、`mode`、`sites` 及門檻；site 僅接受已存在且非 passthrough 的主域名 |
| 網站防護觀察／套用 | `POST /protect/sites/preview`，body `items`；回 `changes/version/applied:false`。以相同 `items` 及 `version` 呼叫 `PUT /protect/sites`，衝突回 409 |
| 還原上次網站設定 | `POST /protect/sites/rollback`；只還原上次修改批次嘅網站防護設定，按工作結果確認套用 |

`ip_investigation` 另回匹配嘅 `exemptions`、`auto_decisions`、`decision_total`、`decision_limit=50` 及 `apply`；決策使用同一 offset 翻頁，與 events 分開計算上限。觀察決策及 expired 決策不等同目前封鎖；network policy 亦不代替 site scope 判定。新 mutation endpoints 需 operate／admin Token；read Token 只可 GET，連 POST preview 亦遵守原有 method-based 權限。全部 mutation 仍需遵循管理員 Token 嘅確認約定。

網站暫停設定可經 `call_api` 的 `PATCH /sites/{id}` 儲存：`stop_mode` 為 `404`、`page` 或 `custom`，`stop_page` 為既有錯誤頁 ID，`stop_html` 為網站專屬 HTML（最多 64 KiB），`stop_allow_ips` 為 IP／CIDR 陣列（最多 256 項）。`POST /sites/batch`、`action: stop` 接受相同欄位；省略例外／HTML 時保留原設定，空陣列清除例外。例外只略過網站暫停，不略過其他安全規則；TLS passthrough 不支援。

### 統一策略及真實 IP

- 手動 IP 白名單優先於所有 IP block（包括較細網段）；HTTP UA 白名單亦優先。認證、Token 權限及 source-IP restriction 仍獨立生效。
- HTTP 入口留到應用層判斷 UA。Cloudflare 用 conditional custom rules，Linode 用 HTTP ingress handoff；供應商限制或其他規則衝突會顯示 error／coverage，唔保證所有外部控制都可略過。SSH／TLS passthrough 只有 socket peer，無 UA 判斷。
- `GET /firewall/history?ip=...&offset=0`：90 日決策歷史，每頁 50，少於 50 即末頁。
- `GET /protect/sites/history?offset=0`：設定 before/after，每頁 50。還原所選 before 先 POST `/protect/sites/preview`，再 PUT `/protect/sites` 帶 `items`、`version`。MCP 無版本回 428；盲目 rollback endpoint 回 410。
- 管理員 `GET /settings/firewall-migration` 預覽，`POST` 同路徑帶 `version`、`login`、`autoban` 選擇性改舊 defaults；預覽不修改資料，409 需重讀。
- `security_events` 支援 `category=security|infrastructure|all` 及 `request_id`；預設 security。健康檢查分類不等於 WAF bypass。
- `GET /firewall/cdn` 的 request 診斷含 `known`／`source`；由 `call_api` 讀到的是原 MCP 已驗證 caller，唔係直連 socket 證據。真實 IP 僅信任已配置代理，直連忽略標頭，無法確認代理訪客時拒絕並不加入訪客封鎖流程。

## HTTP 自訂防護規則

用 `list_api_endpoints` 搜尋 `customrules`，再透過 `call_api` 調用。GET `/customrules` 讀規則集、版本、來源及統計；GET `/customrules/history` 讀最近 50 筆修改快照。修改流程為：讀取目前 `ruleset`／`version` → 修改草稿 → POST `/customrules/preview`（`{ruleset,version}`）→ 審閱網站範圍、順序及動作 → PUT `/customrules`（同一 `ruleset`、`version` 及回傳的 `review_token`）。預覽後修改草稿必須重新預覽；409 需重新讀取及審閱，不能盲目覆蓋。還原也是將 history.before 載入草稿後走同一流程。寫入須 operate／admin scope 及完整 security 權限，site-restricted 使用者無法讀寫全域規則。

Block 可逐規則指定 `page_id` 及 `status`，444 不可帶頁面；Pass／Skip 會減少後續網站防護，對線上修改要先解釋影響並取得授權。Read Token 可查資料，不能 POST 預覽或 PUT 套用；未安裝 Web 時儲存不代表已生效，以 `applied`／task 結果判斷。命中統計來自已保存事件，不會因查詢而封 IP。

條件葉節點使用 `{field,op,values}`，直接否定加 `negate:true`（例如 `op:"in"` + `negate:true` 代表不屬於）；群組使用 `all`／`any`／`not`。`uri` 比對原始 path + query，`uri_full` 比對完整 URL。指定 Cookie 使用 `field:"cookie",cookie_name:"session"`，`op:"exists",values:[]` 判斷存在，加 `negate:true` 判斷缺少；值比對要求同名 Cookie 唯一，`equals` 的空字串值可比對空 Cookie。其他否定值條件唔會將缺失或未知資料當成匹配。

字串模式預設 `value_syntax:"plain"`（可省略），值按原文處理；`value_syntax:"cloudflare"` 才解析 quoted／raw literal。例：JSON `{"field":"uri","op":"regex","value_syntax":"cloudflare","values":["r\"^/api/\\d+\\.php$\""]}`；JSON 本身仍須轉義引號及反斜線，解碼後的值是 `r"^/api/\d+\.php$"`。一般字串 quoted 只接受 `\"`／`\\`，regex quoted 保留 regex 轉義，raw 不解碼。預覽會拒絕無效 literal 或超出本機 regex 子集的模式，不會自行改寫。這些是 HTTP 規則的值語法，不接受整段 Cloudflare expression，也無 Cloudflare Business 方案門檻；實際 regex 引擎與 Cloudflare 不同。
