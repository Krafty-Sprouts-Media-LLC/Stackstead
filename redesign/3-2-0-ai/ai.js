// 3.2.0: the AI acts, and asks first. One page (AI) with four tabs: Waiting for you, Connect,
// What it may do, What it did. The assistant's own suggestions use the same requests.
const URL32='https://panel.example.com/mcp'
const min32=60000
const ai32={fail:false,client:'claude-code',way:'signin',only:'changes',seq:10,off:new Set(['Run a command inside an app','Read data in a database']),
 on:true,
 clients:[
  {id:1,name:'Claude Code',icon:'terminal',where:'Kingsley’s laptop',how:'Signed in',can:'change',apps:'All my apps',logs:true,used:'4 min ago'},
  {id:2,name:'Claude',icon:'sparkle',where:'claude.ai',how:'Signed in',can:'change',apps:'All my apps',logs:false,used:'22 min ago'},
  {id:3,name:'Codex',icon:'terminal',where:'Build machine',how:'Key, ends 24 Mar 2027',can:'look',apps:'Telema',logs:true,used:'Yesterday'}],
 did:[
  {id:'d1',at:Date.now()-3*3600e3,by:'Claude Code',app:'teme',title:'Deployed Teme v2.8.2',ok:'Kingsley Felix',undo:'Go back to v2.8.1',kind:'change'},
  {id:'d2',at:Date.now()-3.1*3600e3,by:'Claude Code',app:'teme',title:'Looked at Teme’s status, last deploys and settings',kind:'look'},
  {id:'d3',at:Date.now()-20*3600e3,by:'Assistant',app:'bingegy',title:'Restarted Bingegy’s worker',ok:'Kingsley Felix',kind:'change'},
  {id:'d4',at:Date.now()-20.1*3600e3,by:'Assistant',app:'bingegy',title:'Looked at Bingegy’s errors in the last hour',kind:'look'},
  {id:'d5',at:Date.now()-26*3600e3,by:'Claude',app:'almanica',title:'Wanted to stop almanica’s web part',no:'Kingsley Felix',kind:'change'}],
 asks:[]}
const seeds32=()=>[
 {id:'q1',by:'Claude Code',app:'telema',at:Date.now()-4*min32,title:'Give Telema’s worker 1 GB of memory',
  why:'It ran out of memory 3 times today while working on list 2207. That job needs about 610 MB and the worker may use 512 MB.',
  rows:[['Worker memory','512 MB','1 GB']],
  effect:'Only the worker restarts, for a few seconds. The website stays online.',undo:'Set it back to 512 MB',
  steps:['Save the new limit','Restart the worker','Check that it is healthy'],done:'Gave Telema’s worker 1 GB of memory',
  apply(){const p=partOf(appOf('telema'),'worker');if(p){p.memLimit=1024;p.status='running'}S.fixed['p-oom']={text:'The worker now has 1 GB.'}},
  back(){const p=partOf(appOf('telema'),'worker');if(p)p.memLimit=512}},
 {id:'q2',by:'Claude',app:'',at:Date.now()-22*min32,title:'Put Happy online on test-01',
  why:'You asked: “Put my Happy repository online with a database.” It is one plan with 5 changes. You approve it once.',
  rows:[['New app','','Happy, from iamkingsleyf/Happy'],['Server','','test-01'],['New database','','PostgreSQL 18, 512 MB, backed up every night'],['Variables','','DATABASE_URL, SMTP_PASSWORD'],['Address','','happy.kraftysprouts.app']],
  secret:'SMTP_PASSWORD',
  effect:'Nothing you already run is touched. test-01 keeps 180 MB free.',undo:'',
  steps:['Create the app','Create the database','Save the variables','Add the address','Deploy and check that it answers'],done:'Put Happy online at happy.kraftysprouts.app'},
 {id:'q3',by:'Assistant',app:'countlytics',at:Date.now()-2*3600e3,title:'Give Countlytics’ PostgreSQL 1.5 GB',
  why:'It used 82 to 91% of its 1 GB every evening this week, and reports were slow at 19:00.',
  rows:[['PostgreSQL memory','1 GB','1.5 GB']],
  effect:'The database restarts. Countlytics cannot save for a few seconds.',undo:'Set it back to 1 GB',
  steps:['Save the new limit','Restart PostgreSQL','Check that Countlytics can reach it'],done:'Gave Countlytics’ PostgreSQL 1.5 GB',
  apply(){const p=partOf(appOf('countlytics'),'pg');if(p)p.memLimit=1536},back(){const p=partOf(appOf('countlytics'),'pg');if(p)p.memLimit=1024}},
 {id:'q4',by:'Claude Code',app:'bingegy',at:Date.now()-3*3600e3,title:'Restore Bingegy’s database from last night',
  why:'The import at 08:40 emptied the “reviews” table. Last night’s backup still has its 18,204 rows.',
  rows:[['Bingegy’s data','As it is now','As it was at 02:00 today']],careful:'Everything saved in Bingegy since 02:00 today will be replaced.',
  effect:'Bingegy shows its maintenance page for about 2 minutes. The present data is backed up first.',undo:'Put today’s data back',
  steps:['Back up the present data','Restore the 02:00 backup','Start Bingegy','Check that it answers'],done:'Restored Bingegy’s database from 02:00'}]
const more32=[
 ()=>({by:'Claude Code',app:'teme',title:'Add blog.temecms.com to Teme',why:'You asked for the blog on its own address. Its DNS already points to apps-01.',
  rows:[['New address','','blog.temecms.com'],['www.blog.temecms.com','','Not added']],effect:'Nothing restarts. The certificate takes about a minute.',undo:'Remove the address',steps:['Add the address','Get the certificate','Check that it opens'],done:'Added blog.temecms.com to Teme'}),
 ()=>({by:'Claude',app:'beleteye',title:'Take Beleteye back to version 9d21f0c',why:'Its last deploy answers with errors on 6% of visits. The version before had none.',
  rows:[['Live version','4c1e7b2','9d21f0c']],effect:'Visitors move over once the older version answers. The database is not changed.',undo:'Go forward to 4c1e7b2',steps:['Start 9d21f0c','Check that it is healthy','Move visitors over'],done:'Took Beleteye back to 9d21f0c'}),
 ()=>({by:'Assistant',app:'almanica',title:'Change a variable on almanica',why:'CACHE_TTL is 30 seconds, so the same pages are built again and again.',
  rows:[['CACHE_TTL','30','3600']],effect:'almanica is deployed again with no downtime.',undo:'Set CACHE_TTL back to 30',steps:['Save the variable','Deploy','Check that it answers'],done:'Changed CACHE_TTL on almanica'})]
let nextMore32=0
ai32.asks=seeds32().map(x=>({state:'waiting',step:0,...x}))
const waiting32=()=>ai32.asks.filter(x=>x.state==='waiting')
const ask32=id=>ai32.asks.find(x=>x.id===id)
// The older Suggestions (Alerts, the assistant's Approvals tab) read the same requests.
Object.defineProperty(S,'suggestions',{configurable:true,set(){},get:()=>waiting32()})

navigation8.push(['ai','sparkle','AI'])
const baseGlobal32=global82
global82=compact=>{
 const n=waiting32().length
 return n?baseGlobal32(compact).replace(/(<a href="#\/ai" aria-label="AI)("[\s\S]*?<span>AI<\/span>)/,`$1, ${n} waiting for you$2<em>${n}</em>`):baseGlobal32(compact)
}
const baseCrumbs32=crumbs
crumbs=()=>R.name==='ai'?[['AI']]:baseCrumbs32()

const byIcon32=by=>by==='Assistant'?'sparkle':(ai32.clients.find(c=>c.name===by)||{icon:'terminal'}).icon
const who32=x=>`<div class="who32"><span class="glyph32">${ic(byIcon32(x.by),'sm')}</span><b>${esc(x.by)}</b><span>asks · ${agoText(x.at)}</span>${x.app?`<a href="#/app/${x.app}">${mark8(appOf(x.app))}${esc(appOf(x.app).name)}</a>`:''}</div>`
const rows32=x=>`<dl class="diff32">${x.rows.map(([k,from,to])=>`<div><dt>${esc(k)}</dt><dd>${from?`<del>${esc(from)}</del>${ic('arrow','sm')}`:''}<ins>${esc(to)}</ins></dd></div>`).join('')}</dl>`
function body32(x){
 const secretOk=!x.secret||x.filled
 if(x.state==='running'||x.state==='failed')return `<ol class="steps32">${x.steps.map((s,i)=>{
   const st=i<x.step?'ok':i>x.step?'':x.state==='failed'?'bad':'now'
   return `<li class="${st}">${ic(st==='ok'?'check':st==='bad'?'x':st==='now'?'spin':'clock',st==='now'?'spin':'')}<span>${esc(s)}</span></li>`}).join('')}</ol>
  ${x.state==='failed'?`<p class="note32 bad">${ic('alert')}<span><b>It did not work, so everything was put back.</b> ${esc(x.steps[x.step])}: no answer after 60 seconds. ${esc(x.by)} has been told.</span></p>
  <footer>${button10('approve32','Try again',x.id,'primary','refresh')}${button10('drop32','Close',x.id,'ghost')}</footer>`:''}`
 if(x.state==='done')return `<p class="note32 ok">${ic('okc')}<span><b>Done.</b> You approved it, and ${esc(x.by)} has been told.</span></p><footer>${x.undo?button10('undo32','Undo',x.id,'','undo32'):''}<a class="btn ghost" href="#/ai/did">What it did</a></footer>`
 if(x.state==='declined')return `<p class="note32">${ic('ban')}<span><b>Declined.</b> Nothing was changed, and ${esc(x.by)} has been told.</span></p>`
 return `<p class="why32">${esc(x.why)}</p>${rows32(x)}
  ${x.careful?`<p class="note32 warn">${ic('alert')}<span><b>${esc(x.careful)}</b></span></p>`:''}
  <ul class="facts32"><li>${ic('info','sm')}<span>${esc(x.effect)}</span></li><li>${ic('undo32','sm')}<span>${x.undo?'To undo: '+esc(x.undo.replace(/^./,c=>c.toLowerCase()))+'.':'To undo: delete the new app yourself. The AI cannot delete.'}</span></li></ul>
  ${x.secret?`<label class="secret32">${ic('lock','sm')}<span><b>${esc(x.secret)}</b><small>Type it here. The AI never sees it.</small></span><input class="input" type="password" autocomplete="off" id="secret-${x.id}" data-in="secret32" data-a="${x.id}" value="${esc(x.filled||'')}" placeholder="Secret value"></label>`:''}
  ${x.careful?`<label class="tick32"><input type="checkbox" id="tick-${x.id}" data-ch="tick32" data-a="${x.id}" ${x.ticked?'checked':''}><span>I know that newer data is replaced</span></label>`:''}
  <footer><button class="btn primary" id="yes-${x.id}" data-act="approve32" data-a="${x.id}" ${secretOk&&(!x.careful||x.ticked)?'':'disabled'}>${ic('check','sm')}Approve</button>${button10('decline32','Decline',x.id)}<button class="btn ghost" data-act="talk32" data-a="${x.id}">${ic('sparkle','sm')}Ask about it</button></footer>`
}
const card32=x=>`<article class="card32 ${x.state}" id="ask-${x.id}">${who32(x)}<h3>${esc(x.title)}</h3>${body32(x)}</article>`
ICONS.undo32='<path d="M9 7 4 12l5 5M4 12h10a6 6 0 0 1 0 12" transform="translate(0 -4)"/>'

// Pages
const tabs32=[['','Waiting for you'],['connect','Connect'],['may','What it may do'],['did','What it did']]
VIEWS.ai=()=>{
 const tab=R.id||''
 const page=tab==='connect'?connectPage32():tab==='may'?mayPage32():tab==='did'?didPage32():waitPage32()
 return title8('AI')+`<nav class="tabs32" aria-label="AI">${tabs32.map(([k,l])=>`<a href="#/ai${k?'/'+k:''}" ${k===tab?'aria-current="page"':''}>${l}${!k&&waiting32().length?amount8(waiting32().length):''}</a>`).join('')}</nav>${page}
 <aside class="demo32" aria-label="Try the drawing"><b>Try the drawing</b>${button10('new32','A new request arrives','','sm')}<button class="btn sm" data-act="fail32" aria-pressed="${ai32.fail}">Next approval fails${ai32.fail?': on':''}</button>${button10('reset32','Start again','','sm ghost')}</aside>`
}
function waitPage32(){
 const list=ai32.asks
 return `<p class="lead32">The AI asks before every change. Nothing happens until you approve it.</p>
 <div class="list32">${list.length?list.map(card32).join(''):`<section class="panel8 empty32">${ic('okc')}<b>Nothing is waiting for you</b><p>When an AI wants to change something, it shows up here.</p>${button10('goConnect32','Connect an AI','','primary','link')}</section>`}</div>`
}
const kinds32=[
 ['claude','Claude','sparkle','Web, desktop and phone'],['chatgpt','ChatGPT','chat32','Web and desktop'],['claude-code','Claude Code','terminal','In your terminal'],
 ['codex','Codex','terminal','App and terminal'],['cursor','Cursor','cursor32','Editor'],['vscode','VS Code','braces','Copilot agent mode'],['other','Another client','link','Anything that speaks MCP']]
ICONS.cursor32='<path d="M5 3l14 8-6 2-3 6z"/>'
ICONS.chat32='<path d="M4 5h16v11H9l-5 4z"/>'
function guide32(key){
 const c=ai32.client,signin=ai32.way==='signin'&&c!=='other',bearer='Bearer '+(key||'<your key>')
 const j=o=>JSON.stringify(o,null,2)
 if(c==='claude')return {steps:['In Claude, open Settings, Connectors, and add a custom connector.','Name it Stackstead and paste the address above.','Choose Connect. Stackstead opens and asks what Claude may do.'],noKey:true}
 if(c==='chatgpt')return {steps:['In ChatGPT, turn on developer mode in the settings for apps and connectors.','Create a connector, name it Stackstead and paste the address above.','Sign in. Stackstead opens and asks what ChatGPT may do.'],noKey:true}
 if(c==='claude-code')return signin?{steps:['Run this in your terminal.','Start Claude Code, type /mcp, choose stackstead, then Authenticate.'],title:'Terminal',code:'claude mcp add --transport http stackstead '+URL32}
  :{steps:['Run this in your terminal.'],title:'Terminal',code:`claude mcp add --transport http stackstead ${URL32} --header "Authorization: ${bearer}"`}
 if(c==='codex')return signin?{steps:['Run these in your terminal. The second one opens Stackstead to sign in.'],title:'Terminal',code:`codex mcp add stackstead --url ${URL32}\ncodex mcp login stackstead`}
  :{steps:['Add this to ~/.codex/config.toml, and set STACKSTEAD_KEY to your key.'],title:'config.toml',code:`[mcp_servers.stackstead]\nurl = "${URL32}"\nbearer_token_env_var = "STACKSTEAD_KEY"`}
 if(c==='cursor')return {steps:['Add this to ~/.cursor/mcp.json.',signin?'Open Cursor’s MCP settings and sign in when it asks.':'Restart Cursor.'],title:'mcp.json',code:j({mcpServers:{stackstead:signin?{url:URL32}:{url:URL32,headers:{Authorization:bearer}}}})}
 if(c==='vscode')return {steps:['Add this to .vscode/mcp.json.',signin?'Choose Start above it and sign in when VS Code asks.':'Choose Start above it.'],title:'mcp.json',code:j({servers:{stackstead:signin?{type:'http',url:URL32}:{type:'http',url:URL32,headers:{Authorization:bearer}}}})}
 return {steps:['Use the address above. The transport is streamable HTTP.','Send your key in the Authorization header.'],title:'Header',code:'Authorization: '+bearer,onlyKey:true}
}
const canWord32=c=>c.can==='change'?'Asks before every change':'Looks only'
function connectPage32(){
 const g=guide32(),name=kinds32.find(k=>k[0]===ai32.client)[1],key=g.onlyKey||(ai32.way==='key'&&!g.noKey)
 return `<section class="panel8 addr32"><div><h2>Address</h2><p>Every AI client connects here.</p></div><code>${URL32}</code>${button10('copy32','Copy',URL32,'','copy')}</section>
 <section class="panel8 conn32"><header><h2>Connect a client</h2></header><div class="kinds32" role="group" aria-label="Client">${kinds32.map(([id,l,i,s])=>`<button data-act="client32" data-a="${id}" aria-pressed="${ai32.client===id}">${ic(i)}<span><b>${l}</b><small>${s}</small></span></button>`).join('')}</div>
 <div class="guide32"><div class="way32"><h3>${name}</h3>${g.noKey||g.onlyKey?'':`<div class="switch8">${[['signin','Sign in'],['key','Use a key']].map(([k,l])=>`<button data-act="way32" data-a="${k}" aria-pressed="${ai32.way===k}">${l}</button>`).join('')}</div>`}</div>
 <ol>${g.steps.map(s=>`<li>${esc(s)}</li>`).join('')}</ol>${g.code?snippet10(g.title,g.code):''}
 <footer>${key?button10('key32','Make a key','','primary','key'):button10('consent32','See the sign-in page','','primary','arrow')}</footer></div></section>
 <section class="panel8 linked32"><header><h2>Connected ${amount8(ai32.clients.length)}</h2></header>${ai32.clients.map(c=>`<article><span class="glyph32">${ic(c.icon)}</span><div><b>${esc(c.name)}</b><small>${esc(c.where)} · ${esc(c.how)}</small></div><div><span class="${c.can==='change'?'brand-t':''}">${canWord32(c)}</span><small>${esc(c.apps)} · ${c.logs?'with logs':'no logs'} · used ${esc(c.used)}</small></div><div class="acts32">${button10('edit32','Change',c.id,'sm')}${button10('cut32','Disconnect',c.id,'sm ghost')}</div></article>`).join('')||'<p class="none32">No AI is connected yet.</p>'}</section>`
}
const rules32=[
 ['Apps','box',['Create an app or add a part','Deploy','Restart','Stop and start','Go back to an earlier version','Move a version from staging to production','Change memory, CPU and copies','Change its settings, source and branch','Change its name, icon and notes']],
 ['Variables','braces',['Add or change a variable','Remove a variable','Ask you to type a secret']],
 ['Addresses','globe',['Add a domain','Choose the main address and www','Change the upload limit or password','Remove a domain']],
 ['Databases','database',['Create a database and link it','Change its size','Update or upgrade it','Stop and start it','Read data in a database']],
 ['Backups','download',['Back up now','Change when and where','Test a restore','Restore over live data']],
 ['Environments and previews','layers',['Create a copy, such as staging','Change its branch','Allow or decline a preview']],
 ['Servers and alerts','server',['Rename a server or change its build limits','Change uptime checks','Snooze or mute an alert']],
 ['Moving in and files','files',['Import a Compose file','Move an app in from Dokploy','Upload files','Run a command inside an app']]]
const hint32={'Read data in a database':'What it reads is sent to the AI.','Run a command inside an app':'You see the exact command before it runs.','Restore over live data':'Shows a warning, and needs a tick from you.','Ask you to type a secret':'The value goes to Stackstead, never to the AI.'}
const never32=['Delete an app, a database, a server or a backup','See a secret value','Invite people or change what they may do','Make keys or connect another AI','Connect a new server','Update Stackstead or change its settings','Approve its own request or change this page']
function mayPage32(){
 const all=rules32.flatMap(r=>r[2]),on=all.filter(x=>!ai32.off.has(x)).length
 return `<p class="lead32"><b>${on} of ${all.length}</b> are on, and each one asks you first. An AI never gets more than the person who connected it.</p>
 <div class="may32">${rules32.map(([g,i,list])=>`<section class="panel8"><header><h2>${ic(i)}${g}</h2></header>${list.map(x=>{const o=!ai32.off.has(x);return `<div class="rule32"><span>${esc(x)}${hint32[x]?`<small>${hint32[x]}</small>`:''}</span><small class="${o?'brand-t':''}">${o?'Asks first':'Off'}</small><button class="sw ${o?'on':''}" role="switch" aria-checked="${o}" aria-label="${esc(x)}" data-act="rule32" data-a="${esc(x)}"></button></div>`}).join('')}</section>`).join('')}
 <section class="panel8 never32"><header><h2>${ic('ban')}Never</h2></header>${never32.map(x=>`<div class="rule32"><span>${x}</span>${ic('lock','sm')}</div>`).join('')}</section></div>`
}
function didPage32(){
 const list=ai32.did.filter(d=>ai32.only==='all'||d.kind==='change')
 return `<section class="panel8 did32"><header><div class="switch8">${[['changes','Changes'],['all','Everything it looked at too']].map(([k,l])=>`<button data-act="only32" data-a="${k}" aria-pressed="${ai32.only===k}">${l}</button>`).join('')}</div>${jump8('activity','Activity')}</header>
 ${list.map(d=>`<article>${d.app?mark8(appOf(d.app)):`<span class="glyph32">${ic('box')}</span>`}<div><b>${esc(d.title)}</b><small>${esc(d.by)} · ${agoText(d.at)}${d.ok?' · approved by '+(d.ok===S.me.name?'you':esc(d.ok)):''}${d.no?' · declined by '+(d.no===S.me.name?'you':esc(d.no)):''}</small></div>${d.kind==='look'?badge8('mute','Looked'):d.undone?badge8('mute','Undone'):d.no?badge8('mute','Declined'):badge8('ok','Done')}${d.undo&&!d.undone?`<button class="btn sm" data-act="undid32" data-a="${d.id}">Undo</button>`:'<span></span>'}</article>`).join('')}</section>`
}

// What the buttons do
const redraw32=()=>{if(R.name==='ai')render();else chrome();if(work10.open&&work10.dataset.ask)review32(work10.dataset.ask)}
const sleep32=ms=>new Promise(r=>setTimeout(r,ms))
ACT.approve32=async id=>{
 const x=ask32(id)
 if(!x||x.state==='running'||(x.secret&&!x.filled)||(x.careful&&!x.ticked))return
 const fail=ai32.fail;ai32.fail=false
 x.state='running';x.step=0;redraw32()
 while(x.step<x.steps.length){
  await sleep32(850)
  if(!ai32.asks.includes(x))return
  if(fail&&x.step===x.steps.length-1){x.state='failed';redraw32();return}
  x.step++;redraw32()
 }
 x.filled='';x.state='done';x.apply?.()
 ai32.did.unshift({id:'d-'+x.id,at:Date.now(),by:x.by,app:x.app,title:x.done,ok:S.me.name,undo:x.undo,kind:'change',ask:x})
 log(x.by,'made a change:',x.done,'approved by '+S.me.name)
 toast(x.done,'You approved it.')
 redraw32()
}
ACT.decline32=id=>{
 openWork10('ban','Decline this?',esc(ask32(id).by),`<p>${esc(ask32(id).title)}</p>${entry10('reason32','Tell the AI why (optional)','','Wait until tonight')}`,close10('Back')+button10('declined32','Decline',id,'primary'))
 delete work10.dataset.ask
}
ACT.declined32=id=>{
 const x=ask32(id),why=$('#reason32')?.value.trim()
 x.state='declined';ai32.did.unshift({id:'d-'+id,at:Date.now(),by:x.by,app:x.app,title:'Wanted to: '+x.title.replace(/^./,c=>c.toLowerCase()),no:S.me.name,kind:'change'})
 log(S.me.name,'declined a change by '+x.by+':',x.title,why||undefined)
 work10.close();redraw32()
}
ACT.drop32=id=>{ai32.asks=ai32.asks.filter(x=>x.id!==id);if(work10.open)work10.close();redraw32()}
function undone32(d){
 if(!d||d.undone)return
 d.undone=true;d.ask?.back?.()
 if(d.ask)ai32.asks=ai32.asks.filter(x=>x!==d.ask)
 log(S.me.name,'undid:',d.title);toast('Undone',d.undo+'.');redraw32()
}
ACT.undo32=id=>{undone32(ai32.did.find(d=>d.id==='d-'+id));if(work10.open)work10.close()}
ACT.undid32=id=>undone32(ai32.did.find(d=>d.id===id))
ACT.talk32=id=>{work10.close();openAI('About “'+ask32(id).title+'”: what happens if I approve it?')}
INPUT.secret32=(v,el)=>{const id=(el||document.activeElement).id.replace('secret-','');const x=ask32(id);if(!x)return;x.filled=v;$$('#yes-'+id).forEach(b=>b.disabled=!v)}
INPUT.tick32=()=>{}
document.addEventListener('change',e=>{
 const m=/^tick-(.+)$/.exec(e.target.id||'');if(!m)return
 ask32(m[1]).ticked=e.target.checked;$$('#yes-'+m[1]).forEach(b=>b.disabled=!e.target.checked)
})
ACT.client32=id=>{ai32.client=id;render()}
ACT.way32=w=>{ai32.way=w;render()}
ACT.only32=k=>{ai32.only=k;render()}
ACT.goConnect32=()=>go('ai/connect')
ACT.copy32=async(text,b)=>{try{await navigator.clipboard.writeText(text);toast('Copied')}catch{toast('Not copied','Select the address and copy it.','warn')}}
ACT.rule32=x=>{ai32.off.has(x)?ai32.off.delete(x):ai32.off.add(x);render()}
ACT.fail32=()=>{ai32.fail=!ai32.fail;render()}
ACT.new32=()=>{
 const x={state:'waiting',step:0,id:'n'+(++ai32.seq),at:Date.now(),...more32[nextMore32++%more32.length]()}
 ai32.asks.unshift(x);toast(x.by+' asks for a change',x.title,'brand')
 if(R.id)go('ai');else render()
}
ACT.reset32=()=>{ai32.asks=seeds32().map(x=>({state:'waiting',step:0,...x}));ai32.fail=false;render()}
const access32=(can,apps,logs)=>`<fieldset class="pick32"><legend>What it may do</legend>
 <label><input type="radio" name="can32" value="change" ${can==='change'?'checked':''}><span><b>Look, and ask to make changes</b><small>You approve each change.</small></span></label>
 <label><input type="radio" name="can32" value="look" ${can==='look'?'checked':''}><span><b>Look only</b><small>It can never ask for a change.</small></span></label></fieldset>
 ${pickFlow10('apps32','Which apps',['All my apps',...S.apps.map(a=>a.name)],apps)}
 <label class="tick32"><input type="checkbox" id="logs32" ${logs?'checked':''}><span>Let it read logs<small>Known secrets are hidden first.</small></span></label>`
const chosen32=()=>({can:$('[name=can32]:checked').value,apps:$('#apps32').value,logs:$('#logs32').checked})
ACT.consent32=()=>{
 const k=kinds32.find(k=>k[0]===ai32.client)
 openWork10(k[2],k[1]+' wants to connect','Signed in as '+esc(S.me.name),access32('change','All my apps',false)+noteFlow10('shield','It never gets more than you have, and never sees a secret value.'),close10()+button10('allow32','Connect','','primary','check'))
}
ACT.allow32=()=>{
 const k=kinds32.find(k=>k[0]===ai32.client)
 ai32.clients.unshift({id:++ai32.seq,name:k[1],icon:k[2],where:k[3],how:'Signed in',used:'just now',...chosen32()})
 work10.close();log(S.me.name,'connected',k[1]);toast(k[1]+' is connected');render()
}
ACT.key32=()=>openWork10('key','Make a key','For '+esc(kinds32.find(k=>k[0]===ai32.client)[1]),entry10('name32','Name','','My laptop')+access32('change','All my apps',false)+pickFlow10('ends32','Ends',['In 90 days','In 30 days','In a year','When I disconnect it'],'In 90 days'),close10()+button10('made32','Make the key','','primary','key'))
ACT.made32=()=>{
 const name=$('#name32').value.trim();if(!name)return problem10('Give the key a name.')
 const k=kinds32.find(k=>k[0]===ai32.client),ends=$('#ends32').value,key='ss_m_sample_not_a_real_key'
 ai32.clients.unshift({id:++ai32.seq,name:k[1],icon:k[2],where:name,how:'Key, '+(ends.startsWith('In')?'ends i'+ends.slice(1):'no end date'),used:'never',...chosen32()})
 render()
 const g=guide32(key)
 openWork10('key','Your key',esc(name),noteFlow10('info','The key is shown once. The address and the steps stay on this page.')+snippet10('Key',key)+snippet10('Address',URL32)+(g.code&&g.code.includes(key)?snippet10(g.title,g.code):''),close10('Done'))
}
ACT.edit32=id=>{const c=ai32.clients.find(c=>c.id===+id);openWork10(c.icon,c.name,esc(c.where),access32(c.can,c.apps,c.logs),close10()+button10('save32','Save',id,'primary','check'))}
ACT.save32=id=>{Object.assign(ai32.clients.find(c=>c.id===+id),chosen32());work10.close();toast('Saved');render()}
ACT.cut32=id=>{const c=ai32.clients.find(c=>c.id===+id);openWork10('alert','Disconnect '+c.name+'?',esc(c.where),'<p>It stops working at once. Changes it already made stay.</p>',close10()+button10('gone32','Disconnect',id,'danger'))}
ACT.gone32=id=>{ai32.clients=ai32.clients.filter(c=>c.id!==+id);work10.close();toast('Disconnected');render()}

// A request opened from anywhere else: Alerts, the assistant.
function review32(id){
 const x=ask32(id);if(!x)return
 openWork10(byIcon32(x.by),x.title,esc(x.by)+' asks',`<div class="card32 inside32 ${x.state}">${body32(x)}</div>`,close10('Close'))
 work10.dataset.ask=id
}
work10.addEventListener('close',()=>{delete work10.dataset.ask})
ACT.approve=ACT.review32=review32
ACT.decline=ACT.decline32
aiQueue10=()=>`<div class="aiQueue10"><h3>Waiting for you</h3><p>Nothing happens until you approve it.</p>${waiting32().map(x=>`<article><small>${esc(x.by)} · ${agoText(x.at)}</small><h4>${esc(x.title)}</h4>${rows32(x)}<footer>${button10('review32','Review',x.id,'primary','arrow')}</footer></article>`).join('')||`<p class="queueEmpty10">${ic('okc')}Nothing is waiting for you.</p>`}</div>`
// In the conversation, a change it offers becomes a request instead of running at once.
const detail32={
 'Give the worker 1 GB':()=>({id:'q1'}),
 'Give builds 2 GB and retry':()=>({app:'beleteye',rows:[['Memory for builds on apps-01','1 GB','2 GB'],['Beleteye','Deploy failed','Deploy again']],effect:'The live version stays until the new one answers.',undo:'Set builds back to 1 GB',steps:['Save the build limit','Build Beleteye','Check that it answers'],done:'Gave builds 2 GB and deployed Beleteye'}),
 'Clear 9.4 GB of old images':()=>({app:'',rows:[['Free space on apps-01','30.4 GB','39.8 GB']],effect:'Only images nothing uses are removed. Apps and backups are not touched.',undo:'',steps:['Check that nothing uses them','Remove the images'],done:'Cleared 9.4 GB on apps-01'})}
const baseDo32=ACT.aiDo
ACT.aiDo=k=>{
 const [m,i]=k.split('.').map(Number),act=S.ai.msgs[m]?.actions[i]
 if(!act||act.done)return
 if(act.ask32)return review32(act.ask32)
 const make=detail32[act.label]
 if(!make)return baseDo32(k)
 const d=make()
 if(d.id&&ask32(d.id)?.state==='waiting')return review32(d.id)
 const x={state:'waiting',step:0,by:'Assistant',at:Date.now(),title:act.label,why:'You asked: “'+S.ai.msgs[m-1].text+'”',apply:act.run,...d,id:'a'+(++ai32.seq)}
 if(!x.rows)return baseDo32(k)
 act.ask32=x.id;ai32.asks.unshift(x);redraw32();review32(x.id)
}
const baseAnswer32=aiAnswer
aiAnswer=q=>{
 if(/^About “/.test(q)){
  const x=ai32.asks.find(x=>q.includes(x.title));if(x)return {steps:['Read the request','Checked it against what runs now'],text:esc(x.effect)+(x.careful?' <b>'+esc(x.careful)+'</b>':'')+' '+(x.undo?'You can undo it afterwards: '+esc(x.undo.replace(/^./,c=>c.toLowerCase()))+'.':'It cannot be undone with one button.'),actions:x.state==='waiting'?[{label:'Review it again',icon:'arrow',ask32:x.id,run(){}}]:[]}
 }
 if(/happy/i.test(q)&&/online|deploy|set up/i.test(q)){
  if(!ask32('q2'))ai32.asks.unshift({state:'waiting',step:0,...seeds32()[1]})
  return {steps:['Read the Happy repository','Checked the room on every server','Wrote the plan'],text:'Happy is a small Express app that needs PostgreSQL. test-01 has room for both. My plan has 5 changes, and you approve it once. I need you to type one secret, <code>SMTP_PASSWORD</code>. I will not see it.',actions:ask32('q2').state==='waiting'?[{label:'Review the plan',icon:'arrow',ask32:'q2',run(){}}]:[]}
 }
 return baseAnswer32(q)
}
const baseSuggest32=aiSuggestions
aiSuggestions=()=>['home','ai','apps'].includes(R.name)?['Put Happy online with a database',...baseSuggest32().slice(0,2)]:baseSuggest32()
const baseBody32=drawAI
drawAI=()=>{baseBody32();const s=$('#ai-root .aiTabs10 [data-a=waiting]');if(s)s.firstChild.textContent='Waiting for you'}
