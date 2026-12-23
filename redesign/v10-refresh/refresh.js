// The screen picker and server workspace share V10's state, commands and navigation.
const refreshRoutes10=[
 ['Infrastructure',[['server/apps-01','App server','server'],['server/control-01','Control server','dashboard'],['server/control-01/settings/updates','Updates','refresh'],['new/server','Add a server','plus'],['server/apps-01/terminal','Server terminal','terminal']]],
 ['Telema',[['app/telema/way-2','Setup checklist','list'],['app/telema/environments','Environments','layers'],['app/telema/variables','Variables','braces'],['app/telema/domains','Addresses','globe'],['app/telema/terminal','App terminal','terminal'],['app/telema/database','Database','database']]],
 ['Workspace',[['settings/people','People and invitations','users'],['notfound','Missing page','compass']]],
 ['Account access',GETIN.map(([r,t])=>[r,({'signin/stopped':'Access paused','signin/ended':'Session expired','forgot':'Forgot password','forgot/nomail':'Email unavailable','signin/code':'Two-step verification'})[r]||t,'key'])],
 ['GitHub',GH_ENDS.map(([r,t])=>['github/'+r,t,'github'])]
]
const galleryButton10=()=>`<button class="btn sm gallery10" data-act="gallery10" aria-label="Preview screens" data-tip="Preview screens">${ic('dashboard','sm')}<span>Preview screens</span></button>`
const baseTop10=top8
top8=()=>baseTop10().replace('<button class="search8"',()=>galleryButton10()+'<button class="search8"')
ACT.gallery10=()=>openWork10('dashboard','Preview screens','Stackstead V10 · Offline preview',refreshRoutes10.map(([group,links])=>`<section class="screenList10"><h3>${group}</h3>${links.map(([r,t,i])=>`<a href="#/${r}" ${location.hash==='#/'+r?'aria-current="page"':''} data-act="openScreen10">${ic(i,'sm')}${t}${ic('right','sm')}</a>`).join('')}</section>`).join(''),close10('Done'))
ACT.openScreen10=(_,b)=>{work10.close();if(location.hash!==b.hash)location.hash=b.hash}
// Keep the first update preview at its starting step until it is opened.
let viewedUpdate10=false
const tickPreview10=advanceUpdate10
advanceUpdate10=delta=>{
 if(upRouteActive10())viewedUpdate10=true
 if(viewedUpdate10)tickPreview10(delta)
}
const hostState10={metric:'cpu',q:'',server:''}
const hostDefs10=s=>[
 ['cpu','CPU','cpu',live('scpu',s.id),s.vcpu+' vCPU',s.cpu,3,x=>Math.round(x)+'%'],
 ['memory','Memory','layers',live('smem',s.id),fmtMb(s.ramMb)+' installed',usedMb(s),usedMb(s)*.03,fmtMb],
 ['disk','Disk','database',diskPct(s)+'%',fmtGb(s.diskGb-s.diskUsed)+' free',s.diskUsed,s.diskGb*.004,fmtGb],
 ['net','Network','pulse',live('snet',s.id),'In and out',s.net,.5,x=>x.toFixed(1)+' MB/s']
]
function hostPlot10(s){
 const rows=hostDefs10(s),r=S.ui.range||'live'
 const [key,name,,,unit,base,delta,format]=rows.find(x=>x[0]===hostState10.metric)
 const id='host-'+key+'-'+s.id+'-'+r
 const data=()=>history(({cpu:'scpu',memory:'smem',disk:'sdisk',net:'snet'})[key]+s.id,base,delta,r)
 const period=r==='live'?['60s ago','45s','30s','15s','Now']:r==='24h'?['24h ago','18h','12h','6h','Now']:['7 days ago','5d','3d','1d','Now']
 return `<section class="panel8 hostGraph10"><header><h2>Resource usage</h2>${switch82('homeRange',r,[['live','Live'],['24h','24 hours'],['7d','7 days']])}</header>
 <div class="hostMeters10">${rows.map(([k,n,ico,v,desc])=>`<button data-act="hostMetric10" data-a="${k}" aria-pressed="${key===k}"><span>${ic(ico,'sm')}${n}</span><strong>${v}</strong><small>${desc}</small></button>`).join('')}</div>
 <div class="hostPlot10" aria-label="${name} history">
 ${chart(id,data,{at:rangeAt(r),h:145,color:'var(--brand)',fill:'var(--brand-soft)',fmt:format})}
 <div>${period.map(x=>`<span>${x}</span>`).join('')}</div></div></section>`
}
ACT.hostMetric10=k=>{hostState10.metric=k;render();$('.hostMeters10 [aria-pressed=true]')?.focus({preventScroll:true})}
function hostDisk10(s){
 const free=s.diskGb-s.diskUsed,old=s.oldImagesGb||0,used=s.diskUsed-old
 const slices=s.id==='apps-01'?[['App data',61],['Rollback images',22],['Logs',6],['Dokploy files',11.6],['System',used-100.6]]:s.role==='control'?[['Database',1.4],['System and logs',used-1.4]]:[['App data',used*.6],['Rollback images',used*.2],['System',used*.2]]
 if(old)slices.push(['Unused images',old])
 const colors=['var(--brand)','#449adc','#32b496','#a89bea','#8593b2','#ec9c42']
 let pos=0
 return `<section class="panel8 hostDisk10"><header><h2>Disk space</h2>${badge8(diskPct(s)>=80?'warn':'ok',diskPct(s)+'% used')}</header>
 <div class="hostDiskInner10"><div class="diskArc10"><svg viewBox="0 0 120 120" aria-hidden="true"><circle cx="60" cy="60" r="51" stroke="var(--fill-2)"/>${slices.map(([k,n],i)=>{const offset=pos;pos+=100*n/s.diskGb;return `<circle cx="60" cy="60" r="51" pathLength="100" stroke="${colors[i]}" stroke-dasharray="${Math.max(0,pos-offset-.6)} 100" stroke-dashoffset="-${offset}"/>`}).join('')}</svg><strong>${fmtGb(free)}</strong><small>free of ${fmtGb(s.diskGb)}</small></div>
 <dl>${slices.map(([name,n],i)=>`<div><dt><i style="background:${colors[i]}"></i>${name}</dt><dd>${fmtGb(n)}</dd></div>`).join('')}</dl></div>
 <footer>${old?button10('cleanDisk','Clear '+fmtGb(old)+' of unused images',s.id,'sm','broom'):`${ic('shield','sm')}No unused images to clear`}</footer></section>`
}
function hostApps10(s){
 const apps=appsOn(s.id)
 return `<section class="panel8 hostApps10"><header><h2>Hosted apps ${amount8(apps.length)}</h2>${dbFind10('hostFind10','Find an app',hostState10.q)}${button10('addTo','Add app',s.id,'sm','plus')}</header>
 <div class="hostRow10 hostHead10"><span>App</span><span>Status</span><span>CPU</span><span>Memory used / limit</span><span>Reserved</span><span></span></div>
 ${apps.map(a=>`<div class="hostRow10" data-host-app="${esc(a.name.toLowerCase())}" ${a.name.toLowerCase().includes(hostState10.q.toLowerCase())?'':'hidden'}>
 <a href="#/app/${a.id}">${mark8(a)}<span><strong>${esc(a.name)}</strong><small>${plural(a.parts.filter(p=>!p.external).length,'part')}</small></span></a>
 <span>${appBadge8(a)}</span><span>${live('appCpu81',a.id)}</span>
 <div class="hostUse10">${live('amem',a.id)} / ${fmtMb(appLimit(a))}<progress max="${Math.max(1,appLimit(a))}" value="${appMem(a)}"></progress></div>
 <span>${Math.round(100*appLimit(a)/s.ramMb)}%</span>
 <div class="hostActions10"><a class="tool8" href="#/app/${a.id}/logs" aria-label="Logs for ${esc(a.name)}" data-tip="Logs">${ic('logs','sm')}</a><button class="tool8" data-act="hostMove10" data-a="${a.id}" aria-label="Move ${esc(a.name)}" data-tip="Move app">${ic('route','sm')}</button></div></div>`).join('')}
 <p class="empty8" id="hostEmpty10" ${apps.some(a=>a.name.toLowerCase().includes(hostState10.q.toLowerCase()))?'hidden':''}>${apps.length?'No matching apps. Try another name.':'This server has no apps yet. Choose Add app to deploy one.'}</p></section>`
}
INPUT.hostFind10=v=>{
 hostState10.q=v
 for(const row of $$('[data-host-app]'))row.hidden=!row.dataset.hostApp.includes(v.toLowerCase())
 $('#hostEmpty10').hidden=!!$('[data-host-app]:not([hidden])')
}
ACT.hostMove10=id=>{
 const a=appOf(id)
 openWork10('route','Move '+a.name,'From '+esc(a.server),`<p>Choose a destination with at least ${fmtMb(appLimit(a))} available.</p><div class="picker8">${hosts().filter(h=>h.id!==a.server&&h.workRole!=='build').map(h=>`<button data-act="moveHost10" data-a="${a.id}|${h.id}" ${freeMb(h)<appLimit(a)?'disabled':''}>${serverMark82(h)}${esc(h.name)}<small>${fmtMb(freeMb(h))} free</small>${ic('right')}</button>`).join('')}</div>`,close10())
}
ACT.moveHost10=key=>{work10.close();ACT.moveApp(key)}
function hostInfo10(s,ctl){
 const info=ctl?[['Dashboard','control.kraftysprouts.app'],['Database','PostgreSQL 18 · 1.4 GB'],['Control backup',s.set?.on===false?'Off':'R2 · '+(s.set?.at||'03:30')],['Workloads','Stackstead only']]:
 [['Helper',s.latency+' ms'],['Builds',s.workRole==='run'?'Off':sVal('server',s,SETTINGS.server[3].lines[0])?fmtMb(s.buildMb)+' per build':'On apps-01'],['Backups','Per app'],['Firewall','SSH, HTTP and HTTPS']]
 return `<section class="panel8 hostInfo10"><header><h2>System details</h2>${jump8('server/'+s.id+'/settings','Settings')}</header><dl>${[['Provider',s.provider+' '+s.plan],['Operating system',s.os+' · '+s.arch],['Joined',when(s.since)],['Docker','28.1'],['Proxy',srvUnreachable(s)?'Unreachable':'Reachable'],['Security updates','Daily at 03:00'],...info].map(([k,v])=>`<div><dt>${k}</dt><dd>${esc(v)}</dd></div>`).join('')}</dl></section>`
}
function hostFleet10(s){
 return `<section class="panel8 helperList10"><header><h2>Managed servers ${amount8(hosts().length)}</h2><a class="btn sm" href="#/new/server">${ic('plus','sm')}Add server</a></header>
 ${hosts().map(h=>`<a href="#/server/${h.id}">${serverMark82(h)}<div><strong>${esc(h.name)}</strong><small>${esc(h.region)} · ${plural(appsOn(h.id).length,'app')}</small></div>
 <span>${badge8(h.status==='warn'?'warn':'ok',h.status==='warn'?'Disk '+diskPct(h)+'%':'Connected')}</span><span>Helper ${esc(s.version)}</span><span>${h.latency} ms</span>${ic('right','sm')}</a>`).join('')}</section>`
}
const oldHostView10=VIEWS.server
VIEWS.server=r=>{
 const s=srvOf(r.id)
 if(!s||r.tab&&r.tab!=='overview')return oldHostView10(r)
 if(hostState10.server!==s.id)Object.assign(hostState10,{server:s.id,q:'',metric:'cpu'})
 const ctl=s.role==='control',problems=openProblems().filter(p=>p.server===s.id)
 const version=ctl?(upActive10()?'Updating · '+upPct10()+'%':s.version===s.latest?'Up to date':'Review update'):''
 return `<header class="hostTitle10"><div>${serverMark82(s)}<div><h1>${esc(s.name)} ${badge8(s.status==='warn'?'warn':'ok',s.status==='warn'?'Needs attention':'Connected')}</h1><p>${ctl?'Control server':s.workRole==='build'?'Build server':'App server'} · ${esc(s.provider)} ${esc(s.plan)} · ${esc(s.region)} <button class="link" data-act="copy" data-a="${esc(s.ip)}" data-what="Address">${esc(s.ip)} ${ic('copy','sm')}</button></p></div></div>
 <div>${button10('ask','Ask AI','How is '+s.name+' doing?','ghost ai','sparkle')}<a class="btn" href="#/server/${s.id}/terminal">${ic('terminal','sm')}Terminal</a>${ctl?primary10('updateNow','Updates','','refresh'):s.workRole==='build'?'':primary10('addTo','Add app',s.id,'plus')}</div></header>
 <nav class="tabs">${SRV_TABS.map(([k,l])=>`<a class="${k==='overview'?'on':''}" href="#/server/${s.id}${k==='overview'?'':'/'+k}">${l}</a>`).join('')}</nav>
 <div class="tab-body fleetView10">
 ${ctl?`<a class="upLink10" href="#/${upRoute10}">${ic('layers')}<strong>Stackstead ${esc(s.version)}</strong>${version} ${ic('right')}</a>`:''}
 ${problems.map(p=>`<section class="panel8 warning8">${alert8(p)}${button10('incident8','Review',p.id,'sm')}</section>`).join('')}
 ${srvUnreachable(s)?reachProblem(s):''}
 <div class="hostPair10">${hostPlot10(s)}${hostDisk10(s)}</div>
 ${ctl?hostFleet10(s):s.workRole==='build'?'':hostApps10(s)}
 ${ctl?'':`<div class="pair8">${allocation81(s)}${planner81(s)}</div>`}
 ${hostInfo10(s,ctl)}</div>`
}

// The sample join works without copying or running a real installation command.
const serverRoles10=[['apps','layers','Run apps and builds','Host apps and build new versions.'],['run','server','Run apps only','Reserve memory for running services.'],['build','hammer','Build only','Prepare releases for other servers.']]
VIEWS.joinServer=()=>{
 const j=S.join,ready=j.phase==='ready',start=j.phase==='name',wait=j.phase==='wait'
 const phase=start?0:wait?1:ready?3:2
 const roles=serverRoles10.map(([id,i,label,copy])=>`<button data-act="joinRole" data-a="${id}" aria-pressed="${j.role===id}">${ic(i)}<span><strong>${label}</strong><small>${copy}</small></span>${j.role===id?ic('okc'):''}</button>`).join('')
 const inner=start?`<h2>Server details</h2><p>Connect an Ubuntu or Debian machine with a public address.</p>
 <label class="inputFlow10">Server name<input class="input" id="joinname" data-in="joinName10" value="${esc(j.name)}" maxlength="48"></label><h3>What will it do?</h3><div class="joinRoles10">${roles}</div><p id="joinProblem10" role="alert" hidden></p>
 <footer>${primary10('prepare10','Prepare connection','','arrow')}</footer>`:
 wait?`<h2>Connect ${esc(j.name)}</h2><p>In a live workspace, you would run the one-time command as root on your server. Use the simulation below to see the connection checks.</p>
 ${snippet10('Example only · Do not run','# Demo setup for '+j.name+'\n# Install the Stackstead helper and register with control-01')}
 ${noteFlow10('clock',`A real code works once and expires after an hour. Sample time remaining · ${live('joinleft')}`)}
 <footer>${button10('joinEdit10','Back')}${primary10('simulateJoin10','Simulate connection','','play')}</footer>`:
 `<h2>${esc(j.name)} ${ready?'is ready':'is connecting'}</h2><p>${ready?'Connection checks passed. Review the configuration below.':'Checking the sample machine and preparing its services.'}</p>
 ${checklist10(JOIN_STEPS,j.shown)}
 ${ready?`<div class="joinReady10">${facts10([['Location','Hetzner · Nuremberg'],['Hardware','2 vCPU · 4 GB memory · 80 GB disk'],['Role',serverRoles10.find(x=>x[0]===j.role)[2]],['Firewall','SSH, HTTP and HTTPS'],['Security updates','Daily at 03:00']])}</div>
 <footer>${button10('resetJoin10','Add another')}${j.role==='build'?'':button10('addTo','Add first app',j.name)}<a class="btn primary" href="#/server/${esc(j.name)}">Open server ${ic('arrow','sm')}</a></footer>`:''}`
 return `<div class="joinView10"><a class="link" href="#/servers">${ic('left','sm')}All servers</a><h1>Add a server</h1><div class="joinGrid10">
 <section class="panel8 joinMain10">${inner}</section><aside><section class="panel8 joinSteps10">
 <h2>Connection progress</h2>${['Choose a role','Connect the server','Verify the setup','Ready to use'].map((t,i)=>`<div class="${phase===i?'now':phase>i?'done':''}"><b>${phase>i?ic('check','sm'):i+1}</b>${t}</div>`).join('')}</section>
 <div class="joinHint10">${ic('shield')}<h3>What gets installed</h3><p>The helper, Docker and a proxy. Stackstead checks the firewall and applies system updates.</p><small>Offline preview · No real machine is contacted.</small></div></aside></div></div>`
}
INPUT.joinName10=v=>{S.join.name=v}
ACT.prepare10=()=>{
 const j=S.join,name=j.name.trim().toLowerCase()
 if(!/^[a-z][a-z0-9-]{0,46}[a-z0-9]$/.test(name)||srvOf(name)){
  const el=$('#joinProblem10');el.hidden=false;el.textContent=srvOf(name)?'That server is already connected. Choose a different name.':'Use 2 to 48 letters, numbers or internal hyphens. Start with a letter.'
  return
 }
 Object.assign(j,{name,phase:'wait',t0:Date.now()});render()
}
ACT.joinEdit10=()=>{S.join.phase='name';render()}
ACT.simulateJoin10=()=>{
 const j=S.join
 if(j.phase!=='wait')return
 if(Date.now()-j.t0>=3600000){
  ACT.joinEdit10()
  const el=$('#joinProblem10');el.hidden=false;el.textContent='The sample code expired. Your details are intact. Prepare the connection again.'
  return
 }
 j.phase='joining';j.shown=0
 const next=()=>{
  if(S.join!==j||j.phase!=='joining')return
  j.shown++
  if(j.shown<JOIN_STEPS.length){if(R.name==='new'&&R.id==='server')render();setTimeout(next,580);return}
  j.phase='ready'
  S.servers.push({id:j.name,name:j.name,role:'server',workRole:j.role,provider:'Hetzner',plan:'CPX21',region:'Nuremberg',arch:'x86',vcpu:2,ramMb:4096,diskGb:80,sysMb:520,diskUsed:6.2,cpu:3,net:.2,os:'Ubuntu 24.04',ip:'203.0.113.'+(88+S.servers.length),since:Date.now(),status:'ok',oldImagesGb:0,buildMb:1024,latency:18})
  log(S.me.name,'added a server',j.name)
  if(R.name==='new'&&R.id==='server')render();else toast('Server connected',j.name+' is ready.')
 }
 next()
}
ACT.resetJoin10=()=>{
 let n=3
 while(srvOf('apps-'+String(n).padStart(2,'0')))n++
 S.join={name:'apps-'+String(n).padStart(2,'0'),role:'apps',phase:'name',shown:0,t0:Date.now()};render()
}
