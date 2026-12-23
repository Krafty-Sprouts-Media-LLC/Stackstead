/** The words of a line that has markup in it. */
const plain10=html=>new DOMParser().parseFromString(html,'text/html').body.textContent
// App review, live validation and simulated deployment for the V10 workspace.

function checklist10(lines,n){
 return `<div class="checks10">${lines.map(([text],i)=>`<div class="flex10 ${i<n?'done10':i===n?'now10':''}">${i<n?ic('okc'):i===n?ic('spin','spin'):ic('clock')}<span>${text}</span></div>`).join('')}</div>`
}
function scan10(){
 const a=S.add,rd=chosenRead()
 return heading10('Checking '+nameOf(),esc(sourceTitle10()),0)+`<div class="surface10 scan10" role="status"><progress value="${a.shown}" max="${rd.found.length}"></progress>${checklist10(rd.found,a.shown)}<button class="btn" data-act="addAnother">Cancel</button></div>`
}
function block10(icon,title,body,extra=''){
 return `<section class="surface10 block10"><div class="flex10 blockTitle10">${ic(icon)}<h2>${title}</h2>${extra}</div>${body}</section>`
}
function memory10(p,srv){
 const room=srv?freeMb(srv)-addTotal()+p.mem:Infinity
 const sizes=[...new Set([128,256,384,512,768,1024,p.mem])].sort((a,b)=>a-b).filter(m=>m<=room||m===p.mem)
 return select10('Memory for '+p.name,'memory10',sizes.map(m=>[p.id+':'+m,fmtMb(m)]),p.id+':'+p.mem)
}
INPUT.memory10=v=>{
 ACT.addMem(v)
 if(!S.add.server){S.add.server=bestServer()?.id||null;render()}
}
function serverRows10(){
 return `<div id="servers10" tabindex="-1">${bestServer()?'':'<p class="note10">No server has enough room. Reduce memory or <a class="link" href="#/new/server">connect a server</a>.</p>'}${hosts().map(h=>{
  const left=freeMb(h)-addTotal(),on=S.add.server===h.id
  return `<button data-act="addServer" class="host10 flex10" data-a="${h.id}" aria-pressed="${on}" ${left<0?'disabled':''}>
    <span class="radio10"></span>${serverMark82(h)}<span><strong>${esc(h.name)}</strong><small>${h.vcpu} vCPU · ${fmtMb(h.ramMb)} RAM</small></span>
    <span>${left>=0?fmtMb(left)+' left':fmtMb(-left)+' short'}<small>after deployment</small></span></button>`
 }).join('')}</div>`
}
function partRows10(rd,srv){
 return addParts().map(p=>`<div class="flex10 service10">${partMark82(p,{id:S.add.repo})}<div><strong>${esc(p.name)}</strong> <small class="kind10">${p.kept?'Exception':p.managed?'Managed':p.id===targetPart10()?.id&&S.add.addr!=='none'?'Public':'Private'}</small><small>${p.line}</small></div>${memory10(p,srv)}</div>`).join('')+
 rd.leftOut.map(lo=>`<div class="exception10"><div class="flex10"><div><b>Keep ${esc(lo.name)}</b><small>${esc(lo.why)}</small></div>${sw(S.add.keep[lo.id],'addKeep',lo.id,'Keep '+lo.name)}</div>
 ${S.add.keep[lo.id]?'':`<details><summary>How Stackstead replaces ${esc(lo.name)}</summary>${lo.lines.map(([cfg,job,,where])=>`<div><span>${esc(job)}<small>${esc(cfg)}</small></span><span>${esc(where)}</span></div>`).join('')}</details>`}</div>`).join('')
}
function variableRows10(rd){
 const status={set:'Automatic',default:'Default',empty:'Empty',out:'Omitted'}
 return `<div class="variables10">${rd.vars.filter(v=>v.to==='need').map(v=>`<label>${esc(v.k)}<small>${esc(v.note)}</small>
 <input id="v-${v.k}" class="input mono" type="password" aria-label="${v.k}" data-in="addVal" data-k="${v.k}" autocomplete="new-password" value="${esc(S.add.vals[v.k]||'')}" placeholder="Enter a sample value"></label>`).join('')}
 ${optional10(rd)}<details><summary>Other variables (${rd.vars.filter(v=>!['need','empty'].includes(v.to)).length})</summary>${rd.vars.filter(v=>!['need','empty'].includes(v.to)).map(v=>`<div><code>${esc(v.k)}</code><span>${status[v.to]}<small>${esc(v.note)}</small></span></div>`).join('')}</details></div>`
}
function settings10(rd){
 const a=S.add
 const flags=[
 ...(a.source==='gh'?[['auto','Deploy on push','Track new commits on main.']]:[]),
 ['gate','Wait for a healthy response','Check the app before directing traffic to it.'],
 ...(rd.data?[['backup','Nightly backups','Save data at '+sVal('workspace',S.workspace,backupLine82)+' and keep it for '+(S.workspace.set?.keep??S.backups.keep)+' nights.']]:[])]
 return flags.map(([key,label,description])=>`<div class="flex10 flag10"><div><b>${label}</b><small>${description}</small></div>${sw(a[key],'addFlag',key,label)}</div>`).join('')
}
function address10(){
 const a=S.add
 return a.addr==='own'?a.own.trim():a.addr==='none'?'Private':a.repo+'.'+S.workspace.domain
}
function invalidDomain10(){
 return S.add.addr==='own'&&(!/^(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$/i.test(address10())||address10().length>253||S.apps.some(a=>a.address?.toLowerCase()===address10().toLowerCase()))
}
function blocker10(){
 if(S.add.addr!=='none'&&targetPart10()&&(!Number.isInteger(+appPort10())||+appPort10()<1||+appPort10()>65535))return ['#exposedPort10','Enter a port from 1 to 65535']
 if(!S.add.server||freeMb(srvOf(S.add.server))<addTotal())return ['#servers10','Review server capacity']
 if(!nameOf().trim())return ['#name10','Enter an app name']
 if(missing().length)return ['#v-'+missing()[0].k,'Set '+missing()[0].k]
 if(invalidDomain10())return ['#addown','Enter an available domain']
}
ACT.addFocusNeed=()=>{
 const el=$(blocker10()[0])
 el.focus({preventScroll:true})
 el.scrollIntoView({block:'center',behavior:keyboardMotion82()})
}
INPUT.name10=v=>{S.add.custom.name=v;drawSummary()}
function drawSummary(){
 const el=$('#add-sum')
 if(el)el.innerHTML=summaryHTML()
 $('#addown')?.setAttribute('aria-invalid',String(invalidDomain10()))
}
function summaryHTML(){
 const a=S.add,s=srvOf(a.server),hold=blocker10()
 return `<h2>Deployment summary</h2>
 <div class="summarySource10 flex10">${drawMark82(newResource82())}<div><strong>${esc(nameOf()||'Untitled')}</strong><small>${esc(sourceTitle10())}</small></div></div>
 <dl>${[['server','Server',s?.name||'Select server'],['layers','Parts',addParts().length],['cpu','Memory',fmtMb(addTotal())],['globe','Address',address10()||'Enter domain'],['shield','Backups',a.backup?'Nightly':'Off']].map(([i,k,v])=>`<div><dt>${ic(i,'sm')}${k}</dt><dd>${esc(v)}</dd></div>`).join('')}</dl>
 ${s?`<div class="meter10"><i style="width:${100*(1-freeMb(s)/s.ramMb)}%"></i><i style="width:${100*addTotal()/s.ramMb}%"></i></div><small>${fmtMb(freeMb(s)-addTotal())} free after deployment</small>`:''}
 ${hold?`<button class="btn fix10" data-act="addFocusNeed">${esc(hold[1])} ${ic('arrow','sm')}</button>`:a.data10==='dokploy'?primary10('pair10','Match databases','','arrow'):`<button class="btn primary" data-act="addDeploy">${ic('rocket')} Deploy ${esc(nameOf())}</button>`}
 <small class="preview10">Simulated deployment · No server changes</small>`
}
function review10(){
 const a=S.add,rd=chosenRead(),s=srvOf(a.server)
 return `${heading10('Configure app','Review the detected settings before deployment.',1)}
 <div class="split10 setup10" id="add-proposal"><div class="sections10">
 ${block10(a.source==='gh'?'github':a.source==='template'?'templates10':'layers',esc(sourceTitle10()),`
 ${a.custom?`<label>App name<input class="input" id="name10" maxlength="60" value="${esc(nameOf())}" data-in="name10"></label>`:''}
 ${identityRow82(newResource82())}
 ${rd.found.length?`<details><summary>Repository checks · main</summary>${checklist10(rd.found,rd.found.length)}</details>`:''}`,`<button class="link" data-act="addAnother">Change source</button>`)}
 ${rd.vars.length?block10('braces','Environment variables',variableRows10(rd)):''}
 ${block10('layers','Services and memory',partRows10(rd,s))}
 ${block10('server','Server',serverRows10())}
 ${block10('globe','Address',`${rd.parts.some(p=>p.public)?segHTML('addAddr',[['stackstead','Stackstead'],['own','Custom domain'],['none','Private']],a.addr,'sm'):''}
 ${a.addr==='own'?`<label>Domain<input id="addown" class="input" data-in="addOwn" placeholder="app.example.com" value="${esc(a.own)}"><small>After deployment, add the DNS record to enable HTTPS.</small></label>`:`<p class="note10">${a.addr==='none'?'Only linked services can reach this app.':'https://'+esc(address10())}</p>`}${addressTarget10()}`)}
 ${extraSettings10(rd)}
 ${block10('sliders','Deployment settings',settings10(rd))}
 </div><aside id="add-sum" class="surface10" aria-live="polite">${summaryHTML()}</aside></div>`
}

ACT.addDeploy=()=>{
 const a=S.add
 if(a.phase!=='ready'||blocker10())return
 const steps=[
  a.source==='gh'?['Build from main on '+(buildServer10(a)==='github'?'GitHub':buildServer10(a)==='here'?a.server:buildServer10(a)),'Built '+sourceTitle10()+' at e4b1a07']:['Prepare images','Prepared '+sourceTitle10()],
  ...addParts().filter(p=>p.managed).map(p=>['Prepare '+p.name,p.name+' is ready']),
  ...(a.release10?.trim()?[['Preview release command','Release step simulated']]:[]),
  ['Start services','Started '+plural(addParts().length,'part')+' on '+a.server],
  ...(a.gate?[['Check health','All services passed their checks']]:[]),
  ...(a.addr==='none'?[]:[['Configure address',address10()+(a.addr==='own'?' is waiting for DNS':' is ready with HTTPS')]]),
  ...(a.backup?[['Schedule backups','Next backup at '+sVal('workspace',S.workspace,backupLine82)]]:[])
 ]
 a.phase='deploying'
 const job=a.dep={steps,done:0,at:Date.now(),log:[]}
 render({top:true})
 function next(){
  if(a.dep!==job||a.phase!=='deploying'||S.add!==a)return
  job.log.push(steps[job.done++][1])
  if(job.done===steps.length){addFinish();return}
  render()
  setTimeout(next,820)
 }
 setTimeout(next,820)
}
ACT.addCancel=()=>{
 S.add.phase='ready';S.add.dep=null
 render({top:true})
 toast('Deployment cancelled','Nothing was created. Your configuration is still here.')
}
function completeDeployment10(){
 const a=S.add,rd=chosenRead(),name=nameOf().trim(),id=a.repo
 const image=rd.image||rd.parts.find(p=>p.public)?.image||rd.parts[0].image
 const repo=S.repos.find(r=>r.id===id)
 const extra=rd.leftOut.filter(lo=>a.keep[lo.id])
 const app={
  id,name,set:{zero:a.gate,auto:a.auto,release:a.release10||'',checks:a.checks10!==false,buildOn:buildServer10(a),newer:a.watch10?'same':'tell'},nightly10:!!a.backup,what:repo?.what||rd.what,fw:repo?(repo.id==='plantnimals'?'Next.js':'Express'):'Image',mono:name.slice(0,2),hue:262,
  repo:repo?.full||'',branch:repo?'main':'',server:a.server,address:a.addr==='none'?'':address10(),rps:a.addr==='none'?0:.4,
  ...(image?{source:'image',image:image.replace(/:[^/:]+$/,''),tag:image.match(/:([^/:]+)$/)?.[1]||'latest'}:{}),
  parts:addParts().map(p=>part(p.id,p.name,p.kind,{tech:p.image||plain10(p.line).split(',')[0],diskGb:rd.data&&(p.managed||p.kind==='search'||p.kind==='db'||p.public&&!rd.parts.some(x=>x.managed||x.kind==='db')) ? 0.25 : 0,memLimit:p.mem,mem:Math.round(p.mem*.4),port:p.id===targetPart10()?.id?+appPort10():p.port||null,public:p.id===targetPart10()?.id&&a.addr!=='none',managed:!!p.managed,cpu:1})),
  todo:[{t:'Start all services',done:true},...(a.gate?[{t:'Pass health checks',done:true}]:[]),
   ...(a.addr==='own'?[{t:'Point '+address10()+' to '+srvOf(a.server).ip+' in DNS',done:false}]:[]),
   ...rd.leftOut.filter(lo=>lo.todo&&!a.keep[lo.id]).map(lo=>({t:lo.todo,done:false}))],
  exceptions:extra.map(lo=>({id:lo.id,t:'Runs its own '+lo.name,standard:lo.why}))
 }
 const web=app.parts.find(p=>p.kind==='web'),proxy=app.parts.find(p=>p.kind==='proxy')
 if(web)web.reaches=app.parts.filter(p=>['db','cache','search'].includes(p.kind)).map(p=>p.id)
 if(proxy&&web){proxy.public=a.addr!=='none';proxy.reaches=[web.id];web.public=false}
 S.apps.push(app)
 S.logs[id]=[]
 if(repo)repo.added=id
 S.deployments.unshift({id:'d-'+Date.now(),app:id,status:'live',commit:repo?'e4b1a07':app.tag,msg:'First deploy',at:a.dep.at,took:(Date.now()-a.dep.at)/1000,by:'you',step:99,log:[]})
 log(S.me.name,'added',name,'on '+a.server)
 a.phase='live';a.vals={};a.compose=''
 toast(name+' is live',a.addr==='none'?'Private app on '+a.server:address10())
 render()
}
function deployView10(){
 const a=S.add,d=a.dep,live=a.phase==='live',app=appOf(a.repo)
 return heading10(live?nameOf()+' is live':'Deploying '+nameOf(),'Simulated deployment on '+esc(a.server),live?3:2)+
 `<div class="surface10 deploy10"><div class="flex10">${drawMark82(newResource82())}<h2>${esc(nameOf())}</h2><small>${d.done} / ${d.steps.length} complete</small></div>
 <progress max="${d.steps.length}" value="${d.done}"></progress>${checklist10(d.steps.map(([t])=>[esc(t)]),d.done)}
 <pre>${esc(d.log.join('\n')||'Preparing deployment…')}</pre>
 ${live?`${app.todo.filter(t=>!t.done).map(t=>`<p class="note10">${esc(t.t)}</p>`).join('')}<footer class="flex10"><button class="btn" data-act="addAnother">Add another app</button><a href="#/app/${app.id}" class="btn primary">Open ${esc(app.name)} ${ic('arrow','sm')}</a></footer>`:`<button class="btn" data-act="addCancel">Cancel deployment</button>`}</div>`
}
const createApp10=()=>`<div class="start10">${({pick:picker10,reading:scan10,ready:review10,deploying:deployView10,live:deployView10})[S.add.phase]()}</div>`
