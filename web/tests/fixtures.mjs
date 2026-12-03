export const user = {id:1,username:'reviewer',is_admin:true,enabled:true,totp_enabled:false,perms:[],sites:[]}
const now = Math.floor(Date.now()/1000)
const zero = Object.fromEntries(['t','requests','uv','bytes','s2xx','s3xx','s4xx','s5xx','spider','blocked','fake_spider','duration_us','max_duration_us','avg_ms','max_ms'].map(k=>[k,0]))
export const empty = {items:[],total:0,sites:[],containers:[],running:[],lines:[],log:'',keys:[],source:{},status:{},enabled:false,available:false,records:[],ports:[]}
export const fileItems = (dir) => [
  {name:'public',is_dir:true,size:0},
  {name:'index.php',is_dir:false,size:44},
  {name:'a-long-filename-with-中文-and-multiple-words-to-review-wrapping.txt',is_dir:false,size:2048},
  ...Array.from({length:18},(_,i)=>({name:`document-${String(i+1).padStart(2,'0')}.txt`,is_dir:false,size:1024+i})),
].map(f=>({...f,path:dir.replace(/\/$/,'')+'/'+f.name,mode:f.is_dir?'755':'644',owner:'www-data',group:'www-data',mtime:now,remark:'',link:''}))
const summary = Object.fromEntries(['sites','sites_stopped','ssl_expiring','databases','containers','running','cron_jobs','cron_failed','processes','procs_down','probes','probes_down','backups','last_backup','pv','uv','bandwidth','blocked_ips','alerts_24h'].map(k=>[k,0]))
export const fixtures = {
 '/public/meta':{alias:'lmcwhm',language:'en',version:'v0.28.3',logo_image:false,entry:''},
 '/ui/menu':{menu:{order:[],hidden:[]},keys:[]},'/web/ips':{ipv4:'203.0.113.10',ipv6:'2001:db8::10'},
 '/system/overview':{hostname:'review.example.test',platform:'Ubuntu 24.04',kernel:'6.8.0',arch:'amd64',uptime:200000,cpu_model:'Review CPU',cpu_cores:4,cpu_percent:12,per_core:[12,12,12,12],load:[0.4,0.3,0.2],mem_total:8589934592,mem_used:2147483648,swap_total:0,swap_used:0,disks:[{mount:'/',fs:'ext4',total:100e9,used:30e9}],net_sent:1e9,net_recv:2e9,nics:[],disk_io:[],sampled_at:now},
 '/system/summary':{...summary,risks:[],score:100},
 '/system/update':{current:'v0.28.3',latest:'v0.28.3',newer:false,notes:'',url:'',published_at:'',rollback:''},
 '/system/maintenance':{running:false,exit:0,version:'v0.28.3',log:''},
 '/web/status':{status:{installed:false,docker:false,services:[],php:[]}},'/web/config':{acme_email:'',acme_ca:'letsencrypt',php_versions:[],has_cf_token:false},
 '/sites/overview':{sites:{}},'/docker/status':{available:false,version:''},
 '/docker/overview':{containers:{total:0,running:0,stopped:0,paused:0},images:{total:0,size:0},volumes:{total:0,size:0},networks:{total:0},compose:{total:0},registries:{total:0}},
 '/backups/targets':{site:[],database:[],volume:[],dest:[]},'/backups/encryption':{enabled:false,key_available:false,key_fingerprint:''},
 '/ftp':{items:[],status:{running:false,installed:false,enabled:false}},'/mail':{status:{enabled:false,hostname:'',state:'',image:'',has_cert:false,domains:[],ports:[]},aliases:[]},
 '/logs/sources':{sites:[],containers:[]},'/ai/config':{model:'',effort:'',base_url:'',has_key:false,default_model:''},
 '/mcp/info':{tools:[],prompts:[],port:8888,tls:true},
 '/settings':{panel_alias:'lmcwhm',panel_port:8888,security_entry:'/console',ssl_mode:'selfsigned',allowed_ips:[],session_timeout:86400,login_max_fails:5,login_lock_mins:10,language:'en',timezone:'Asia/Hong_Kong',unauth_status:404,site_root:'/www/wwwroot',backup_dir:'/opt/lmcwhm/backup',basic_auth_user:'',bind_domain:''},
 '/files/trash/settings':{enabled:true,db:true},'/files/disk':{mount:'/',free:70e9,total:100e9},'/files/read':{content:'<?php\necho "Review fixture";\n'},
 '/toolbox/system':{hostname:'review',timezone:'Asia/Hong_Kong',timezones:['Asia/Hong_Kong','UTC'],dns:[],swap:{},ssh:{},ntp:true},
 '/settings/ssl':{mode:'selfsigned'},'/geoip/status':{available:false},
 '/openapi.json':{openapi:'3.0.3',info:{title:'lmcwhm',version:'v0.28.3'},paths:{}},
 '/security/overview':{firewall:{available:false,enabled:false,policy:'accept',rules:0,pending:false},ips:{block:0,allow:0,bans:0,patterns:0},lists:{trusted:0,blocking:0,enabled:0},cloud:{linode:false,cf:false,syncing:false,last_sync:0,errors:0},waf:{enabled:false,blocked:0},crowdsec:{installed:false,state:'',bans:0},scan:{score:0,at:0},malware:{at:0,state:'',findings:0,files:0},tamper:{rules:0,enabled:0,events:0}},
 '/security/traffic':{day:0,requests:0,blocked:0,bytes:0,ips:0,prev_requests:0,prev_blocked:0,prev_total:0,hours:[],status:[],browsers:[],os:[],countries:[],blocked_countries:[],blocked_ips:[]},
 '/security/live':{at:now,steps:[],qps:[],bps:[]},
 '/sitemonitor':{domain:'',from:now-86400,to:now,daily:false,total:zero,ips:0,avg_qps:0,live_qps:0,availability:100,error_rate:0,series:[],top:{url:[],ip:[],ref:[],spider:[],status:[]},countries:[],bots:[]},
 '/sitemonitor/live':{at:now,steps:[],qps:[],bps:[]},
}

// Security fixtures exercise real section and detail shapes without a live host.
const event = {time:now,ip:'2001:db8:1234:5678:90ab:cdef:1234:5678',host:'a-long-synthetic-hostname-for-security-detail.review.example.test',site:'review.example.test',method:'GET',uri:'/very-long-request-path/'+'segment-'.repeat(25),ua:'Synthetic browser '+'user-agent-'.repeat(30),status:403,action:'blocked',source:'waf',rule:'942100',message:'Synthetic SQL injection detection',severity:'critical',messages:[{id:'942100',severity:'critical',message:'Synthetic detection fixture',data:'request-data-'.repeat(80)}]}
Object.assign(fixtures, {
 '/firewall':{available:true,enabled:false,policy:'accept',ping:true,linode_firewall:0,linode_sync:false,linode_ports:false,cf_sync:false,has_linode_token:false,has_cf_token:false,pending:false,confirm_secs:60,protected_ports:[22,8888],live:'',last_sync:{at:0},rules:[]},
 '/firewall/ips/auto':{items:[],total:0,sources:{}},
 '/protect/sites':{sites:[],info:{rules_on:false,spiders:[],has_asn:false}},
 '/protect/settings':{settings:{rules_on:false,block_status:403,crawlers:[],idc:[]},idc_ranges:0},
 '/protect/rules':{rules:[]},
 '/waf':{settings:{enabled:false,engine:'DetectionOnly',paranoia:1,anomaly:5,disabled:[]},sites:[],image:'synthetic-review'},
 '/crowdsec':{installed:false,state:'',community:false,last_poll:0,bans:0,community_bans:0},
 '/malware/scans':{items:[],root:'/www/wwwroot'},
 '/tamper':{items:[],default_exts:['php'],default_exclude:[]},
 '/security/autoban':{scope:'site',mode:'observe',sites:{},enabled:false,window:5,threshold:10,ban_minutes:60,sources:['waf']},
 '/security/events':{items:[event],total:1,sources:{waf:1},actions:{blocked:1},top_ips:[],oldest:now},
 '/security/ip':{activity:{summary:{hits:0,bytes:0,errors:0,avg_ms:0},requests:[]},events:[]},
})

export const reviewSite = {id:7,domain:'review.example.test',aliases:[],type:'php',php_version:'8.4',root:'/www/wwwroot/review',stopped:false,force_https:false,hsts:false,ssl_mode:'none',ssl_challenge:'http',ssl_wildcard:false,cert_issuer:'',cert_not_after:0,cert_error:'',dns_managed:false,dns_proxied:false,remark:'',created_at:now,runtime_version:'',command:'',app_port:0,proxy_target:'',passthrough:false,target:'site',target_site:0,container:'',redirect:'',redirect_code:301,redirect_path:false,advanced:{}}
export const wordpressInfo = {version:'6.9',site_url:'https://review.example.test',core_updates:[],plugins:[{name:'review-plugin',title:'Review plugin',status:'unknown',version:'1.0',update:'unknown',update_version:''}],themes:[{name:'review-theme',title:'Review theme',status:'unknown',version:'1.0',update:'unknown',update_version:''}],file_edit:false,debug:false,admins:['reviewer'],warnings:['plugins_filesystem','themes_filesystem']}

fixtures['/firewall/policy'] = { exemptions: [], decisions: [], total: 0, limit: 50, apply: { kernel: {state:'inactive',desired:0,applied:0},edge:{state:'unknown',desired:0,applied:0},cloud:{state:'inactive',desired:0,applied:0} } }
fixtures['/firewall/history'] = {items:[],limit:50}
fixtures['/protect/sites/history'] = {items:[],limit:50}
fixtures['/settings/firewall-migration'] = {version:'synthetic',current:{login_scope:'ip',autoban_scope:'global',autoban_mode:'enforce'},proposed:{login_scope:'account_ip',autoban_scope:'site',autoban_mode:'observe'},address:{Peer:'192.0.2.1',Client:'198.51.100.7',known:true,source:'CF-Connecting-IP'},applied:false}
