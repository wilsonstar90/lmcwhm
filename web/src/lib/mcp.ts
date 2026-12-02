// Client-specific connection instructions. Keep credentials in the client environment.
export type PromptClient = 'kimi' | 'deepseek' | 'claude' | 'chatgpt' | 'codex'
export const agentOptions = [
  { label: 'Kimi', value: 'kimi' },
  { label: 'DeepSeek', value: 'deepseek' },
  { label: 'Claude', value: 'claude' },
  { label: 'ChatGPT', value: 'chatgpt' },
]
const legacyCodex = { label: 'Codex (legacy)', value: 'codex' }
export function promptOptions(client: string) {
  return client === 'any' ? agentOptions : [...agentOptions, legacyCodex].filter(x => x.value === client)
}
export function connectionURL(origin: string, id = '{uuid}') {
  const publicURL = new URL(origin)
  publicURL.protocol = 'https:'
  publicURL.port = ''
  return `${publicURL.origin}/mcp/${id}`
}
export function clientPrompt(client: PromptClient, url: string) {
  const toml = `[mcp_servers.lmcwhm]\nurl = ${JSON.stringify(url)}\nbearer_token_env_var = "LMCWHM_TOKEN"\ntool_timeout_sec = 900\ndefault_tools_approval_mode = "writes"`
  switch (client) {
    case 'kimi':
      return `Kimi Code: merge this entry into ~/.kimi-code/mcp.json (or .kimi-code/mcp.json for this project), preserving other servers. Start a new session and check /mcp:\n${JSON.stringify({ mcpServers: { lmcwhm: { url, bearerTokenEnvVar: 'LMCWHM_TOKEN', toolTimeoutMs: 900000 } } }, null, 2)}`
    case 'claude':
      return `Claude Code (not Claude web/Desktop): merge this entry into the project's .mcp.json, preserving other servers. Keep the literal environment-variable reference below; Claude Code expands it at startup. Check with claude mcp list and /mcp:\n${JSON.stringify({ mcpServers: { lmcwhm: { type: 'http', url, headers: { Authorization: 'Bearer ${LMCWHM_TOKEN}' } } } }, null, 2)}`
    case 'deepseek':
      return 'DeepSeek is a model provider; MCP configuration depends on the host application. Identify the actual MCP client first. It must support Streamable HTTP and send Authorization: Bearer <the API token above> on every request to the exact MCP URL. Use that client\'s documented secret storage; do not assume it accepts Kimi mcp.json fields. A prompt alone does not install an MCP connection. A DeepSeek-only token also requires the client to identify itself as DeepSeek; do not change its identity to bypass a token restriction.'
    case 'chatgpt':
      return `ChatGPT desktop app with a local Codex host: open Settings > MCP servers and configure a Streamable HTTP server, or merge this table into ~/.codex/config.toml (shared with Codex CLI/IDE), preserving other settings. Set LMCWHM_TOKEN in the environment of the actual desktop/Codex host process; exporting it in an unrelated terminal does not update an already running app. Reload the MCP connection and check /mcp; codex mcp list also checks the shared configuration:\n${toml}\n\nChatGPT web/hosted chats use plugins and do not read local config.toml or local environment variables. This server uses a static Bearer API token, not OAuth. Do not select OAuth or no authentication and expect this token to work. Use a supported authenticated plugin integration for web access; do not put the token in the URL or disable authentication.`
    case 'codex':
      return `Codex CLI (legacy token restriction): merge this table into ~/.codex/config.toml, preserving other settings; check with codex mcp list and /mcp:\n${toml}`
  }
}
export const connectionTroubleshooting = 'Use the exact token-specific /mcp/<uuid> URL without the panel security-entry path. A 404 from lmcwhm can mean missing/invalid Bearer credentials, a mismatched UUID, an expired/paused token or a source-IP restriction; it does not by itself prove the route is missing. "AI agent is not allowed for this token" means the MCP client identity does not match the token restriction. If Cloudflare is in use, keep its proxy and TLS verification enabled. For 403, check WAF, Bot Fight Mode, Cloudflare Access and source-IP policy. Use the public HTTPS endpoint on standard port 443 with no explicit port in the URL; verify that the reverse proxy or Cloudflare Tunnel forwards /mcp/ to the panel. Cloudflare Access does not support port numbers in URLs. For 520/522/524, check origin reachability, the configured origin port and proxy timeouts. Do not disable security rules or TLS verification. Use background tasks for long operations and get_task for progress. Finally, list tools and call server_overview to verify; report the actual status/error without printing secrets.'
