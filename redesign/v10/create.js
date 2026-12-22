// Add an app, V10. The page Stackstead's promise is judged on: say where the app is, and see it
// understood. Three steps on one page: the source, what Stackstead read and proposes, and the first
// deploy. The state and the actions are the simulator's (core/views/add-app.js, add-source7.js).
const sources10=[
  ['gh','github','GitHub','Deployed on every push'],
  ['image','box','An image','Ready to run, from any registry'],
  ['compose','layers','A Compose file','Several services at once'],
  ['dokploy','import10','From Dokploy','Its apps, data and domains']]
ICONS.import10='<path d="M12 3v11m-4-4 4 4 4-4M4 15v3a3 3 0 0 0 3 3h10a3 3 0 0 0 3-3v-3"/>'
ICONS.upload10='<path d="M12 16V5m-4 4 4-4 4 4M4 15v3a3 3 0 0 0 3 3h10a3 3 0 0 0 3-3v-3"/>'
const lang10={JavaScript:'#b58900',TypeScript:'#3178c6',PHP:'#7377ad'}

const panel10=(icon,title,body,{note='',side='',id='',cls=''}={})=>`<section class="panel8 make10 ${cls}" ${id?`id="${id}"`:''}><header><h2>${ic(icon)}${title}</h2>${note?`<small>${note}</small>`:''}${side?`<div class="actions81">${side}</div>`:''}</header>${body}</section>`
const partMark10=p=>p.managed||p.kind==='db'||p.kind==='cache'?drawMark82(identityFor82('db',p,{id:'new'})):`<span class="mark8 part10">${ic(partIcon({kind:p.kind}))}</span>`
/** The parts, with a database the person keeps as a plain part (it is run by Stackstead unless they say so). */
const readParts10=addParts
addParts=function(){return readParts10().map(p=>S.add.plain?.[p.id]?{...p,managed:false}:p)}
INPUT.addRunBy10=(v,el)=>{(S.add.plain??={})[el.dataset.a]=v==='plain';render()}
INPUT.addMem10=(v,el)=>ACT.addMem(el.dataset.a+':'+v)
INPUT.addRelease10=v=>{S.add.release=v}
INPUT.addUpload10=(v,el)=>{el.files[0]?.text().then(t=>{S.add.yaml=t;render()})}

function steps10(at){
  return `<ol class="steps10" aria-label="Progress">${['Source','Review','Deploy'].map((t,i)=>`<li ${i===at?'aria-current="step"':''} class="${i<at?'done':''}"><i>${i<at?ic('check','sm'):i+1}</i>${t}</li>`).join('')}</ol>`
}
const head10=(title,at,mark='')=>`<header class="title8 head10"><h1>${mark}${title}</h1>${steps10(at)}</header>`
const appMark10=()=>`<span class="mark8" style="--mark:hsl(${300+((S.add.repo||'').length*13)%60} 56% 44%)"><bdi>${esc((nameOf()||'A').slice(0,1).toUpperCase())}</bdi></span>`

function sourceCards10(){
  return `<div class="sources10" role="group" aria-label="Where it comes from">${sources10.map(([id,icon,name,what])=>`<button data-act="codeFrom" data-a="${id}" aria-pressed="${S.add.code===id}"><span>${ic(icon)}</span><b>${name}</b><small>${what}</small></button>`).join('')}</div>`
}
function repos10(){
  const q=S.add.q.trim().toLowerCase()
  const all=S.repos.filter(r=>(r.name+' '+r.full).toLowerCase().includes(q)).sort((a,b)=>b.pushed-a.pushed)
  const row=r=>`<button class="repo10" data-act="pickRepo" data-a="${r.id}" aria-label="${r.added?'Open':'Import'} ${esc(r.full)}">
    <span class="mark8" style="--mark:${lang10[r.lang]||'#60687f'}"><bdi>${esc(r.name.slice(0,1).toUpperCase())}</bdi></span>
    <span class="name10"><b>${esc(r.name)}</b><small>${esc(r.full)}</small></span>
    <span class="lang10"><i style="background:${lang10[r.lang]||'#60687f'}"></i>${esc(r.lang)}</span>
    <time>${agoText(r.pushed)}</time>
    <span class="btn sm ${r.added?'ghost':''}">${r.added?'Open app':'Import'}</span></button>`
  const fresh=all.filter(r=>!r.added),here=all.filter(r=>r.added)
  return panel10('github','Choose a repository',`<div class="repos10">
      ${fresh.map(row).join('')}
      ${here.length?`<h3>Already on Stackstead</h3>${here.map(row).join('')}`:''}
      ${all.length?'':`<p class="empty8">No repository matches “${esc(S.add.q)}”.</p>`}</div>
    <footer>Not listed? <button class="link" data-act="openSite" data-a="github.com/apps/stackstead">Give Stackstead access on GitHub</button></footer>`,
    {side:`<label class="searchbox">${ic('search','sm')}<input id="addq" class="input" placeholder="Search repositories" aria-label="Search repositories" value="${esc(S.add.q)}" data-in="addQ" autocomplete="off"></label>`})
}
const nameField10=hint=>`<label class="nameit10"><span>App name</span><input class="input" placeholder="${hint}" value="${esc(S.add.srcName)}" data-in="addSrcName"></label>`
const readButton10=ready=>`<button id="read10" class="btn primary" data-act="readSource" ${ready?'':'disabled'}>Read it ${ic('arrow','sm')}</button>`
function image10(){
  return panel10('box','Which image?',`<div class="body10">
      <label class="big10">${ic('box')}<input id="addimg" class="input mono" aria-label="Image and version" placeholder="louislam/uptime-kuma:1" value="${esc(S.add.img)}" data-in="addImg" autocomplete="off" spellcheck="false"></label>
      <div class="look10" id="img-look" aria-live="polite">${imageLook()}</div></div>
    <footer>${nameField10('From the image')}${readButton10(S.add.img.trim())}</footer>`,
    {side:'<button class="btn sm" data-act="addTryImage">Try Uptime Kuma</button>'})
}
const gutter10=()=>Array.from({length:Math.max(12,S.add.yaml.split('\n').length)},(_,i)=>i+1).join('\n')
function compose10(){
  return panel10('layers','Paste the file',`<div class="code10"><pre id="gutter10" aria-hidden="true">${gutter10()}</pre>
      <textarea id="addyaml" aria-label="Compose file" placeholder="services:&#10;  app:&#10;    image: …" data-in="addYaml" spellcheck="false" wrap="off">${esc(S.add.yaml)}</textarea></div>
      <p class="count10" id="yaml-count" aria-live="polite">${yamlCount()}</p>
    <footer>${nameField10('From the file')}${readButton10(S.add.yaml.trim())}</footer>`,
    {side:`<button class="btn sm" data-act="addTryYaml">Try Plausible</button><label class="btn sm upload10">${ic('upload10','sm')}Upload<input type="file" accept=".yml,.yaml" aria-label="Upload a Compose file" data-ch="addUpload10"></label>`})
}
yamlCount=function(){
  const block=(S.add.yaml.split(/^services:\s*$/m)[1]||'').split(/^\S/m)[0]
  const names=[...block.matchAll(/^ {2}([a-z0-9_.-]+):\s*$/gim)].map(m=>m[1])
  return names.length?`${ic('check','sm ok-t')}${plural(names.length,'service')}${names.map(n=>`<code>${esc(n)}</code>`).join('')}`:'Services that build from source need their repository: choose GitHub.'
}
const typedImage10=INPUT.addImg,typedYaml10=INPUT.addYaml
const readable10=ready=>{const b=$('#read10');if(b)b.disabled=!ready}
INPUT.addImg=v=>{typedImage10(v);readable10(v.trim())}
INPUT.addYaml=v=>{typedYaml10(v);readable10(v.trim());const g=$('#gutter10');if(g)g.textContent=gutter10()}
document.addEventListener('scroll',e=>{if(e.target.id==='addyaml')$('#gutter10').scrollTop=e.target.scrollTop},true)

/** The chosen source, in one line, and what was read from it. */
function chosen10(rd){
  const A=S.add,reading=A.phase==='reading',repo=S.repos.find(r=>r.id===A.repo)
  const [,icon]=sources10.find(([id])=>id===A.code)
  const lines=rd.found.slice(0,reading?A.shown:99)
  return `<section class="panel8 make10 chosen10"><header>${appMark10()}<div class="name10"><b>${esc(nameOf())}</b><small>${ic(icon,'sm')}${esc(repo?repo.full+' · main':SOURCES[A.repo].full)}</small></div>
      <button class="btn sm" data-act="${repo?'addAnother':'addChangeSrc'}">Change</button></header>
    ${reading?`<ul class="found10 live10" aria-live="polite">${lines.map(([t])=>`<li>${ic('check')}<span>${t}</span></li>`).join('')}<li class="now10">${ic('spin','spin')}<span>Reading…</span></li></ul>`
      :`<details ${A.showRead?'open':''}><summary>${ic('check','sm ok-t')}Read ${plural(lines.length,'fact')} from it</summary><ul class="found10">${lines.map(([t])=>`<li>${ic('check')}<span>${t}</span></li>`).join('')}</ul></details>`}</section>`
}
function parts10(rd,parts){
  const goes={proxy:['shield',"Stackstead's proxy"],address:['globe','Its address'],todo:['list','Its to-do'],none:['check','Not needed'],stackstead:['shield','Stackstead']}
  const own=rd.parts.filter(p=>p.managed).map(p=>p.id)
  return panel10('layers','Parts',`<div class="parts10">${parts.map(p=>`<article>${partMark10(p)}
      <div class="name10"><b>${esc(p.name)}${p.public?badge8('live','Public'):p.managed?badge8('ok','Run by Stackstead'):p.kept?badge8('warn','Exception'):''}</b><small>${p.managed?'Backed up every night':p.line}</small></div>
      ${own.includes(p.id)?`<label><span>Run</span><select class="input" data-ch="addRunBy10" data-a="${p.id}"><option value="own">By Stackstead</option><option value="plain" ${p.managed?'':'selected'}>As written</option></select></label>`:''}
      <label><span>Memory</span><select class="input" data-ch="addMem10" data-a="${p.id}">${[...new Set([128,256,384,512,768,1024,2048,p.mem])].sort((a,b)=>a-b).map(m=>`<option value="${m}" ${m===p.mem?'selected':''}>${fmtMb(m)}</option>`).join('')}</select></label></article>`).join('')}
      ${rd.leftOut.map(lo=>`<article class="out10">${`<span class="mark8 part10">${ic('ban')}</span>`}
        <div class="name10"><b>${esc(lo.name)}${badge8('mute',S.add.keep[lo.id]?'Kept':'Left out')}</b><small>${esc(lo.why)}</small></div>
        <label class="keep10"><span>Keep it</span>${sw(S.add.keep[lo.id],'addKeep',lo.id,'Keep '+lo.name+' anyway')}</label>
        ${S.add.keep[lo.id]?'':`<details><summary>Where its ${plural(lo.lines.length,'job')} went</summary><dl>${lo.lines.map(([cfg,job,to,where])=>`<div><dt><code>${esc(cfg)}</code><small>${esc(job)}</small></dt><dd>${ic(goes[to][0],'sm')}${esc(where)}</dd></div>`).join('')}</dl></details>`}</article>`).join('')}</div>`,
    {note:plural(parts.length,'part')})
}
/** Files a plain part mounts from beside the Compose file. */
function files10(rd,parts){
  if(!rd.mounts||!parts.some(p=>S.add.plain?.[p.id]))return ''
  const left=rd.mounts.filter(([f])=>!(S.add.mounts[f]||'').trim()).length
  return panel10('files','Files it reads',`<div class="files10">${rd.mounts.map(([f,to])=>`<label><span><code>${esc(f)}</code><small>${esc(to)}</small></span><textarea class="input mono" data-in="addMount10" data-k="${esc(f)}" placeholder="Paste ${esc(f.split('/').pop())}" spellcheck="false">${esc(S.add.mounts[f]||'')}</textarea></label>`).join('')}</div>`,
    {id:'files10',note:left?left+' to paste':'All pasted'})
}
INPUT.addMount10=(v,el)=>{S.add.mounts[el.dataset.k]=v;drawSummary()}
function servers10(){
  return panel10('server','Server',`<div class="servers10" role="group" aria-label="Server">${hosts().map(h=>{
    const need=addNeed(),room=freeMb(h),tight=need>room,used=usedMb(h)/h.ramMb*100
    return `<button data-act="addServer" data-a="${h.id}" aria-pressed="${S.add.server===h.id}">
      <span class="top10">${serverMark82(h)}<b>${esc(h.name)}</b>${tight?badge8('warn','Tight'):badge8('ok','Fits')}</span>
      <span class="bar10"><i style="width:${used}%"></i><i class="${tight?'warn':''}" style="width:${Math.min(100-used,need/h.ramMb*100)}%"></i></span>
      <small>${tight?`Needs ${fmtMb(need)}, has ${fmtMb(room)}`:`${fmtMb(room-need)} left after`}</small><small>${h.vcpu} vCPU · ${fmtMb(h.ramMb)}</small></button>`}).join('')}</div>`)
}
function address10(parts){
  const A=S.add,open=parts.filter(p=>p.public),to=open.find(p=>p.id===A.opens)||open.find(p=>p.id==='web')||open[0]
  if(!to)return ''
  return panel10('globe','Address',`<div class="body10">${segHTML('addAddr',[['stackstead','Stackstead address'],['own','My domain'],['none','Private']],A.addr)}
    ${A.addr==='own'?`<label class="big10">${ic('globe')}<input id="addown" class="input" aria-label="Your domain" placeholder="app.example.com" value="${esc(A.own)}" data-in="addOwn"></label><p>You get its DNS record after this step.</p>`
      :A.addr==='none'?'<p>Only its own parts can reach it.</p>':`<p class="url10">${ic('lock','ok-t')}<span class="mono">https://${esc(A.repo)}.${esc(S.workspace.domain)}</span></p>`}
    ${open.length>1&&A.addr!=='none'?`<label class="opens10"><span>It opens</span><select class="input" data-ch="addOpens10">${open.map(p=>`<option value="${p.id}" ${p===to?'selected':''}>${esc(p.name)}</option>`).join('')}</select></label>`:''}</div>`,{id:'address10'})
}
INPUT.addOpens10=v=>{S.add.opens=v;render()}
function variables10(rd){
  const word={need:'Needs you',set:'Set for you',default:'Default kept',empty:'Left empty',out:'Left out'},tone={set:'ok',out:'mute',default:'mute',empty:'mute'}
  const need=rd.vars.filter(v=>v.to==='need'),rest=rd.vars.filter(v=>v.to!=='need')
  if(!rd.vars.length)return ''
  return panel10('braces','Variables',`${need.length?`<div class="needs10">${need.map(v=>`<label><span><b class="mono">${esc(v.k)}</b><small>${esc(v.note)}</small></span><input id="v-${esc(v.k)}" class="input mono" data-in="addVal" data-k="${esc(v.k)}" value="${esc(S.add.vals[v.k]||'')}" placeholder="Paste its value" autocomplete="off"></label>`).join('')}</div>`:''}
    ${rest.length?`<details ${S.add.showAll?'open':''}><summary>${ic('check','sm ok-t')}${rest.length} taken care of</summary><ul class="vars10">${rest.map(v=>`<li><code>${esc(v.k)}</code><small>${esc(v.note)}</small>${badge8(tone[v.to],word[v.to])}</li>`).join('')}</ul></details>`:''}`,
    {id:'variables10',note:need.length?need.length+' for you':'All set'})
}
function runs10(rd){
  const A=S.add,line=(title,note,on,key)=>`<div class="field82"><div><strong>${title}</strong>${note?`<p>${note}</p>`:''}</div>${sw(on,'addFlag',key,title)}</div>`
  return panel10('rocket','Deploys',`${isSrc()?'':`<div class="where10 where-pick" role="radiogroup" aria-label="Where it builds">${[['github','github','Build on GitHub','Your server only runs it'],['server','server','Build on the server','No workflow to add']].map(([v,icon,t,n])=>`<label><input type="radio" name="build-where" ${A.where===v?'checked':''} data-act="addWhere" data-a="${v}">${ic(icon)}<span><b>${t}</b><small>${n}</small></span></label>`).join('')}</div>
      <label class="field82"><div><strong>Release command</strong><p>Runs once before the new version starts</p></div><input class="input mono" placeholder="None" value="${esc(A.release||'')}" data-in="addRelease10" aria-label="Release command"></label>`}
    ${line(A.code==='image'?'Deploy new 1.x versions':A.code==='compose'?'Say when an image has a new version':'Deploy on every push to <code>main</code>','',A.auto,'auto')}
    ${line('Go live only when it answers','The version before keeps serving until then',A.gate,'gate')}
    ${rd.data?line('Back up every night',`At ${S.backups.at}, kept 14 nights`,A.backup,'backup'):''}`)
}
summaryHTML=function(){
  const A=S.add,rd=chosenRead(),name=nameOf(),parts=addParts(),srv=A.server&&srvOf(A.server),miss=missing()
  const files=rd.mounts&&parts.some(p=>A.plain?.[p.id])?rd.mounts.filter(([f])=>!(A.mounts[f]||'').trim()).length:0
  const noDomain=A.addr==='own'&&!A.own.trim(),need=addNeed(),tight=srv&&need>freeMb(srv)
  const line=(ok,label,value,to)=>`<li class="${ok}">${ic(ok==='todo'?'alert':'check','sm')}<span>${label}</span>${to?`<button class="link" data-act="addJump10" data-a="${to}">${value}</button>`:`<b>${value}</b>`}</li>`
  const ready=srv&&!miss.length&&!files&&!noDomain
  return `<header>${appMark10()}<div><h2>${esc(name)}</h2><small>${plural(parts.length,'part')} · ${fmtMb(need)}</small></div></header>
    <ul>${line(srv?tight?'warn':'ok':'todo','Server',srv?esc(srv.name):'None yet')}
      ${line(noDomain?'todo':'ok','Address',noDomain?'Type your domain':A.addr==='none'?'Private':A.addr==='own'?esc(A.own):'Ready',noDomain?'address10':'')}
      ${rd.vars.length?line(miss.length?'todo':'ok','Variables',miss.length?miss.length+' to fill':'All set',miss.length?'variables10':''):''}
      ${files?line('todo','Files',files+' to paste','files10'):''}
      ${rd.data?line(A.backup?'ok':'warn','Backups',A.backup?'Every night':'Off'):''}</ul>
    <button class="btn primary" data-act="addDeploy" ${ready?'':'disabled'}>${ic('rocket')}${A.where==='github'&&!isSrc()?'Add':'Deploy'} ${esc(name)}</button>`
}
ACT.addJump10=id=>{const box=document.getElementById(id);box?.scrollIntoView({block:'center',behavior:keyboardMotion82()});[...box?.querySelectorAll('input,textarea')||[]].find(x=>!x.value.trim())?.focus({preventScroll:true})}

function pipeline10(){
  const D=S.add.dep,isLive=S.add.phase==='live',name=nameOf(),a=appOf(S.add.repo)
  const at=i=>D.stepAt[i+1]?dur((D.stepAt[i+1]-D.stepAt[i])/1000):!isLive&&i===D.step?dur((Date.now()-D.stepAt[i])/1000):''
  const todo=isLive&&a?a.todo.filter(t=>!t.done).length:0
  return head10(isLive?esc(name)+' is live':'Deploying '+esc(name),2)+`<div class="dash8 deploy10">
    ${isLive?`<section class="panel8 live10box"><span class="okmark10">${ic('check')}</span><div><h2>${a.parts.some(p=>p.public)?`https://${esc(a.address)}`:'Running privately'}</h2><p>Live in ${dur((Date.now()-D.at)/1000)} on ${esc(S.add.server)}</p></div>
      <div class="actions81">${a.parts.some(p=>p.public)?`<button class="btn" data-act="openSite" data-a="${esc(a.address)}">${ic('external','sm')}Visit</button>`:''}<a class="btn primary" href="#/app/${a.id}">Open ${esc(name)}</a></div>
      ${todo?`<footer>${ic('list','sm')}<span>${plural(todo,'setup task')} left</span><a class="link" href="#/app/${a.id}/way-2">See ${todo===1?'it':'them'}</a><button class="link" data-act="addAnother">Add another app</button></footer>`:`<footer><button class="link" data-act="addAnother">Add another app</button></footer>`}</section>`:''}
    <section class="panel8 console81"><header><h2>First deploy</h2>${isLive?'':'<div class="actions81"><button class="btn sm" data-act="addCancel">Cancel</button></div>'}</header>
      <ol class="run10">${D.steps.map(([t],i)=>`<li class="${isLive||i<D.step?'done':i===D.step?'now':''}">${isLive||i<D.step?ic('check','sm'):i===D.step?ic('spin','spin sm'):'<i></i>'}<span>${esc(t)}</span><time>${at(i)}</time></li>`).join('')}</ol>
      <div class="stream81">${D.log.slice(-6).map(l=>`<div><span></span><code>${esc(l)}</code></div>`).join('')}</div></section></div>`
}
function made10(){
  const name=nameOf()
  const step=(n,title,note,action='')=>`<li><i>${n}</i><div><b>${title}</b><p>${note}</p></div>${action}</li>`
  return head10(esc(name)+' is added',2,appMark10())+`<div class="dash8">${panel10('github','Two steps on GitHub',`<ol class="todo10">
      ${step(1,'Add the build workflow','A pull request with one file, ready to read.','<div class="actions81"><button class="btn sm" data-act="addSetUp" data-a="The file is shown here">Show the file</button><button class="btn sm primary" data-act="addSetUp" data-a="Opened a pull request">Open pull request</button></div>')}
      ${step(2,'Merge it','GitHub builds the app and Stackstead deploys it, on every push from then on.')}</ol>
    <footer><a class="link" href="#/apps">Do this later</a></footer>`)}</div>`
}
addAppView=function(){
  const A=S.add,rd=chosenRead()
  if(A.phase==='made')return made10()
  if(['deploying','live'].includes(A.phase))return pipeline10()
  const from=A.from&&srvOf(A.from)
  if(!rd)return head10('Add an app',0)+`<div class="dash8 pick10">${sourceCards10()}
    ${from?`<p class="for10">${serverMark82(from)}For <b>${esc(from.name)}</b> · ${fmtMb(freeMb(from))} room</p>`:''}
    ${A.code==='image'?image10():A.code==='compose'?compose10():repos10()}</div>`
  if(A.phase==='reading')return head10('Reading '+esc(nameOf()),0)+`<div class="dash8 pick10">${chosen10(rd)}</div>`
  const parts=addParts()
  return head10('Review '+esc(nameOf()),1)+`<div class="review10"><div class="dash8" id="add-proposal">
      ${chosen10(rd)}${variables10(rd)}${files10(rd,parts)}${parts10(rd,parts)}${servers10()}${address10(parts)}${runs10(rd)}</div>
    <aside class="panel8 sum10" id="add-sum" aria-label="Summary">${summaryHTML()}</aside></div>`
}
imageLook=function(){
  const v=S.add.img.trim()
  if(!v)return '<p>Docker Hub, GitHub, or your own registry. A private one asks for its sign-in next.</p>'
  if(/uptime-kuma/.test(v))return `<div class="found-image10"><span class="mark8" style="--mark:#2c9c62"><bdi>U</bdi></span><div class="name10"><b>Uptime Kuma 1.23.16</b><small>Public on Docker Hub</small></div><dl><div><dt>Port</dt><dd>3001</dd></div><div><dt>Data</dt><dd>/app/data</dd></div><div><dt>Runs on</dt><dd>amd64, arm64</dd></div></dl></div>`
  if(!v.includes(':'))return `<p class="warn10">${ic('alert','sm')}No version given. <code>:latest</code> can change under you; name one, such as <code>${esc(v)}:1</code>.</p>`
  return `<p>${ic('spin','spin sm')}Looking for <code>${esc(v)}</code></p>`
}
// Plausible's own ClickHouse is one Stackstead runs (2.4.0): its three files are asked for only when it is kept as written.
Object.assign(READS.plausible.parts.find(p=>p.id==='ch'),{name:'ClickHouse 26.8',managed:true,line:'As written, with its volumes backed up'})
READS.plausible.parts.find(p=>p.id==='pg').line='As written, with its volumes backed up'
READS.plausible.found=READS.plausible.found.filter(([t])=>!/3 files mounted/.test(t))
