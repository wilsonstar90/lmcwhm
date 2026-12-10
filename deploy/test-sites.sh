#!/usr/bin/env bash
# End-to-end test of website hosting on a disposable Ubuntu host with Docker.
# Expects lmcwhm installed with: --port 18888 --entry /console --username admin --password Passw0rd1
# Usage: sudo bash deploy/test-sites.sh
set -euo pipefail

P=https://127.0.0.1:18888
JAR="$(mktemp)"
CSRF=""
pass() { printf '\033[32mPASS\033[0m %s\n' "$*"; }
fail() {
  printf '\033[31mFAIL\033[0m %s\n' "$*"
  journalctl -u lmcwhm -n 60 --no-pager || true
  docker logs --tail 40 lmcwhm-haproxy 2>&1 || true
  docker logs --tail 40 lmcwhm-nginx 2>&1 || true
  exit 1
}

api() { # method path [json]
  curl -sk -b "$JAR" -c "$JAR" -X "$1" -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' \
    ${3:+-d "$3"} "$P/api/v1$2"
}
jget() { python3 -c "import sys,json; d=json.load(sys.stdin); print(eval('d'+sys.argv[1]))" "$1"; }

wait_task() { # task_id
  for _ in $(seq 1 600); do
    t="$(api GET "/tasks/$1")"
    st="$(jget "['status']" <<<"$t")"
    if [[ "$st" != running && "$st" != queued ]]; then
      python3 -c "import sys,json; print('\n'.join(json.load(sys.stdin)['log']))" <<<"$t" | sed 's/^/    /'
      [[ "$st" == success ]] || fail "task $1 failed"
      return
    fi
    sleep 1
  done
  fail "task $1 timed out"
}
site_id() { api GET /sites | python3 -c "import sys,json; print([s['id'] for s in json.load(sys.stdin)['items'] if s['domain']==sys.argv[1]][0])" "$1"; }
get80()  { curl -s  --resolve "$1:80:127.0.0.1"  "http://$1${2:-/}"; }
get443() { curl -sk --resolve "$1:443:127.0.0.1" "https://$1${2:-/}"; }
code() { curl -s -o /dev/null -w '%{http_code}' "$@"; }
issuer() { openssl s_client -connect 127.0.0.1:443 -servername "$1" </dev/null 2>/dev/null | openssl x509 -noout -issuer -subject; }

# ---------- login ----------
curl -sk -c "$JAR" -o /dev/null "$P/console"
CSRF="$(curl -sk -b "$JAR" -c "$JAR" -X POST "$P/api/v1/auth/login" -d '{"username":"admin","password":"Passw0rd1"}' | jget "['csrf']")"
[[ -n "$CSRF" ]] || fail "login"

# ---------- install web stack ----------
wait_task "$(api POST /web/install | jget "['task_id']")"
docker exec lmcwhm-haproxy haproxy -c -f /opt/lmcwhm/edge/haproxy.cfg 2>&1 | grep -i "warning\|alert" && fail "haproxy config has warnings"
[[ "$(docker inspect -f '{{.State.Status}}' lmcwhm-haproxy)" == running ]] || fail "haproxy not running"
[[ "$(docker inspect -f '{{.State.Status}}' lmcwhm-nginx)" == running ]] || fail "nginx not running"
pass "web stack installed"

# ---------- PHP site ----------
wait_task "$(api POST /sites '{"domain":"php.test","aliases":["www.php.test"],"type":"php","php_version":"8.3","ssl":"none"}' | jget "['task_id']")"
cat > /www/wwwroot/php.test/index.php <<'EOF'
<?php echo "php-ok-" . PHP_MAJOR_VERSION . "." . PHP_MINOR_VERSION . " https=" . ($_SERVER['HTTPS'] ?? 'off') . " ip=" . $_SERVER['REMOTE_ADDR'];
EOF
out="$(get80 php.test /index.php)"; echo "    $out"
[[ "$out" == php-ok-8.3* ]] || fail "php over http: $out"
[[ "$(get80 www.php.test /index.php)" == php-ok-8.3* ]] || fail "alias"
out6="$(curl -s -g --resolve 'php.test:80:[::1]' http://php.test/index.php)"
[[ "$out6" == php-ok-8.3* ]] || fail "php over IPv6: $out6"
out="$(get443 php.test /index.php)"; echo "    $out"
[[ "$out" == *"https=on"* ]] || fail "php over https (default cert): $out"
[[ "$out" == *"ip=127.0.0.1"* ]] || fail "real client IP not passed through: $out"
pass "PHP 8.3 site over HTTP, HTTPS, IPv4 and IPv6"

# ---------- visitor address behind a CDN ----------
# 127.0.0.1 (curl) plays the CDN: only its header is believed, Cloudflare's is not.
api PUT /firewall/cdn '{"ranges":["127.0.0.1"],"header":"X-Real-IP"}' | grep -q '"name":"X-Real-IP"' || fail "save CDN settings (single header, as before v0.19)"
api PUT /firewall/cdn '{"ranges":["127.0.0.1"],"headers":[{"name":"True-Client-IP","remark":"Akamai"},{"name":"X-Real-IP"}]}' | grep -q '"remark":"Akamai"' || fail "save CDN header list"
out="$(curl -s -H 'X-Real-IP: 203.0.113.8' -H 'True-Client-IP: 203.0.113.4' --resolve php.test:80:127.0.0.1 http://php.test/index.php)"
[[ "$out" == *"ip=203.0.113.4"* ]] || fail "CDN headers not tried in order: $out"
docker exec lmcwhm-haproxy haproxy -c -f /opt/lmcwhm/edge/haproxy.cfg 2>&1 | grep -i "warning\|alert" && fail "haproxy config has warnings (CDN)"
out="$(curl -s -H 'X-Real-IP: 203.0.113.9' --resolve php.test:80:127.0.0.1 http://php.test/index.php)"
[[ "$out" == *"ip=203.0.113.9"* ]] || fail "CDN header not used: $out"
out="$(curl -sk -H 'X-Real-IP: 203.0.113.9' --resolve php.test:443:127.0.0.1 https://php.test/index.php)"
[[ "$out" == *"ip=203.0.113.9"* ]] || fail "CDN header not used over https: $out"
[[ "$(code -H 'CF-Connecting-IP: 198.51.100.1' --resolve php.test:80:127.0.0.1 http://php.test/index.php)" == 503 ]] || fail "unresolved custom proxy visitor was accepted"
if command -v nft >/dev/null; then
  api PUT /firewall '{"enabled":true,"policy":"accept","ping":true}' | grep -q '"ok":true' || fail "enable firewall"
  api POST /firewall/ips '{"ip":"203.0.113.9","list":"block"}' >/dev/null
  sleep 4 # the edge lists follow within a few seconds, without a reload
  code="$(curl -s -o /dev/null -w '%{http_code}' -H 'X-Real-IP: 203.0.113.9' --resolve php.test:80:127.0.0.1 http://php.test/index.php)"
  [[ "$code" == 403 ]] || fail "blocked visitor behind the CDN got $code"
  [[ "$(get80 php.test /index.php)" == php-ok-8.3* ]] || fail "unblocked visitor refused"
  id="$(api GET '/firewall/ips?list=block' | jget "['items'][0]['id']")"
  # Edit the entry: the old address is let in, the new one refused.
  api PUT "/firewall/ips/$id" '{"ip":"203.0.113.10","minutes":-1,"remark":"edited"}' | grep -q '"ip":"203.0.113.10"' || fail "edit black list IP"
  api PUT "/firewall/ips/$id/remark" '{"remark":"note"}' | grep -q '"ok":true' || fail "IP remark"
  api GET '/firewall/ips?list=block' | grep -q '"remark":"note"' || fail "IP remark not stored"
  sleep 4
  code="$(curl -s -o /dev/null -w '%{http_code}' -H 'X-Real-IP: 203.0.113.9' --resolve php.test:80:127.0.0.1 http://php.test/index.php)"
  [[ "$code" == 200 ]] || fail "old address still refused after the edit ($code)"
  code="$(curl -s -o /dev/null -w '%{http_code}' -H 'X-Real-IP: 203.0.113.10' --resolve php.test:80:127.0.0.1 http://php.test/index.php)"
  [[ "$code" == 403 ]] || fail "edited address not refused ($code)"
  [[ "$(api PUT "/firewall/ips/$id" '{"ip":"127.0.0.1","minutes":-1}' | jget "['code']")" == fw.self_block ]] || fail "edit could block self"
  api POST "/firewall/ips/$id/delete" >/dev/null
  sleep 4
  code="$(curl -s -o /dev/null -w '%{http_code}' -H 'X-Real-IP: 203.0.113.10' --resolve php.test:80:127.0.0.1 http://php.test/index.php)"
  [[ "$code" == 200 ]] || fail "unblocked visitor still refused ($code)"
  pass "blocked by the real visitor address at the edge"

  # One manual whitelist wins across HTTP/WAF and network rules.
  rcode() { curl -s -o /dev/null -w '%{http_code}' -H "X-Real-IP: $1" "${@:2}" --resolve php.test:80:127.0.0.1 http://php.test/index.php; }
  api POST /firewall/ips '{"ip":"203.0.113.0/24","list":"allow"}' | grep -q '"id"' || fail "add allow range"
  api POST /firewall/ips '{"ip":"203.0.113.20","list":"block"}' | grep -q '"id"' || fail "add a block inside the allow range"
  api POST /firewall/ips '{"ip":"203.0.113.0/24","list":"block"}' | grep -q '"id"' || fail "coexisting manual memberships rejected"
  api POST /firewall/patterns '{"kind":"ua","list":"block","match":"contains","value":"sqlmap","enabled":true}' >/dev/null
  sleep 4
  [[ "$(rcode 203.0.113.20)" == 200 ]] || fail "narrower manual block overrode whitelist"
  [[ "$(rcode 203.0.113.21 -A sqlmap/1.7)" == 200 ]] || fail "unified manual whitelist did not bypass HTTP protection"
  [[ "$(rcode 198.51.100.50 -A sqlmap/1.7)" == 403 ]] || fail "UA black list no longer applies to others"
  api POST /firewall/ips '{"ip":"198.51.100.50","list":"block"}' >/dev/null
  api POST /firewall/patterns '{"kind":"ua","list":"allow","match":"prefix","value":"TrustedBot/","enabled":true}' >/dev/null
  sleep 4
  [[ "$(rcode 198.51.100.50 -A TrustedBot/1)" == 200 ]] || fail "manual UA allow did not override IP block"
  [[ "$(rcode 198.51.100.50 -A ordinary)" == 403 ]] || fail "IP block no longer applies without UA allow"
  api POST /firewall/patterns/clear '{"kind":"ua","list":"allow"}' >/dev/null
  nft list chain inet lmcwhm input | awk '/@allow4 accept/{a=NR} /@mblock4 counter/{m=NR} END{exit !(a<m)}' || fail "manual allow must precede IP drops"
  nft list chain inet lmcwhm input | grep -q 'tcp dport !=' || fail "HTTP IP checks not deferred to application"
  api GET '/firewall/ips?list=allow&source=manual' | grep -q '"system_allow":\[' || fail "server addresses not listed"
  api POST /firewall/patterns/clear '{"kind":"ua","list":"block"}' >/dev/null
  for l in allow block; do
    for id in $(api GET "/firewall/ips?list=$l&source=manual" | python3 -c "import sys,json; print(' '.join(str(i['id']) for i in json.load(sys.stdin)['items']))"); do
      api POST "/firewall/ips/$id/delete" >/dev/null
    done
  done
  pass "manual IP and HTTP UA whitelist priority"
  api PUT /firewall '{"enabled":false,"policy":"accept","ping":true}' >/dev/null
fi
api PUT /firewall/cdn '{"ranges":[],"headers":[]}' >/dev/null
pass "visitor address from a trusted CDN header only"

# ---------- a website behind a CDN (網站防護 → CDN, like aaPanel) ----------
# The site's headers are believed only from a configured CDN peer, in order;
# X-Forwarded-For skips trusted hops from the right. Sites without the switch ignore them.
[[ "$(curl -s -H 'X-Real-IP: 203.0.113.7' --resolve php.test:80:127.0.0.1 http://php.test/index.php)" == *"ip=127.0.0.1"* ]] || fail "X-Real-IP believed before CDN is on"
response="$(api PUT /protect/sites '{"items":{"php.test":{"on":true,"cdn":true}}}')"
grep -q '"ok":true' <<<"$response" || fail "turn CDN on: $response"
api PUT /firewall/cdn '{"ranges":["127.0.0.1"],"headers":[{"name":"X-Real-IP"}]}' >/dev/null
docker exec lmcwhm-haproxy haproxy -c -f /opt/lmcwhm/edge/haproxy.cfg 2>&1 | grep -i "warning\|alert" && fail "haproxy config has warnings (site CDN)"
out="$(curl -s -H 'X-Real-IP: 203.0.113.7' --resolve php.test:80:127.0.0.1 http://php.test/index.php)"
[[ "$out" == *"ip=203.0.113.7"* ]] || fail "site CDN header not used: $out"
out="$(curl -sk -H 'X-Forwarded-For: 192.0.2.1, 203.0.113.6' --resolve php.test:443:127.0.0.1 https://php.test/index.php)"
[[ "$out" == *"ip=203.0.113.6"* ]] || fail "X-Forwarded-For: not its last address: $out"
out="$(curl -s -H 'X-Forwarded-For: 198.51.100.99, 203.0.113.6, 127.0.0.1' --resolve php.test:80:127.0.0.1 http://php.test/index.php)"
[[ "$out" == *"ip=203.0.113.6"* ]] || fail "XFF trusted-hop boundary: $out"
[[ "$(code -H 'X-Forwarded-For: 203.0.113.6, invalid' --resolve php.test:80:127.0.0.1 http://php.test/index.php)" == 503 ]] || fail "malformed last XFF hop accepted"
[[ "$(code -H 'X-Forwarded-For: 203.0.113.6' -H 'X-Forwarded-For: 198.51.100.99' --resolve php.test:80:127.0.0.1 http://php.test/index.php)" == 503 ]] || fail "ambiguous XFF headers accepted"
out="$(curl -s -H 'X-Forwarded-For: 2001:db8::6, 127.0.0.1' --resolve php.test:80:127.0.0.1 http://php.test/index.php)"
[[ "$out" == *"ip=2001:db8::6"* ]] || fail "IPv6 XFF visitor: $out"

out="$(curl -s -H 'CF-Connecting-IP: 203.0.113.5' -H 'X-Real-IP: 203.0.113.7' --resolve php.test:80:127.0.0.1 http://php.test/index.php)"
[[ "$out" == *"ip=203.0.113.5"* ]] || fail "headers not tried in order: $out"
api PUT /protect/sites '{"items":{"php.test":{"on":true,"cdn":true,"cdn_headers":["X-Test-Client"]}}}' | grep -q '"ok":true' || fail "custom CDN headers"
out="$(curl -s -H 'X-Test-Client: 203.0.113.8' -H 'X-Real-IP: 203.0.113.7' --resolve php.test:80:127.0.0.1 http://php.test/index.php)"
[[ "$out" == *"ip=203.0.113.8"* ]] || fail "custom CDN header list: $out"
# The v0.19 format: each header with a remark.
api PUT /protect/sites '{"items":{"php.test":{"on":true,"cdn":true,"cdn_headers":[{"name":"X-Test-Client","remark":"test CDN"}]}}}' | grep -q '"ok":true' || fail "CDN headers with remarks"
api GET /protect/sites | grep -q '"remark":"test CDN"' || fail "CDN header remark not stored"
out="$(curl -s -H 'X-Test-Client: 203.0.113.8' -H 'X-Real-IP: 203.0.113.7' --resolve php.test:80:127.0.0.1 http://php.test/index.php)"
[[ "$out" == *"ip=203.0.113.8"* ]] || fail "CDN header list with remarks: $out"
code="$(api PUT /protect/sites '{"items":{"php.test":{"on":true,"cdn":true,"cdn_headers":["bad header"]}}}' | jget ".get('code','')")"
[[ -n "$code" ]] || fail "invalid header name accepted"
if command -v nft >/dev/null; then
  api PUT /firewall '{"enabled":true,"policy":"accept","ping":true}' >/dev/null
  api POST /firewall/ips '{"ip":"203.0.113.8","list":"block"}' >/dev/null
  sleep 4
  code="$(curl -s -o /dev/null -w '%{http_code}' -H 'X-Test-Client: 203.0.113.8' --resolve php.test:80:127.0.0.1 http://php.test/index.php)"
  [[ "$code" == 403 ]] || fail "blocked visitor behind the site's CDN got $code"
  id="$(api GET '/firewall/ips?list=block' | jget "['items'][0]['id']")"
  api POST "/firewall/ips/$id/delete" >/dev/null
  api PUT /firewall '{"enabled":false,"policy":"accept","ping":true}' >/dev/null
fi
api PUT /firewall/cdn '{"ranges":[],"headers":[]}' >/dev/null
api PUT /protect/sites '{"items":{"php.test":{"on":false,"cdn":true}}}' >/dev/null
out="$(curl -s -H 'X-Real-IP: 203.0.113.7' --resolve php.test:80:127.0.0.1 http://php.test/index.php)"
[[ "$out" == *"ip=127.0.0.1"* ]] || fail "CDN header believed from an untrusted source: $out"
api PUT /protect/sites '{"items":{"php.test":{"on":true}}}' >/dev/null
pass "website behind a CDN: visitor address only from trusted sources"

# ---------- unauthenticated response (未認證響應狀態) ----------
cur="$(api GET /settings)"
body="$(python3 -c "import sys,json; s=json.loads(sys.argv[1]); s['security_entry']='/e2e-entry'; s['unauth_status']=403; print(json.dumps(s))" "$cur")"
api PUT /settings "$body" | grep -q '"unauth_status":403' || fail "save unauthenticated response"
[[ "$(curl -sk -o /dev/null -w '%{http_code}' "$P/login")" == 403 ]] || fail "unauthenticated visitor not answered 403"
body="$(python3 -c "import sys,json; s=json.loads(sys.argv[1]); s['unauth_status']=444; print(json.dumps(s))" "$body")"
api PUT /settings "$body" >/dev/null
curl -sk -o /dev/null "$P/login" && fail "444 answered instead of closing the connection"
body="$(python3 -c "import sys,json; s=json.loads(sys.argv[1]); s['security_entry']=''; s['unauth_status']=0; print(json.dumps(s))" "$body")"
api PUT /settings "$body" | grep -q '"security_entry":""' || fail "restore settings"
pass "unauthenticated response follows the setting"

# ---------- message box: background tasks and their history ----------
api GET /tasks | grep -q '"running"' || fail "running tasks"
api GET '/tasks/history?size=50' | python3 -c "import sys,json; d=json.load(sys.stdin); assert any(i['name'].startswith('site.create') for i in d['items']), d" || fail "site creation not in the task history"
pass "message box lists finished tasks"

# ---------- User-Agent / URL black and white lists ----------
api POST /firewall/patterns '{"kind":"ua","list":"block","match":"contains","value":"sqlmap","enabled":true}' | grep -q '"id"' || fail "add UA block"
api POST /firewall/patterns/import '{"kind":"url","list":"block","match":"prefix","values":["/blocked","#comment",""]}' | grep -q '"added":1' || fail "import URL block"
api POST /firewall/patterns '{"kind":"url","list":"allow","match":"prefix","value":"/blocked/hook","enabled":true}' >/dev/null
docker exec lmcwhm-haproxy haproxy -c -f /opt/lmcwhm/edge/haproxy.cfg 2>&1 | grep -i "warning\|alert" && fail "haproxy config has warnings (lists)"
[[ "$(code -A 'sqlmap/1.7' --resolve php.test:80:127.0.0.1 http://php.test/index.php)" == 403 ]] || fail "UA black list"
[[ "$(code -kA 'SQLMap/1.7' --resolve php.test:443:127.0.0.1 https://php.test/index.php)" == 403 ]] || fail "UA black list (https, any case)"
[[ "$(code --resolve php.test:80:127.0.0.1 http://php.test/blocked/x)" == 403 ]] || fail "URL black list"
[[ "$(code --resolve php.test:80:127.0.0.1 http://php.test/blocked/hook)" != 403 ]] || fail "URL white list does not win over the black list"
[[ "$(get80 php.test /index.php)" == php-ok-8.3* ]] || fail "ordinary request refused by the lists"
pid="$(api GET '/firewall/patterns?kind=ua&list=block' | jget "['items'][0]['id']")"
api PUT "/firewall/patterns/$pid/remark" '{"remark":"scanner"}' | grep -q '"ok":true' || fail "pattern remark"
api GET '/firewall/patterns?kind=ua&list=block' | grep -q '"remark":"scanner"' || fail "pattern remark not stored"
[[ "$(code -A 'sqlmap/1.7' --resolve php.test:80:127.0.0.1 http://php.test/index.php)" == 403 ]] || fail "remark change touched the rule"
api POST /firewall/patterns/clear '{"kind":"ua","list":"block"}' | grep -q '"removed":1' || fail "clear UA list"
[[ "$(code -A 'sqlmap/1.7' --resolve php.test:80:127.0.0.1 http://php.test/index.php)" == 200 ]] || fail "cleared UA list still enforced"
api POST /firewall/patterns/clear '{"kind":"url","list":"block"}' >/dev/null
api POST /firewall/patterns/clear '{"kind":"url","list":"allow"}' >/dev/null
pass "User-Agent and URL black / white lists at the edge"

# ---------- website protection and dedicated rules ----------
cur="$(api GET /protect/settings)"
body="$(python3 -c "import sys,json; s=json.loads(sys.argv[1])['settings']; s['rules_on']=True; print(json.dumps(s))" "$cur")"
api PUT /protect/settings "$body" | grep -q '"rules_on":true' || fail "turn dedicated rules on"
docker exec lmcwhm-haproxy haproxy -c -f /opt/lmcwhm/edge/haproxy.cfg 2>&1 | grep -i "warning\|alert" && fail "haproxy config has warnings (protection)"
[[ "$(code --resolve php.test:80:127.0.0.1 http://php.test/xmlrpc.php)" == 403 ]] || fail "built-in rule wp-1002 (xmlrpc.php)"
[[ "$(code --resolve php.test:80:127.0.0.1 'http://php.test/?author=1')" == 403 ]] || fail "built-in rule wp-1003 (?author=)"
[[ "$(get80 php.test /index.php)" == php-ok-8.3* ]] || fail "ordinary request refused by the dedicated rules"
api POST /protect/rules '{"name":"test rule","enabled":true,"match_all":true,"conditions":[{"field":"query","op":"contains","values":["evil=1"]},{"field":"method","op":"equals","values":["GET"]}]}' | grep -q '"code":"c' || fail "add custom rule"
[[ "$(code --resolve php.test:80:127.0.0.1 'http://php.test/index.php?evil=1')" == 403 ]] || fail "custom rule"
[[ "$(code -X POST --resolve php.test:80:127.0.0.1 'http://php.test/index.php?evil=1')" != 403 ]] || fail "custom rule ignores its method condition"
# GET is read-only; wait for the background collector instead of triggering it.
for _ in $(seq 1 20); do
  api GET '/security/events?site=php.test' | grep -q '"rule":"wp-1002"' && break
  sleep 2
done
api GET '/security/events?site=php.test' | grep -q '"rule":"wp-1002"' || fail "blocked log without the rule: $(api GET '/security/events?site=php.test' | head -c 400)"
# The block log is kept by day: today has it, yesterday does not, the last 7 days do.
[[ "$(api GET '/security/events?site=php.test&back=1' | jget "['total']")" == 0 ]] || fail "yesterday's block log is not empty"
api GET '/security/events?site=php.test&days=7&source=rule' | python3 -c "import sys,json; d=json.load(sys.stdin); assert d['total']>=1 and d['sources'].get('rule',0)>=1 and d['top_ips'], d" || fail "block log over 7 days"
today="$(TZ="$(api GET /settings | jget "['timezone']")" date +%F)" # the panel's day, not the runner's
api GET "/security/events?site=php.test&date=$today" | grep -q '"rule":"wp-1002"' || fail "block log by date"
api GET '/security/traffic?day=5' | grep -q '"hours"' || fail "traffic overview for an older day"
# Auto-ban: three refusals within five minutes ban the visitor (behind a CDN
# header); the server's own address never is.
api PUT /firewall/cdn '{"ranges":["127.0.0.1"],"headers":[{"name":"X-Real-IP"}]}' >/dev/null
api PUT /security/autoban '{"enabled":true,"window":5,"threshold":3,"ban_minutes":30,"sources":["rule"]}' | grep -q '"threshold":3' || fail "save auto-ban"
[[ "$(api PUT /security/autoban '{"enabled":true,"window":0,"threshold":3,"ban_minutes":30,"sources":["rule"]}' | jget "['code']")" == autoban.invalid ]] || fail "invalid auto-ban accepted"
sleep 2
for i in 1 2 3 4; do
  code -H 'X-Real-IP: 198.51.100.77' --resolve php.test:80:127.0.0.1 http://php.test/xmlrpc.php >/dev/null
  code --resolve php.test:80:127.0.0.1 http://php.test/xmlrpc.php >/dev/null
done
for _ in $(seq 1 20); do
  api GET '/firewall/ips/auto?source=autoban' | grep -q '198.51.100.77' && break
  sleep 2
done
auto="$(api GET '/firewall/ips/auto?source=autoban')"
grep -q '"ip":"198.51.100.77"' <<<"$auto" || fail "repeat offender not banned: $auto"
grep -q '"ip":"127.0.0.1"' <<<"$auto" && fail "the server's own address was banned"
for id in $(python3 -c "import sys,json; print(' '.join(str(i['id']) for i in json.load(sys.stdin)['items']))" <<<"$auto"); do
  api POST "/firewall/ips/$id/delete" >/dev/null
done
api PUT /security/autoban '{"enabled":false,"window":5,"threshold":10,"ban_minutes":60,"sources":["waf","rule","protection","list","cc"]}' >/dev/null
# Site-scoped rollout: observation records, enforcement affects aliases too,
# and neither mode puts the address in a kernel-wide IP list.
for mode in observe enforce; do
  api PUT /security/autoban "{\"enabled\":true,\"scope\":\"site\",\"mode\":\"$mode\",\"sites\":{},\"window\":5,\"threshold\":3,\"ban_minutes\":30,\"sources\":[\"rule\"]}" >/dev/null
  for _ in 1 2 3 4; do code -H 'X-Real-IP: 198.51.100.88' --resolve php.test:80:127.0.0.1 http://php.test/xmlrpc.php >/dev/null; done
  DECISION=""
  for _ in $(seq 1 20); do
    DECISION="$(api GET /firewall/policy | python3 -c "import sys,json; a=[x['id'] for x in json.load(sys.stdin)['decisions'] if x['ip']=='198.51.100.88' and x['mode']=='$mode' and x['site']=='php.test']; print(a[0] if a else '')")"
    [[ -n "$DECISION" ]] && break
    sleep 2
  done
  [[ -n "$DECISION" ]] || fail "site $mode decision missing"
  sleep 4
  expected=200; [[ "$mode" == enforce ]] && expected=403
  [[ "$(code -H 'X-Real-IP: 198.51.100.88' --resolve www.php.test:80:127.0.0.1 http://www.php.test/index.php)" == "$expected" ]] || fail "site $mode decision did not apply to alias"
  api GET '/firewall/ips/auto?source=autoban' | grep -q '198.51.100.88' && fail "site decision leaked to kernel list"
  api POST "/firewall/decisions/$DECISION/delete" >/dev/null
  sleep 4
done
api PUT /security/autoban '{"enabled":false,"scope":"site","mode":"observe","sites":{},"window":5,"threshold":10,"ban_minutes":60,"sources":["waf","rule"]}' >/dev/null
api PUT /protect/sites '{"items":{"php.test":{"on":true,"observe":true}}}' >/dev/null
[[ "$(code --resolve php.test:80:127.0.0.1 http://php.test/xmlrpc.php)" != 403 ]] || fail "site observation still blocked"
[[ "$(api POST /protect/sites/rollback | jget "['code']")" == protect.rollback_preview_required ]] || fail "blind policy rollback still accepted"
restore="$(api GET /protect/sites/history | python3 -c "import sys,json; print(json.dumps({'items':json.load(sys.stdin)['items'][0]['before']}))")"
preview="$(api POST /protect/sites/preview "$restore")"
restore="$(python3 -c "import sys,json; b=json.loads(sys.argv[1]); b['version']=json.loads(sys.argv[2])['version']; print(json.dumps(b))" "$restore" "$preview")"
api PUT /protect/sites "$restore" | grep -q '"ok":true' || fail "versioned policy restore rejected"
[[ "$(code --resolve php.test:80:127.0.0.1 http://php.test/xmlrpc.php)" == 403 ]] || fail "site rollback did not restore enforcement"
api PUT /firewall/cdn '{"ranges":[],"headers":[]}' >/dev/null
pass "block log by day; global and site auto-ban; observation and rollback"
# Scrapers and CC on php.test only.
api PUT /protect/sites '{"items":{"php.test":{"on":true,"crawler":true,"cc":5}}}' | grep -q '"ok":true' || fail "save site protection"
[[ "$(code -A 'python-requests/2.31' --resolve php.test:80:127.0.0.1 http://php.test/index.php)" == 403 ]] || fail "scraper User-Agent"
[[ "$(code -A 'Mozilla/5.0' --resolve php.test:80:127.0.0.1 http://php.test/index.php)" == 200 ]] || fail "browser refused"
got=""; for i in $(seq 1 12); do got+="$(code -A 'Mozilla/5.0' --resolve php.test:80:127.0.0.1 http://php.test/index.php) "; done
[[ "$got" == *429* ]] || fail "CC limit not enforced: $got"
api PUT /protect/sites '{"items":{"php.test":{"on":true}}}' >/dev/null
body="$(python3 -c "import sys,json; s=json.loads(sys.argv[1])['settings']; s['rules_on']=False; print(json.dumps(s))" "$cur")"
api PUT /protect/settings "$body" >/dev/null
sleep 11 # the CC window
[[ "$(code --resolve php.test:80:127.0.0.1 http://php.test/xmlrpc.php)" != 403 ]] || fail "dedicated rules still on"
pass "website protection: dedicated rules, custom rule, scrapers, CC, blocked log"

# ---------- coalesced protection updates do not create proxy workers ----------
proxy_pids() { docker exec "$1" sh -c 'for p in /proc/[0-9]*; do [ "$(cat "$p/comm" 2>/dev/null)" = "$1" ] && basename "$p"; done | sort -n' sh "$2"; }
before_ha="$(proxy_pids lmcwhm-haproxy haproxy)"
before_ng="$(proxy_pids lmcwhm-nginx nginx)"
for i in $(seq 1 8); do
  flag=false; (( i % 2 == 0 )) && flag=true
  api PUT /protect/sites "{\"items\":{\"php.test\":{\"on\":true,\"idc\":$flag}}}" > "/tmp/protect-action-$i.json" &
done
wait
action_id="$(python3 -c 'import glob,json; ids={json.load(open(p)).get("task_id") for p in glob.glob("/tmp/protect-action-*.json")}; assert len(ids)==1 and ids!={None}, ids; print(ids.pop())')"
[[ "$(api GET "/tasks/$action_id" | jget "['status']")" == success ]] || fail "coalesced protection task failed"
after_ha="$(proxy_pids lmcwhm-haproxy haproxy)"
after_ng="$(proxy_pids lmcwhm-nginx nginx)"
[[ "$before_ha" == "$after_ha" ]] || fail "protection updates created HAProxy workers: $before_ha -> $after_ha"
[[ "$before_ng" == "$after_ng" ]] || fail "protection updates reloaded nginx: $before_ng -> $after_ng"
api PUT /protect/sites '{"items":{"php.test":{"on":true}}}' >/dev/null
rm -f /tmp/protect-action-*.json
pass "concurrent protection changes share one task and do not reload the proxies"

# ---------- rule levels, detect-only, custom status and error page; menu ----------
cur="$(api GET /protect/settings)"
body="$(python3 -c "import sys,json; s=json.loads(sys.argv[1])['settings']; s['rules_on']=True; print(json.dumps(s))" "$cur")"
api PUT /protect/settings "$body" >/dev/null
LVL="$(api POST /protect/rules '{"name":"level 2","enabled":true,"match_all":true,"level":2,"status":410,"conditions":[{"field":"path","op":"prefix","values":["/lvl2"]}]}' | jget "['id']")"
DET="$(api POST /protect/rules '{"name":"probe","enabled":true,"match_all":true,"action":"detect","conditions":[{"field":"ua","op":"contains","values":["probe-detect"]}]}' | jget "['code']")"
[[ "$(code --resolve php.test:80:127.0.0.1 http://php.test/lvl2)" != 410 ]] || fail "level 2 rule ran at paranoia level 1"
waf="$(api GET /waf | python3 -c "import sys,json; s=json.load(sys.stdin)['settings']; s['paranoia']=2; print(json.dumps(s))")"
wait_task "$(api PUT /waf "$waf" | jget "['task_id']")"
lvl_code=""
for _ in $(seq 1 10); do
  lvl_code="$(code --resolve php.test:80:127.0.0.1 http://php.test/lvl2)"
  [[ "$lvl_code" == 410 ]] && break
  sleep 0.5
done
[[ "$lvl_code" == 410 ]] || fail "level 2 rule (status 410) did not run at paranoia level 2: $lvl_code"
[[ "$(code -A 'probe-detect/1' --resolve php.test:80:127.0.0.1 http://php.test/index.php)" == 200 ]] || fail "detect-only rule blocked"
sleep 1
for _ in $(seq 1 20); do
  api GET '/security/events?site=php.test&action=detected' | grep -q "\"rule\":\"$DET\"" && break
  sleep 2
done
api GET '/security/events?site=php.test&action=detected' | grep -q "\"rule\":\"$DET\"" || fail "detection not in the log: $(api GET '/security/events?site=php.test' | head -c 400)"
api GET '/security/events?site=php.test&source=rule' | grep -q '"status":410' || fail "blocked event with status 410 missing"
# A custom 403 page with SSI placeholders answers edge refusals.
PG="$(api POST /errpages '{"name":"e2e","html":"<p>E2E-PAGE <!--# echo var=\"status\" --> <!--# echo var=\"lmcwhm_block_reason\" --></p>"}' | jget "['id']")"
api PUT /errpages/mapping "{\"global\":{\"403\":$PG}}" >/dev/null
page="$(curl -s --resolve php.test:80:127.0.0.1 http://php.test/xmlrpc.php)"
[[ "$page" == *"E2E-PAGE 403 rule-wp-1002"* ]] || fail "custom 403 page: $page"
[[ "$(api PUT /errpages/mapping '{"global":{"200":1}}' | jget "['code']")" == errpages.invalid_mapping ]] || fail "status 200 mapped"
[[ "$(api POST "/errpages/$PG/delete" | jget "['code']")" == errpages.in_use ]] || fail "page in use deleted"
api PUT /errpages/mapping '{"global":{}}' >/dev/null
api POST "/errpages/$PG/delete" >/dev/null
api POST "/protect/rules/$LVL/delete" >/dev/null
for id in $(api GET /protect/rules | python3 -c "import sys,json; print(' '.join(str(r['id']) for r in json.load(sys.stdin)['rules'] if not r['builtin']))"); do api POST "/protect/rules/$id/delete" >/dev/null; done
waf="$(api GET /waf | python3 -c "import sys,json; s=json.load(sys.stdin)['settings']; s['paranoia']=1; print(json.dumps(s))")"
wait_task "$(api PUT /waf "$waf" | jget "['task_id']")"
body="$(python3 -c "import sys,json; s=json.loads(sys.argv[1])['settings']; s['rules_on']=False; print(json.dumps(s))" "$cur")"
api PUT /protect/settings "$body" >/dev/null
[[ "$(api PUT /ui/menu '{"order":["security"],"hidden":["settings"]}' | jget "['code']")" == settings.invalid_menu ]] || fail "settings could be hidden"
api PUT /ui/menu '{"order":["security","home"],"hidden":["mail"]}' | grep -q '"hidden":\["mail"\]' || fail "save menu"
api PUT /ui/menu '{"order":[],"hidden":[]}' >/dev/null
pass "rule levels, detect-only rules, refusal status, custom error page, menu settings"

# ---------- reviewed HTTP custom rules on the real proxy stack ----------
CR_PAGE_ONE="$(api POST /errpages '{"name":"Custom rule one","html":"<p>CUSTOM-RULE-ONE</p>"}' | jget "['id']")"
CR_PAGE_TWO="$(api POST /errpages '{"name":"Custom rule two","html":"<p>CUSTOM-RULE-TWO</p>"}' | jget "['id']")"
cr_current="$(api GET /customrules)"
cr_input="$(python3 - "$cr_current" "$CR_PAGE_ONE" "$CR_PAGE_TWO" <<'PYCR'
import json,sys
current=json.loads(sys.argv[1])
def rule(id,when,page=0,action='block'):
    return dict(id=id,name=id,enabled=True,sites=['php.test'],mode='enforce',
                action=action,status=403,page_id=page,when=when)
rules=[rule('ci_uri',dict(field='uri',op='equals',values=['/index.php?custom=one']),int(sys.argv[2])),
       rule('ci_cookie',dict(field='cookie',cookie_name='custom_session',op='equals',values=['deny']),int(sys.argv[3])),
       rule('ci_regex',dict(field='uri',op='regex',value_syntax='cloudflare',values=[r'r"^/index\.php\?number=\d+$"']),int(sys.argv[2]))]
print(json.dumps(dict(version=current['version'],ruleset=dict(rules=rules,lists=[]))))
PYCR
)"
cr_preview="$(api POST /customrules/preview "$cr_input")"
cr_input="$(python3 -c "import sys,json; d=json.loads(sys.argv[1]); d['review_token']=json.loads(sys.argv[2])['review_token']; print(json.dumps(d))" "$cr_input" "$cr_preview")"
cr_saved="$(api PUT /customrules "$cr_input")"
[[ "$(jget "['applied']" <<<"$cr_saved")" == True ]] || fail "custom rules were not applied: $cr_saved"
[[ "$(code -A Mozilla --resolve php.test:80:127.0.0.1 'http://php.test/index.php?custom=one')" == 403 ]] || fail "URI custom rule status"
[[ "$(curl -s -A Mozilla --resolve php.test:80:127.0.0.1 'http://php.test/index.php?custom=one')" == *CUSTOM-RULE-ONE* ]] || fail "URI custom rule page"
[[ "$(curl -s -A Mozilla -H 'Cookie: custom_session=deny' --resolve www.php.test:80:127.0.0.1 http://www.php.test/index.php)" == *CUSTOM-RULE-TWO* ]] || fail "cookie custom rule / alias page"
[[ "$(code -A Mozilla -H 'Cookie: other_custom_session=deny' --resolve php.test:80:127.0.0.1 http://php.test/index.php)" == 200 ]] || fail "cookie condition matched a different name"
[[ "$(code -A Mozilla --resolve php.test:80:127.0.0.1 'http://php.test/index.php?number=123')" == 403 ]] || fail "raw regex custom rule"
[[ "$(code -A Mozilla --resolve php.test:80:127.0.0.1 'http://php.test/index.php?number=abc')" == 200 ]] || fail "raw regex custom rule false match"
[[ "$(api POST "/errpages/$CR_PAGE_ONE/delete" | jget "['code']")" == errpages.in_use ]] || fail "rule-dependent page deleted"
[[ "$(api PUT /customrules "$cr_input" | jget "['code']")" == customrules.changed ]] || fail "stale custom rules write accepted"
# Restore the previous document through a fresh review before later tests.
cr_restore="$(python3 -c "import sys,json; old=json.loads(sys.argv[1]); now=json.loads(sys.argv[2]); print(json.dumps(dict(ruleset=old['ruleset'],version=now['version'])))" "$cr_current" "$cr_saved")"
cr_preview="$(api POST /customrules/preview "$cr_restore")"
cr_restore="$(python3 -c "import sys,json; d=json.loads(sys.argv[1]); d['review_token']=json.loads(sys.argv[2])['review_token']; print(json.dumps(d))" "$cr_restore" "$cr_preview")"
[[ "$(api PUT /customrules "$cr_restore" | jget "['applied']")" == True ]] || fail "custom rules restore not applied"
api POST "/errpages/$CR_PAGE_ONE/delete" >/dev/null
api POST "/errpages/$CR_PAGE_TWO/delete" >/dev/null
docker exec lmcwhm-haproxy haproxy -c -f /opt/lmcwhm/edge/haproxy.cfg 2>&1 | grep -i "warning\|alert" && fail "haproxy config has warnings (custom rules)"
pass "reviewed custom rules: URI, cookie, raw regex, independent 403 pages, alias, version and page guards"

# ---------- domain entries: link, redirect, port forwarding ----------
PHPID="$(site_id php.test)"
wait_task "$(api POST /sites "{\"domain\":\"link.test\",\"aliases\":[\"www.link.test\"],\"type\":\"proxy\",\"target\":\"link\",\"target_site\":$PHPID,\"ssl\":\"none\"}" | jget "['task_id']")"
[[ "$(get80 link.test /index.php)" == php-ok-8.3* ]] || fail "linked domain does not show the website: $(get80 link.test /index.php)"
[[ "$(get80 www.link.test /index.php)" == php-ok-8.3* ]] || fail "alias of a linked domain"
api GET /routes | python3 -c "import sys,json; r=[x for x in json.load(sys.stdin)['items'] if x['host']=='link.test'][0]; assert r['target']=='link' and r['target_name']=='php.test', r" || fail "route of the linked domain"
code="$(api POST "/sites/$PHPID/delete" '{"files":false}' | jget "['code']")"
[[ "$code" == site.linked ]] || fail "a linked website could be deleted: $code"
LID="$(site_id link.test)"
wait_task "$(api POST "/sites/$LID/target" '{"target":"redirect","redirect":"https://php.test/","redirect_code":308,"redirect_path":true}' | jget "['task_id']")"
loc="$(curl -s -o /dev/null -w '%{http_code} %{redirect_url}' --resolve link.test:80:127.0.0.1 'http://link.test/a/b?c=1')"
[[ "$loc" == "308 https://php.test/a/b?c=1" ]] || fail "redirect target: $loc"
[[ "$(api POST "/sites/$LID/target" '{"target":"redirect","redirect":"https://x.test/a;b"}' | jget "['code']")" == site.invalid_redirect ]] || fail "unsafe redirect accepted"
wait_task "$(api POST "/sites/$LID/target" '{"target":"url","proxy_target":"http://127.0.0.1:8080"}' | jget "['task_id']")"
api GET "/sites/$LID/vhost" | grep -q 'proxy_pass http://127.0.0.1:8080' || fail "url target not proxied: $(api GET "/sites/$LID/vhost")"
wait_task "$(api POST "/sites/$LID/delete" '{"files":false,"dns":false}' | jget "['task_id']")"
pass "domain entries: link to a website, redirect, retarget, linked website kept"

if command -v nft >/dev/null; then
  docker pull -q busybox >/dev/null
  FID="$(api POST /forwards '{"proto":"tcp","listen":18222,"target_port":80,"enabled":true,"remark":"e2e"}' | jget "['id']")"
  [[ -n "$FID" && "$FID" != None ]] || fail "add port forward: $(api POST /forwards '{"proto":"tcp","listen":18222,"target_port":80,"enabled":true}')"
  nft list table inet lmcwhm_fwd | grep -q 'tcp dport 18222 counter packets [0-9]* bytes [0-9]* redirect to :80' || fail "forward rule: $(nft list table inet lmcwhm_fwd)"
  out="$(docker run --rm busybox wget -T 5 -qO- --header 'Host: php.test' http://172.17.0.1:18222/index.php 2>&1 || true)"
  [[ "$out" == php-ok-8.3* ]] || fail "port forward 18222 -> 80: $out"
  [[ "$(api POST /forwards '{"proto":"tcp","listen":443,"target_port":8443,"enabled":true}' | jget "['code']")" == fw.forward_port_taken ]] || fail "forward on 443 accepted"
  api POST "/forwards/$FID/delete" >/dev/null
  ! nft list table inet lmcwhm_fwd >/dev/null 2>&1 || fail "forward table kept"
  pass "port forwarding (TCP) through nftables"
fi

# ---------- static site + custom certificate (SNI selection) ----------
wait_task "$(api POST /sites '{"domain":"static.test","type":"static","ssl":"none"}' | jget "['task_id']")"
[[ "$(get80 static.test)" == *"Site created by lmcwhm"* ]] || fail "static default page"
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -days 30 -subj "/CN=static.test" \
  -addext "subjectAltName=DNS:static.test" -keyout /tmp/s.key -out /tmp/s.crt 2>/dev/null
SID="$(site_id static.test)"
body="$(python3 -c "import json; print(json.dumps({'cert':open('/tmp/s.crt').read(),'key':open('/tmp/s.key').read()}))")"
[[ "$(api POST "/sites/$SID/ssl/upload" "$body" | jget "['ok']")" == True ]] || fail "upload cert"
issuer static.test | grep -q "CN *= *static.test" || fail "SNI static.test did not get its certificate"
issuer php.test | grep -q "lmcwhm" || fail "SNI php.test should get the default certificate"
pass "SNI picks the per-site certificate"

wait_task "$(api PATCH "/sites/$SID" '{"force_https":true}' | jget "['task_id']")"
loc="$(curl -s -o /dev/null -w '%{http_code} %{redirect_url}' --resolve static.test:80:127.0.0.1 http://static.test/x)"
[[ "$loc" == "301 https://static.test/x" ]] || fail "force https: $loc"
pass "force HTTPS redirect"

# The ACME challenge path must reach the panel's responder over HTTPS too
# (validators follow Cloudflare's HTTP->HTTPS redirect).
[[ "$(get443 static.test /.well-known/acme-challenge/nope)" == "404 page not found" ]] || fail "acme path over https not routed to responder"
pass "ACME challenge path routed on HTTPS"

# ---------- website settings like aaPanel ----------
wait_fail() { # task_id: the task must fail
  for _ in $(seq 1 300); do
    st="$(api GET "/tasks/$1" | jget "['status']")"
    [[ "$st" == running ]] || { [[ "$st" != success ]] || fail "task $1 should have failed"; return; }
    sleep 1
  done
  fail "task $1 timed out"
}
adv_with() { # python expression on the site's advanced settings "a" -> PATCH body
  api GET "/sites/$PID" | python3 -c "import sys,json; a=json.load(sys.stdin)['advanced']; $1; print(json.dumps({'advanced':a}))"
}
PID="$(site_id php.test)"
R=/www/wwwroot/php.test
mkdir -p "$R/blog" "$R/pub"
echo blog-ok > "$R/blog/index.html"; echo home-ok > "$R/home.html"; echo pub-ok > "$R/pub/index.html"
chown -R 33:33 "$R"
# Rewrite rules replace "location /"; the WordPress template sends pretty links to index.php.
wait_task "$(api PATCH "/sites/$PID" '{"rewrite":"location / {\n    return 418;\n}"}' | jget "['task_id']")"
[[ "$(code --resolve php.test:80:127.0.0.1 http://php.test/hello-world/)" == 418 ]] || fail "custom rewrite"
WP="$(api GET /sites/rewrites | jget "['builtin']['wordpress']")"
wait_task "$(api PATCH "/sites/$PID" "$(python3 -c 'import sys,json; print(json.dumps({"rewrite": sys.argv[1]}))' "$WP")" | jget "['task_id']")"
[[ "$(get80 php.test /hello-world/)" == php-ok-8.3* ]] || fail "wordpress rewrite: $(get80 php.test /hello-world/)"
# Index files and custom directives.
wait_task "$(api PATCH "/sites/$PID" '{"index_files":["home.html","index.html"],"custom_conf":"add_header X-Lmcwhm-Test custom-ok always;"}' | jget "['task_id']")"
[[ "$(get80 php.test /)" == home-ok ]] || fail "index files: $(get80 php.test /)"
curl -sI --resolve php.test:80:127.0.0.1 http://php.test/home.html | grep -qi "x-lmcwhm-test: custom-ok" || fail "custom directives not applied"
# nginx refuses a broken directive: the task fails, the site keeps working and the old config stays.
wait_fail "$(api PATCH "/sites/$PID" '{"custom_conf":"add_header;"}' | jget "['task_id']")"
[[ "$(get80 php.test /)" == home-ok ]] || fail "site broken by a refused directive"
api GET "/sites/$PID" | grep -q 'X-Lmcwhm-Test' || fail "refused directive was stored"
# Run directory.
wait_task "$(api PATCH "/sites/$PID" '{"run_dir":"/pub"}' | jget "['task_id']")"
[[ "$(get80 php.test /)" == pub-ok ]] || fail "run directory: $(get80 php.test /)"
wait_task "$(api PATCH "/sites/$PID" '{"run_dir":"","rewrite":"","custom_conf":""}' | jget "['task_id']")"
# Password for the site; hashes never reach the browser.
wait_task "$(api PATCH "/sites/$PID" "$(adv_with "a['basic_auth']={'user':'boss','password':'s3cret'}")" | jget "['task_id']")"
[[ "$(code --resolve php.test:80:127.0.0.1 http://php.test/)" == 401 ]] || fail "basic auth not asked"
[[ "$(curl -s -u boss:s3cret --resolve php.test:80:127.0.0.1 http://php.test/)" == home-ok ]] || fail "basic auth password refused"
api GET "/sites/$PID" | grep -q SSHA && fail "password hash sent to the browser"
# Saving other settings keeps the stored password.
wait_task "$(api PATCH "/sites/$PID" "$(adv_with "a['limit_rate_kb']=2048")" | jget "['task_id']")"
[[ "$(curl -s -u boss:s3cret --resolve php.test:80:127.0.0.1 http://php.test/)" == home-ok ]] || fail "password lost on save"
wait_task "$(api PATCH "/sites/$PID" "$(adv_with "a['basic_auth']=None; a['limit_rate_kb']=0")" | jget "['task_id']")"
# Reverse proxy for a path.
mkdir -p /tmp/upstream/api && echo proxied-ok > /tmp/upstream/api/x.txt
(cd /tmp/upstream && python3 -m http.server 18081 --bind 127.0.0.1 >/dev/null 2>&1 &)
sleep 1
wait_task "$(api PATCH "/sites/$PID" "$(adv_with "a['proxies']=[{'name':'api','path':'/api/','target':'http://127.0.0.1:18081','host':'','enabled':True}]")" | jget "['task_id']")"
[[ "$(get80 php.test /api/x.txt)" == proxied-ok ]] || fail "path reverse proxy: $(get80 php.test /api/x.txt)"
wait_task "$(api PATCH "/sites/$PID" "$(adv_with "a['proxies']=[]")" | jget "['task_id']")"
# Subdirectory binding: blog.test serves php.test/blog.
wait_task "$(api POST /sites "{\"domain\":\"blog.test\",\"type\":\"proxy\",\"target\":\"link\",\"target_site\":$PID,\"target_subdir\":\"/blog\",\"ssl\":\"none\"}" | jget "['task_id']")"
[[ "$(get80 blog.test /)" == blog-ok ]] || fail "subdirectory binding: $(get80 blog.test /)"
wait_task "$(api POST "/sites/$(site_id blog.test)/delete" '{}' | jget "['task_id']")"
# Stopped: 404, or an error page (503).
wait_task "$(api POST /sites/batch "{\"ids\":[$PID],\"action\":\"stop\",\"stop_mode\":\"404\"}" | jget "['task_id']")"
[[ "$(code --resolve php.test:80:127.0.0.1 http://php.test/)" == 404 ]] || fail "stopped site not 404"
PAGE="$(api GET /errpages | python3 -c "import sys,json; print([p['id'] for p in json.load(sys.stdin)['pages'] if p['code']=='maintenance'][0])")"
wait_task "$(api POST /sites/batch "{\"ids\":[$PID],\"action\":\"stop\",\"stop_mode\":\"page\",\"stop_page\":$PAGE}" | jget "['task_id']")"
[[ "$(code --resolve php.test:80:127.0.0.1 http://php.test/)" == 503 ]] || fail "stopped site with a page not 503"
get80 php.test / | grep -q "503" || fail "stop page not served: $(get80 php.test /)"
# Per-site maintenance HTML and literal real-IP exceptions (this runner connects directly).
wait_task "$(api PATCH "/sites/$PID" '{"stop_mode":"custom","stop_html":"<!doctype html><h1>site-specific-pause</h1>","stop_allow_ips":["198.51.100.77"]}' | jget "['task_id']")"
get80 php.test / | grep -q site-specific-pause || fail "per-site pause HTML missing"
[[ "$(code -H 'X-Forwarded-For: 198.51.100.77' -H 'CF-Connecting-IP: 198.51.100.77' --resolve php.test:80:127.0.0.1 http://php.test/index.php)" == 503 ]] || fail "untrusted address header bypassed pause"
# Only a configured immediate proxy may supply the exception visitor address.
api PUT /firewall/cdn '{"ranges":["127.0.0.1"],"headers":[{"name":"X-Pause-Client"}]}' >/dev/null
[[ "$(curl -s -H 'X-Pause-Client: 198.51.100.77' --resolve php.test:80:127.0.0.1 http://php.test/)" == home-ok ]] || fail "trusted proxy visitor exception refused"
[[ "$(code -H 'X-Pause-Client: 198.51.100.78' --resolve php.test:80:127.0.0.1 http://php.test/)" == 503 ]] || fail "non-exception proxy visitor bypassed pause"
wait_task "$(api PATCH "/sites/$PID" "$(adv_with "a['deny_ips']=['198.51.100.77']")" | jget "['task_id']")"
[[ "$(code -H 'X-Pause-Client: 198.51.100.77' --resolve php.test:80:127.0.0.1 http://php.test/)" == 403 ]] || fail "pause exception bypassed website access rules"
wait_task "$(api PATCH "/sites/$PID" "$(adv_with "a['deny_ips']=[]")" | jget "['task_id']")"
api PUT /firewall/cdn '{"ranges":[],"headers":[]}' >/dev/null
wait_task "$(api PATCH "/sites/$PID" '{"stop_allow_ips":["127.0.0.1"]}' | jget "['task_id']")"
[[ "$(get80 php.test /)" == home-ok ]] || fail "pause exception did not retain normal website"
curl -sI --resolve php.test:80:127.0.0.1 http://php.test/ | grep -qi 'Cache-Control: private, no-store' || fail "pause exception content cacheable"
wait_task "$(api PATCH "/sites/$PID" '{"stop_allow_ips":[]}' | jget "['task_id']")"
[[ "$(code --resolve php.test:80:127.0.0.1 http://php.test/)" == 503 ]] || fail "cleared pause exception still active"
wait_task "$(api POST /sites/batch "{\"ids\":[$PID],\"action\":\"start\"}" | jget "['task_id']")"
[[ "$(get80 php.test /)" == home-ok ]] || fail "started again"
# Expiry: the daily task stops an expired site.
wait_task "$(api PATCH "/sites/$PID" "{\"expires_at\":$(( $(date +%s) - 60 ))}" | jget "['task_id']")"
JOB="$(api GET /cron | python3 -c "import sys,json; print([j['id'] for j in json.load(sys.stdin)['items'] if j['command']=='site_expiry'][0])")"
api POST "/cron/$JOB/run" >/dev/null
for _ in $(seq 1 30); do api GET "/sites/$PID" | grep -q '"stopped":true' && break; sleep 1; done
api GET "/sites/$PID" | grep -q '"stopped":true' || fail "expired site not stopped"
wait_task "$(api POST /sites/batch "{\"ids\":[$PID],\"action\":\"start\"}" | jget "['task_id']")"
api GET "/sites/$PID" | grep -q '"expires_at":0' || fail "starting an expired site keeps the expiry"
wait_task "$(api PATCH "/sites/$PID" '{"index_files":[]}' | jget "['task_id']")"
pass "website settings: rewrite, index, custom config, run directory, password, path proxy, subdirectory, stop modes, expiry"

# ---------- file manager extras ----------
touch /www/wwwroot/php.test/wp-config.php
api PUT /files/remark '{"path":"/www/wwwroot/php.test/home.html","remark":"首頁"}' >/dev/null
api POST /files/rename '{"from":"/www/wwwroot/php.test/home.html","to":"/www/wwwroot/php.test/home2.html"}' >/dev/null
api GET '/files/list?path=/www/wwwroot/php.test' | python3 -c "
import sys,json; it={i['name']:i for i in json.load(sys.stdin)['items']}
assert it['home2.html'].get('remark')=='首頁', it['home2.html']
assert it['blog'].get('auto') is None and it['wp-config.php']['auto']['code']=='wp_config', it['wp-config.php']" || fail "remarks"
api GET '/files/list?path=/www/wwwroot' | grep -q '"code":"site_root","arg":"php.test"' || fail "website root remark"
[[ "$(api GET '/files/size?path=/www/wwwroot/php.test/blog' | jget "['size']")" == 8 ]] || fail "folder size"
F=/www/wwwroot/php.test/edit.txt
api PUT /files/write "{\"path\":\"$F\",\"content\":\"v1\"}" >/dev/null
api PUT /files/write "{\"path\":\"$F\",\"content\":\"v2\"}" >/dev/null
V="$(api GET "/files/history?path=$F" | jget "['items'][0]['id']")"
api POST /files/history/restore "{\"path\":\"$F\",\"id\":\"$V\"}" >/dev/null
[[ "$(cat $F)" == v1 ]] || fail "history restore"
# Chunked upload resumes from the size on the server; a folder upload creates its directories.
head -c 3000 /dev/urandom > /tmp/up.bin
head -c 1000 /tmp/up.bin | curl -sk -b "$JAR" -H "X-CSRF-Token: $CSRF" --data-binary @- "$P/api/v1/files/upload?path=/www/wwwroot/php.test/new/dir/up.bin&offset=0" >/dev/null
OFF="$(api GET '/files/stat?path=/www/wwwroot/php.test/new/dir/up.bin' | jget "['size']")"
tail -c +$((OFF + 1)) /tmp/up.bin | curl -sk -b "$JAR" -H "X-CSRF-Token: $CSRF" --data-binary @- "$P/api/v1/files/upload?path=/www/wwwroot/php.test/new/dir/up.bin&offset=$OFF&last=1" >/dev/null
cmp -s /tmp/up.bin /www/wwwroot/php.test/new/dir/up.bin || fail "resumed upload differs"
# With the recycle bin off, deleting removes at once.
api PUT /files/trash/settings '{"enabled":false,"db":true}' >/dev/null
api POST /files/delete '{"paths":["/www/wwwroot/php.test/new"]}' >/dev/null
[[ ! -e /www/wwwroot/php.test/new ]] || fail "delete with the bin off"
api GET /files/trash | grep -q '/www/wwwroot/php.test/new' && fail "deleted with the bin off but kept in it"
api PUT /files/trash/settings '{"enabled":true,"db":true}' >/dev/null
rm -f "$F" /www/wwwroot/php.test/home2.html /www/wwwroot/php.test/wp-config.php
pass "file manager: remarks, sizes, editor history, resumable and folder upload, recycle bin switch"

# ---------- switch PHP version, stop, delete ----------
PID="$(site_id php.test)"
wait_task "$(api PATCH "/sites/$PID" '{"php_version":"8.2"}' | jget "['task_id']")"
[[ "$(get80 php.test /index.php)" == php-ok-8.2* ]] || fail "php switch to 8.2"
pass "switch PHP 8.3 -> 8.2"

wait_task "$(api PATCH "/sites/$PID" '{"stopped":true,"stop_mode":"404"}' | jget "['task_id']")"
[[ "$(curl -s -o /dev/null -w '%{http_code}' --resolve php.test:80:127.0.0.1 http://php.test/)" == 404 ]] || fail "stopped site"
wait_task "$(api PATCH "/sites/$PID" '{"stopped":false}' | jget "['task_id']")"
pass "stop / start site"

wait_task "$(api POST "/sites/$SID/delete" '{"files":true}' | jget "['task_id']")"
[[ ! -d /www/wwwroot/static.test ]] || fail "files not deleted"
[[ "$(curl -s -o /dev/null -w '%{http_code}' --resolve static.test:80:127.0.0.1 http://static.test/)" == 404 ]] || fail "deleted site still served"
pass "delete site"

# ---------- ACME HTTP-01 against Pebble ----------
cat > /tmp/pebble.json <<'EOF'
{"pebble":{"listenAddress":"0.0.0.0:14000","managementListenAddress":"0.0.0.0:15000",
 "certificate":"test/certs/localhost/cert.pem","privateKey":"test/certs/localhost/key.pem",
 "httpPort":80,"tlsPort":443,"ocspResponderURL":"","externalAccountBindingRequired":false}}
EOF
docker run -d --name challtestsrv --network host ghcr.io/letsencrypt/pebble-challtestsrv:latest \
  -defaultIPv4 127.0.0.1 -defaultIPv6 "" >/dev/null
docker run -d --name pebble --network host -e PEBBLE_VA_NOSLEEP=1 -e PEBBLE_WFE_NONCEREJECT=0 \
  -v /tmp/pebble.json:/config.json:ro ghcr.io/letsencrypt/pebble:latest -config /config.json -dnsserver 127.0.0.1:8053 >/dev/null
curl -fsSL https://raw.githubusercontent.com/letsencrypt/pebble/main/test/certs/pebble.minica.pem -o /opt/lmcwhm/pebble.pem
mkdir -p /etc/systemd/system/lmcwhm.service.d
printf '[Service]\nEnvironment=LEGO_CA_CERTIFICATES=/opt/lmcwhm/pebble.pem\n' > /etc/systemd/system/lmcwhm.service.d/pebble.conf
systemctl daemon-reload && systemctl restart lmcwhm
for _ in $(seq 1 30); do curl -sk -o /dev/null "$P/" && break; sleep 1; done
for _ in $(seq 1 30); do curl -sk -o /dev/null https://localhost:14000/dir && break; sleep 1; done
for _ in $(seq 1 30); do dig +short @127.0.0.1 -p 8053 acme.test 2>/dev/null | grep -q 127.0.0.1 && break; sleep 1; done
dig +short @127.0.0.1 -p 8053 acme.test | grep -q 127.0.0.1 || { docker logs challtestsrv; fail "challtestsrv DNS not answering"; }
curl -sk -c "$JAR" -o /dev/null "$P/console"
CSRF="$(curl -sk -b "$JAR" -c "$JAR" -X POST "$P/api/v1/auth/login" -d '{"username":"admin","password":"Passw0rd1"}' | jget "['csrf']")"

api PUT /web/config '{"acme_email":"test@example.com","acme_ca":"custom","acme_directory":"https://localhost:14000/dir"}' >/dev/null
wait_task "$(api POST /sites '{"domain":"acme.test","type":"static","ssl":"http","force_https":true}' | jget "['task_id']")"
api GET "/sites/$(site_id acme.test)" | grep -q '"cert_issuer":"Pebble' || fail "certificate not issued: $(api GET "/sites/$(site_id acme.test)")"
issuer acme.test | grep -qi "pebble" || fail "edge does not serve the Pebble certificate"
[[ "$(curl -s -o /dev/null -w '%{http_code}' --resolve acme.test:80:127.0.0.1 http://acme.test/)" == 301 ]] || fail "acme.test not redirected to https"
pass "ACME HTTP-01 certificate issued and served"

# ---------- panel restart regenerates the stack ----------
rm -f /opt/lmcwhm/web/nginx/conf.d/acme.test.conf
systemctl restart lmcwhm
for _ in $(seq 1 30); do [[ -f /opt/lmcwhm/web/nginx/conf.d/acme.test.conf ]] && break; sleep 1; done
[[ -f /opt/lmcwhm/web/nginx/conf.d/acme.test.conf ]] || fail "config not regenerated on boot"
pass "configs regenerated from database on restart"

# ---------- website gRPC (HTTP/2 to the backend) ----------
docker run -d --name grpcbin --network host moul/grpcbin >/dev/null # plain gRPC on :9000
grpc() { docker run --rm --network host fullstorydev/grpcurl:latest -max-time 20 -insecure -servername grpc.test -authority grpc.test "$@"; }
code="$(api POST /sites '{"domain":"grpc.test","type":"proxy","proxy_target":"grpc://127.0.0.1:9000","ssl":"http"}' | jget ".get('code','')")"
[[ "$code" == site.grpc_off ]] || fail "gRPC target accepted while switched off: $code"
api PUT /settings '{"site_grpc":true}' | grep -q '"site_grpc":true' || fail "turn website gRPC on"
code="$(api POST /sites '{"domain":"grpc.test","type":"proxy","proxy_target":"grpc://127.0.0.1:9000","ssl":"none"}' | jget ".get('code','')")"
[[ "$code" == site.grpc_no_ssl ]] || fail "gRPC target accepted without HTTPS: $code"
wait_task "$(api POST /sites '{"domain":"grpc.test","type":"proxy","proxy_target":"grpc://127.0.0.1:9000","ssl":"http"}' | jget "['task_id']")"
docker exec lmcwhm-haproxy haproxy -c -f /opt/lmcwhm/edge/haproxy.cfg 2>&1 | grep -i "warning\|alert" && fail "haproxy config has warnings (gRPC)"
for _ in $(seq 1 20); do grpc 127.0.0.1:443 list 2>/dev/null | grep -q grpcbin.GRPCBin && break; sleep 1; done
grpc 127.0.0.1:443 list | grep -q grpcbin.GRPCBin || fail "gRPC reflection through the edge: $(grpc 127.0.0.1:443 list 2>&1 | tail -3 || true)"
out="$(grpc -d '{"f_string":"hello-grpc"}' 127.0.0.1:443 grpcbin.GRPCBin/DummyUnary 2>&1 || true)"
[[ "$out" == *hello-grpc* ]] || fail "unary call: $out"
n="$(grpc -d '{"f_string":"s"}' 127.0.0.1:443 grpcbin.GRPCBin/DummyServerStream 2>/dev/null | grep -c '"fString"' || true)"
[[ "$n" -ge 2 ]] || fail "server streaming: $n messages"
c="$(code -k --resolve acme.test:443:127.0.0.1 https://acme.test/)"
[[ "$c" != 000 && "$c" -lt 500 ]] || fail "HTTP site broken by gRPC ($c)"
grep -q 'grpc-status=0' /www/wwwlogs/grpc.test.log || fail "gRPC result not logged"
# The edge lists refuse calls by method (URL) and client (User-Agent).
api POST /firewall/patterns '{"kind":"url","list":"block","match":"prefix","value":"/grpcbin.GRPCBin/DummyUnary","enabled":true}' >/dev/null
out="$(grpc -d '{}' 127.0.0.1:443 grpcbin.GRPCBin/DummyUnary 2>&1 || true)"
[[ "$out" == *PermissionDenied* ]] || fail "blocked method not refused: $out"
grpc 127.0.0.1:443 list | grep -q grpcbin.GRPCBin || fail "other methods refused by a method block"
api POST /firewall/patterns/clear '{"kind":"url","list":"block"}' >/dev/null
# With the WAF on, gRPC domains bypass ModSecurity and calls still pass.
waf="$(api GET /waf | python3 -c "import sys,json; s=json.load(sys.stdin)['settings']; s['enabled']=True; s['engine']='On'; print(json.dumps(s))")"
wait_task "$(api PUT /waf "$waf" | jget "['task_id']")"
docker exec lmcwhm-nginx nginx -t 2>&1 | grep -q successful || fail "nginx -t with gRPC + WAF: $(docker exec lmcwhm-nginx nginx -t 2>&1 || true)"
grep -q 'modsecurity off;' /opt/lmcwhm/web/nginx/conf.d/grpc.test.conf || fail "gRPC vhost not exempt from ModSecurity"
for _ in $(seq 1 20); do grpc 127.0.0.1:443 list 2>/dev/null | grep -q grpcbin.GRPCBin && break; sleep 1; done
out="$(grpc -d '{"f_string":"waf-ok"}' 127.0.0.1:443 grpcbin.GRPCBin/DummyUnary 2>&1 || true)"
[[ "$out" == *waf-ok* ]] || fail "gRPC call refused by the WAF: $out"
waf="$(api GET /waf | python3 -c "import sys,json; s=json.load(sys.stdin)['settings']; s['enabled']=False; print(json.dumps(s))")"
wait_task "$(api PUT /waf "$waf" | jget "['task_id']")"
# gRPC cannot be switched off under a gRPC domain.
[[ "$(api PUT /settings '{"site_grpc":false}' | jget "['code']")" == settings.grpc_in_use ]] || fail "gRPC switched off under a gRPC domain"
pass "website gRPC: unary and streaming calls, method blocks, WAF"

# ---------- remarks ----------
GID="$(site_id grpc.test)"
api PATCH "/sites/$GID" '{"remark":"rpc backend"}' | grep -q '"ok":true' || fail "domain remark needs no task"
api GET "/sites/$GID" | grep -q '"remark":"rpc backend"' || fail "domain remark not stored"
J="$(api POST /cron '{"name":"remark job","remark":"first","type":"shell","schedule":"0 */6 * * *","command":"true","enabled":false,"timeout":60}' | jget "['id']")"
api PUT "/cron/$J/remark" '{"remark":"second"}' | grep -q '"ok":true' || fail "cron remark"
api GET /cron | python3 -c "import sys,json; j=[x for x in json.load(sys.stdin)['items'] if x['id']==$J][0]; assert j['remark']=='second' and j['schedule']=='0 */6 * * *', j" || fail "cron remark not stored"
api POST "/cron/$J/delete" >/dev/null
api PUT /docker/remark '{"kind":"container","name":"grpcbin","remark":"test service"}' | grep -q '"ok":true' || fail "container remark"
api GET /docker/containers | python3 -c "import sys,json; c=[x for x in json.load(sys.stdin)['items'] if x['name']=='grpcbin'][0]; assert c['remark']=='test service', c" || fail "container remark not listed"
wait_task "$(api POST "/sites/$GID/delete" '{"files":true}' | jget "['task_id']")"
api PUT /settings '{"site_grpc":false}' | grep -q '"site_grpc":false' || fail "turn website gRPC off"
api POST /docker/containers/grpcbin/remove >/dev/null
docker run -d --name grpcbin --network host moul/grpcbin >/dev/null
api GET /docker/containers | python3 -c "import sys,json; c=[x for x in json.load(sys.stdin)['items'] if x['name']=='grpcbin'][0]; assert c['remark']=='', c" || fail "a removed container's remark came back"
docker rm -f grpcbin >/dev/null
pass "remarks: domains, scheduled tasks, containers"
