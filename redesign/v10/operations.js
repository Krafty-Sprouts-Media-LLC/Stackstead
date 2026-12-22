// Server planning and deployment inspection use the same sample state as the dashboard.
const plans81={}
function plan81(s){return plans81[s.id]??={copies:2,memory:512}}
function estimate81(s){
  const {copies,memory}=plan81(s)
  if(!Number.isInteger(copies)||copies<1||copies>1000)return 'Enter 1 to 1,000 copies.'
  const needed=memory*copies,rem=freeMb(s)-needed
  return `<b class="${rem<0?'bad-t':'ok-t'}">${rem<0?fmtMb(-rem)+' short':fmtMb(rem)+' left'}</b>
    <span>${fmtMb(needed)} needed · Up to ${Math.max(0,Math.floor(freeMb(s)/memory))} copies fit</span>`
}
for(const k of ['copies','memory'])INPUT[k+'81']=value=>{
  const s=srvOf(R.id)
  plan81(s)[k]=Number(value)
  $('#estimate81').innerHTML=estimate81(s)
}
function planner81(s){
  const plan=plan81(s)
  return `<section class="panel8 projection81"><header><h2>Capacity planner</h2>${ic('cpu','brand-t')}</header>
    <p>${fmtMb(freeMb(s))} room for new apps.</p>
    <div><label>Copies<input id="copies81" class="input" type="number" min="1" max="1000" data-in="copies81" value="${plan.copies}"></label>
    <label>Memory per copy<select data-ch="memory81" class="input">${[128,256,512,1024,2048,4096,8192].map(m=>`<option value="${m}" ${m===plan.memory?'selected':''}>${fmtMb(m)}</option>`).join('')}</select></label></div>
    <output id="estimate81" aria-live="polite">${estimate81(s)}</output>
    <p>Memory estimate only. CPU and disk needs vary. Nothing is reserved.</p></section>`
}
const colors81=['#7765ed','#21a77e','#468be7','#ea8869','#d5609a','#17aabd','#bf9030','#9760ce']
BIND.appCpu81=id=>Math.round(sum(appOf(id).parts,p=>p.cpu*(p.kind==='web'?p.running:1)))+'%'
function allocation81(s){
  const apps=appsOn(s.id).slice().sort((a,b)=>appMem(b)-appMem(a))
  const slices=[...apps.map((a,i)=>[a.name,appMem(a),colors81[i%colors81.length],a]),['System',s.sysMb,'var(--ink-3)'],['Kept free',Math.min(marginMb(s),Math.max(0,s.ramMb-usedMb(s))),'var(--line-2)'],['Room',freeMb(s),'var(--fill-2)']]
  return `<section class="panel8 allocation81"><header><h2>Memory allocation</h2><span>${fmtMb(usedMb(s))} of ${fmtMb(s.ramMb)}</span></header>
    <div class="bar81">${slices.map(([name,mb,c,a])=>`<span style="flex:${mb};background:${c}" data-tip="${esc(name)} · ${fmtMb(mb)}"></span>`).join('')}</div>
    <div class="legend81">${slices.map(([name,mb,c,a])=>`<${a?'a href="#/app/'+a.id+'"':'span'}><i style="background:${c}"></i>${esc(name)} <b>${fmtMb(mb)}</b></${a?'a':'span'}>`).join('')}</div></section>`
}
const originalServer81=srv7Overview
srv7Overview=function(s){
  const apps=appsOn(s.id)
  const problem=openProblems().find(p=>p.server===s.id)
  return `<div class="dash8">
   ${problem?`<section class="panel8 warning8">${alert8(problem)}<button class="btn sm" data-act="incident8" data-a="${problem.id}">Review cleanup</button></section>`:''}
   ${srvUnreachable(s)?reachProblem(s):''}
   <div class="pair8">${allocation81(s)}${planner81(s)}</div>
   <section class="panel8 usage81"><header><h2>Apps on this server ${amount8(apps.length)}</h2><button class="btn sm" data-act="addTo" data-a="${s.id}">${ic('plus','sm')}Add app</button></header>
    ${apps.map(a=>`<article><a href="#/app/${a.id}">${mark8(a)}<strong>${esc(a.name)}</strong></a><div><small>CPU</small>${live('appCpu81',a.id)}</div>
     <div><small>Memory used / limit</small>${live('amem',a.id)} / ${fmtMb(appLimit(a))}</div>
     <div><small>Parts</small>${a.parts.length}</div>${jump8('app/'+a.id+'/logs','Logs')}</article>`).join('')||'<p class="empty8">This server is ready for its first app.</p>'}</section>
    <details class="fold81 panel8"><summary>Resource history, storage and moving apps</summary>${originalServer81(s)}</details>
   </div>`
}
// Only show log entries the simulation has actually emitted for a running or cancelled release.
const stages81={}
const replay81={}
const dep81=()=>S.deployments.find(d=>d.id===R.id)
function output81(d){
  if(d.log.length||['running','cancelled'].includes(d.status))return d.log
  if(d.status==='failed')return fakeOldLog(d)
  return deployLines(appOf(d.app),d).flatMap((lines,s)=>lines.map(text=>({s,text})))
}
function visible81(d){
  return output81(d).filter(l=>(stages81[d.id]==null||l.s===stages81[d.id])&&(!S.ui.depFind||l.text.toLowerCase().includes(S.ui.depFind.toLowerCase())))
}
function duration81(d,i){
  if(d.stepAt?.[i])return dur(((d.stepAt[i+1]|| (d.status==='running'?Date.now():d.at+d.took*1000))-d.stepAt[i])/1000)
  const weights=d.status==='failed'?[3,71]:[3,65,6,11,14,1]
  return dur(Math.round(d.took*(weights[i]||0)/sum(weights)))
}
function pipeline81(d){
  const failed=d.status==='failed',liveNow=d.status==='running',cursor=replay81[d.id]
  const end=failed?Math.max(0,STEP_NAMES.indexOf(d.failedAt||'Build')):liveNow||d.status==='cancelled'?d.step:5
  const at=cursor??end
  return `<div class="pipeline81">${STEP_NAMES.map((name,i)=>{
    const state=i>at?'waiting':i===end&&failed?'failed':i===end&&d.status==='cancelled'?'cancelled':i===at&&(liveNow||cursor!=null&&at<end)?'active':'done'
    const icon={waiting:'clock',failed:'badc',active:'spin',done:'check',cancelled:'ban'}[state]
    return `<button class="step81 ${state}81" data-act="stage81" data-a="${i}" aria-pressed="${stages81[d.id]===i}" ${i>at?'disabled':''}>
      <span>${ic(icon,state==='active'?'spin':'')}</span><b>${i===0&&appOf(d.app).source==='image'?'Pull image':esc(name)}</b>
      <small>${state==='waiting'?(liveNow||cursor!=null?'Waiting':'Skipped'):state==='failed'?'Failed · '+duration81(d,i):state==='cancelled'?'Cancelled':state==='active'?'Running':duration81(d,i)}</small></button>`
  }).join('')}</div>`
}
ACT.stage81=v=>{
  const id=R.id
  stages81[id]=v==='all'||stages81[id]===+v?null:+v
  render()
}
ACT.replay81=()=>{
  const d=dep81()
  if(replay81[d.id]!=null){delete replay81[d.id];stages81[d.id]=null;render();return}
  const end=d.status==='failed'?Math.max(0,STEP_NAMES.indexOf(d.failedAt||'Build')):5
  let i=0
  const tick=()=>{
    replay81[d.id]=i;stages81[d.id]=i;render()
    setTimeout(()=>{
      if(replay81[d.id]==null)return
      if(dep81()!==d||++i>end){delete replay81[d.id];stages81[d.id]=null;if(dep81()===d)render();return}
      tick()
    },1400)
  }
  tick()
}
ACT.retry81=()=>{
  const d=dep81()
  if(!d||running().some(x=>x.app===d.app))return
  if(d.app==='beleteye'&&!S.fixed['p-build'])fixBuild()
  else startDeploy(d.app,{commit:d.commit,msg:d.msg,by:'you'})
  go('deploy/'+depsOf(d.app)[0].id)
}
ACT.run81=()=>{const d=dep81();const next=startDeploy(d.app,{by:'you'});go('deploy/'+next.id)}
BIND.output81=id=>{
  const d=S.deployments.find(x=>x.id===id)
  return visible81(d).map(l=>`<div class="${l.bad?'error81':''}"><span>${esc(STEP_NAMES[l.s])}</span><code>${esc(l.text)}</code></div>`).join('')||'<p>No matching lines yet.</p>'
}
ACT.export81=()=>{
  const d=dep81()
  const content=d?visible81(d).map(l=>l.text):R.name==='server'?ownLines10(srvOf(R.id)).map(l=>l.at+' '+l.level+' '+l.text):filtered81(appOf(R.id)).map(l=>[clock(l.t),l.part,l.lvl,l.text].join(' '))
  const a=document.createElement('a')
  a.href=URL.createObjectURL(new Blob([content.join('\n')],{type:'text/plain'}))
  a.download=R.id+'.log';a.click();setTimeout(()=>URL.revokeObjectURL(a.href),1000)
}
VIEWS.deploy=()=>{
  const d=dep81()
  if(!d)return VIEWS.notfound()
  const a=appOf(d.app),failed=d.status==='failed',runningNow=d.status==='running',current=liveDep(a.id)
  const action=runningNow?'cancelDep':failed||d.status==='cancelled'?'retry81':d.status==='done'?'rollback':'run81'
  const label={cancelDep:'Cancel',retry81:failed&&a.id==='beleteye'&&!S.fixed['p-build']?'Give build 2 GB and retry':'Retry',rollback:'Roll back to this',run81:'Deploy again'}[action]
  const previous=current?'Version '+esc(current.commit)+' is live.':'No version is live yet.'
  return title8('Deployment',jump8('app/'+a.id+'/deployments','History'))+`<div class="dash8">
    <section class="panel8 release81"><header>${mark8(a)}<div><h2>${esc(a.name)} ${badge8(failed?'bad':runningNow?'live':d.status==='live'?'ok':'mute',runningNow?'Deploying':failed?'Failed':d.status==='done'?'Replaced':d.status==='live'?'Live':'Cancelled')}</h2>
      <p>${esc(d.msg)}</p><small>${esc(d.commit)} · ${when(d.at)} · ${runningNow?live('elapsed',d.id):dur(d.took)}</small></div>
      <button class="btn primary" data-act="${action}" data-a="${d.id}" ${!runningNow&&running().some(x=>x.app===d.app)?'disabled':''}>${label}</button></header>
      ${failed?`<div class="problem81">${ic('alert')}<span>${a.id==='beleteye'?'The build reached its 1 GB memory limit.':'The build failed.'} ${previous}</span><button class="link" data-act="explainDep" data-a="${d.id}">Ask why</button></div>`:''}
      ${pipeline81(d)}
    </section>
    <section class="panel8 console81"><header><h2>Deployment log</h2>
     <div class="actions81"><button class="btn sm" data-act="stage81" data-a="all">All steps</button>
     ${!runningNow&&d.status!=='cancelled'?`<button class="btn sm" data-act="replay81">${ic('play','sm')}${replay81[d.id]!=null?'Stop replay':'Replay'}</button>`:''}
     <input id="deploySearch81" class="input" placeholder="Find in log" aria-label="Find in log" data-in="depFind" value="${esc(S.ui.depFind||'')}">
     <button class="tool8" data-act="export81" aria-label="Download log">${ic('download')}</button></div></header>
     <div class="stream81" data-b="output81:${d.id}">${BIND.output81(d.id)}</div>
    </section></div>`
}
INPUT.depFind=v=>{S.ui.depFind=v;render()}
window.addEventListener('hashchange',()=>{S.ui.depFind='';W.expanded81=false})
// Stackstead's own log on a server: the helper's, or the control server's (web/src/routes/servers/OwnLogs.tsx).
const own10={find:'',level:'all'}
function ownLines10(s){
  const helper=s.role!=='control',at=n=>clock(Date.now()-n*MIN)
  return [[2,'info',helper?'Every service is in its desired state':'Checked 3 servers, all connected'],
    [9,'info',helper?'Removed 2 images nothing uses':'Sent the nightly backup of the control server'],
    [31,'warn',helper?'Disk is 81% full':'apps-01 answered late, tried again'],
    [47,'error',helper?'Could not download ghcr.io/example/app:1.4: not found':'Email to alerts@example.com was refused'],
    [63,'info',helper?'Connected to the control server':'Started Stackstead '+control().version]
  ].map(([n,level,text])=>({at:at(n),level,text}))
}
INPUT.ownFind10=v=>{own10.find=v;render()}
ACT.ownLevel10=v=>{own10.level=v;render()}
function ownLog10(s){
  const q=own10.find.toLowerCase()
  const lines=ownLines10(s).filter(l=>(own10.level==='all'||l.level===own10.level)&&l.text.toLowerCase().includes(q))
  return `<section class="panel8 console81"><header><h2>${s.role==='control'?'Control server log':'Helper log'}</h2><div class="actions81">
     <div class="switch8" role="group" aria-label="Level">${[['all','All'],['warn','Warnings'],['error','Errors']].map(([v,t])=>`<button data-act="ownLevel10" data-a="${v}" aria-pressed="${own10.level===v}">${t}</button>`).join('')}</div>
     <input id="ownFind10" class="input" placeholder="Find in log" aria-label="Find in log" data-in="ownFind10" value="${esc(own10.find)}">
     <button class="tool8" data-act="export81" aria-label="Download log">${ic('download')}</button></div></header>
     <div class="stream81">${lines.map(l=>`<div class="${l.level==='error'?'error81':''}"><span>${l.at}</span><code>${esc(l.text)}</code></div>`).join('')||'<p>No matching lines.</p>'}</div></section>`
}
