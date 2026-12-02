// Synthetic review server. Never connects to a panel or changes a host.
import http from 'node:http'
import { readFile } from 'node:fs/promises'
import path from 'node:path'
import { fixtures, user, fileItems, empty } from './fixtures.mjs'
const root = path.resolve('dist')
http.createServer(async (req, res) => {
  const url = new URL(req.url, 'http://localhost')
  if (url.pathname.startsWith('/api/v1/')) {
    const api = url.pathname.slice(7)
    let body = fixtures[api] ?? empty, status = 200
    if (api === '/auth/me' || api === '/auth/login') body = { user, csrf: 'synthetic-csrf' }
    if (api === '/files/list') body = { path: url.searchParams.get('path') || '/www/wwwroot', items: fileItems(url.searchParams.get('path') || '/www/wwwroot') }
    if (api === '/security/ip-status') body = {items:Object.fromEntries((url.searchParams.get('ips')||'').split(',').filter(Boolean).map(ip=>[ip,{status:'none',reason:'',firewall_enabled:false,matches:[]}]))}
    if (api === '/files/stat') { status = 404; body = { code: 'files.not_found' } }
    if (api === '/files/read') body = { content: '<?php\necho "Review fixture";\n' }
    if (api === '/files/upload') { let size = Number(url.searchParams.get('offset')); for await (const chunk of req) size += chunk.length; body = { size } }
    res.writeHead(status, { 'Content-Type': 'application/json', 'Cache-Control': 'no-store' }); res.end(JSON.stringify(body)); return
  }
  if (url.pathname === '/manifest.webmanifest') { res.setHeader('Content-Type', 'application/manifest+json'); res.end(JSON.stringify({name:'lmcwhm',short_name:'lmcwhm',start_url:'/',display:'standalone',scope:'/',icons:[]})); return }
  const file = path.resolve(root, '.' + decodeURIComponent(url.pathname))
  if (!file.startsWith(root + path.sep) && file !== root) { res.writeHead(403); res.end(); return }
  try {
    const ext = path.extname(file)
    const types = {'.js':'text/javascript','.css':'text/css','.json':'application/json','.png':'image/png','.html':'text/html'}
    let data
    try { data = await readFile(file); res.setHeader('Content-Type', types[ext] || 'application/octet-stream') }
    catch { data = await readFile(path.join(root, 'index.html')); res.setHeader('Content-Type','text/html') }
    res.setHeader('Cache-Control','no-cache');res.end(data)
  } catch { res.writeHead(500); res.end('Build the frontend before running UI tests.') }
}).listen(4175, '127.0.0.1')
