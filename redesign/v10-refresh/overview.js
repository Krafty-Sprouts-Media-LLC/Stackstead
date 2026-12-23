// V8.2 workspace. Layout preferences live only in this browser.
const read81=(key,fallback)=>{try{return JSON.parse(localStorage.getItem('ss82-'+key))??fallback}catch{return fallback}}
const save81=(key,value)=>{try{localStorage.setItem('ss82-'+key,JSON.stringify(value))}catch{}}
const widgetNames={summary:'Workspace totals',performance:'Performance',attention:'Needs attention',apps:'Apps',activity:'Recent activity',servers:'Servers'}
const defaults81=()=>({order:Object.keys(widgetNames),hidden:[]})
let dashboard81=read81('dashboard',defaults81())
function customize81(){
  show8('Customize overview',`<div class="widget81">${dashboard81.order.map((key,i)=>`<div>
    <button data-act="toggle81" data-a="${key}" aria-pressed="${!dashboard81.hidden.includes(key)}">${ic(dashboard81.hidden.includes(key)?'eyeoff':'eye')}${widgetNames[key]}</button>
    ${[-1,1].map(d=>`<button class="tool8" data-act="shift81" data-a="${i}:${d}" aria-label="Move ${widgetNames[key]} ${d<0?'up':'down'}" ${!dashboard81.order[i+d]?'disabled':''}>${ic('down',d<0?'up81':'')}</button>`).join('')}</div>`).join('')}
    <footer><button class="link" data-act="reset81">Reset layout</button><button class="btn primary" data-act="close8">Done</button></footer></div>`)
}
function refresh81(){
  save81('dashboard',dashboard81)
  render()
  customize81()
}
ACT.customize81=customize81
ACT.reset81=()=>{dashboard81=defaults81();refresh81()}
ACT.toggle81=k=>{
  const hidden=dashboard81.hidden
  if(hidden.includes(k))hidden.splice(hidden.indexOf(k),1)
  else hidden.push(k)
  refresh81()
}
ACT.shift81=v=>{
  const [i,d]=v.split(':').map(Number),order=dashboard81.order
  order.splice(i+d,0,order.splice(i,1)[0])
  refresh81()
}
function numbers81(){
  const today=S.deployments.filter(d=>Date.now()-d.at<DAY)
  const entries=[
    ['box','Apps',S.apps.length,plural(S.apps.filter(a=>appState(a).tone==='warn').length,'warning'),'apps'],
    ['server','Servers',S.servers.length,plural(hosts().length,'app server'),'servers'],
    ['rocket','Deployments',today.length,'Last 24 hours','deployments'],
    ['database','Last backup',clock(S.backups.lastAt),'Next at '+S.backups.at,'backups']
  ]
  return `<div class="numbers81 panel8">${entries.map(([icon,name,value,note,path])=>`<a href="#/${path}"><span class="symbol8">${ic(icon)}</span><div><span>${name}</span><strong>${value}</strong><small>${esc(note)}</small></div>${ic('right','sm')}</a>`).join('')}</div>`
}
function cards81(apps){
  return `<div class="cards81">${apps.map(a=>`<a href="#/app/${a.id}"><header>${mark8(a)}<b>${esc(a.name)}</b>${appBadge8(a)}</header>
    <p>${esc(a.address||'Private')} </p>
    <footer>${spark8(a)}<span>${live('arpm',a.id)} req/min</span></footer>
    <p>${ic('server','sm')} ${esc(a.server)} · ${plural(a.parts.length,'part')}</p></a>`).join('')}</div>`
}
VIEWS.home=()=>{
  const views={summary:numbers81,performance:performance8,attention:queue8,apps:inventory8,activity:activity8,servers:servers8}
  const widgets=dashboard81.order.filter(k=>views[k]&&!dashboard81.hidden.includes(k))
  const rows=[]
  for(let i=0;i<widgets.length;i++){
    const k=widgets[i], next=widgets[i+1]
    const wide=['performance','apps'],small=['attention','activity']
    if((wide.includes(k)&&small.includes(next))||(small.includes(k)&&wide.includes(next))){
      rows.push(`<div class="pair8 ${small.includes(k)?'reverse81':''}">${views[k]()}${views[next]()}</div>`)
      i++
    }else rows.push(views[k]())
  }
  const actions=`<div class="actions81"><button class="btn" data-act="customize81" aria-label="Customize overview">${ic('sliders','sm')}<span>Customize</span></button>${new8()}</div>`
  return title8('Overview',actions,'<span class="live8"><i class="dot8"></i>Live</span>')+`<div class="dash8">${rows.join('')||'<button class="panel8 empty8" data-act="customize81">Choose what to show on your overview</button>'}</div>`
}

// Draw wires from the measured edges of each part. Narrow canvases use a connected list.
const graphObserver=new ResizeObserver(entries=>entries.forEach(({target})=>wire81(target)))
function wire81(canvas){
  const box=canvas.getBoundingClientRect(),svg=canvas.querySelector('svg.wires81')
  if(!svg||!box.width)return
  const nodes=[...canvas.querySelectorAll('[data-key]')]
  const paths=[]
  for(const node of nodes){
    const from=node.getBoundingClientRect()
    for(const id of node.dataset.to.split(' ')){
      const to=nodes.find(el=>el.dataset.key===id)?.getBoundingClientRect()
      if(!to||from.right>=to.left)continue
      const x=from.right-box.left,xx=to.left-box.left,y=from.top+from.height/2-box.top,yy=to.top+to.height/2-box.top
      const mid=(x+xx)/2
      const active=node.ariaPressed==='true'||id===canvas.dataset.selected
      paths.push(`<path class="${active?'selected81':''} ${node.dataset.failed==='true'?'fail81':''}" d="M${x} ${y} C${mid} ${y},${mid} ${yy},${xx} ${yy}"/>`)
    }
  }
  svg.innerHTML=paths.join('')
}
const modes81={}
ACT.pick81=(id,btn,event)=>{
  S.ui.selPart[R.id]=id
  render()
  if(event?.detail===0){
    const selector=btn?.matches('.part82')&&!phone82.matches?'.part82':'.architecture81 [data-key]'
    Array.from(document.querySelectorAll(selector)).find(x=>(x.dataset.key||x.dataset.a)===id)?.focus({preventScroll:true})
  }
  $('.part81')?.scrollIntoView({block:'nearest',behavior:keyboardMotion82()})
}
ACT.graph81=(mode,button,e)=>{
  modes81[R.id]=mode;render()
  if(e?.detail===0)document.querySelector('[data-act=graph81][aria-pressed=true]')?.focus({preventScroll:true})
}
function architecture81(a,p){
  const orbit=orbitParts82(a),mode=orbitMode82(a,orbit),list=mode==='list'
  const web=a.parts.filter(x=>x.public)
  const group=(name,children)=>children?`<div class="lane81"><label>${name}</label>${children}</div>`:''
  const nodes=parts=>parts.map(x=>{
    const trouble=x.status==='failing'
    const linked=x.reaches?.includes(p.id)||p.reaches?.includes(x.id)
    const linkNames=(x.reaches||[]).map(id=>partOf(a,id)?.name).filter(Boolean)
    return `<button class="node81 ${linked?'linked81':''}" data-key="${esc(x.id)}" data-to="${esc((x.reaches||[]).join(' '))}" data-failed="${trouble}" data-act="pick81" data-a="${esc(x.id)}" aria-pressed="${x===p}">
      <strong>${partMark82(x,a,'sm')}${esc(x.name)}<i class="dot8 ${trouble?'bad':x.external?'mute':partState(x).tone}"></i></strong>
      <small>${trouble?'Restarting':x.external?esc(x.tech.split(',')[0]):live('pcpu',a.id+'|'+x.id)+' CPU · '+live('pmemv',a.id+'|'+x.id)}</small>
      ${linkNames.length?`<small class="connections81">Connects to ${esc(linkNames.join(', '))}</small>`:''}</button>`
  }).join('')
  afterRender.push(()=>{graphObserver.disconnect();const el=$('.map81');if(el)graphObserver.observe(el)})
  return `<section class="panel8 architecture81"><header><h2>Architecture ${amount8(a.parts.length)}</h2>
    ${orbitTools82(mode,!!orbit)}</header>
    ${mode==='orbit'?orbitMap82(a,p,orbit):`<div class="map81 ${list?'aslist81':''}" data-selected="${esc(p.id)}">
      <svg class="wires81" aria-hidden="true"></svg>
      ${web.length?group('Traffic',`<div class="visitor81" data-key="traffic" data-to="${esc(web.map(x=>x.id).join(' '))}">${ic('globe')}<b>Visitors</b><small>${live('arpm',a.id)} req/min</small></div>`):''}
      ${group('Routing',nodes(a.parts.filter(x=>x.kind==='proxy')))}
      ${group('Compute',nodes(a.parts.filter(x=>['web','worker','job'].includes(x.kind))))}
      ${group('Data & storage',nodes(a.parts.filter(x=>!['web','worker','job','proxy'].includes(x.kind))))}
    </div>`}<footer><a class="source82" href="#/app/${a.id}/settings/code">${ic(a.repo?'branch':'box','sm')}<span>${a.repo?esc(a.repo.split('/').pop())+' / '+esc(a.branch||'main'):'Source settings'}</span></a>${jump8('app/'+a.id+'/settings/parts','Manage parts')}</footer></section>`
}
function inspector81(a,p){
  const id=a.id+'|'+p.id
  const links=a.parts.filter(x=>x.reaches?.includes(p.id)||p.reaches?.includes(x.id))
  return `<aside class="panel8 part81"><header><h2>${partMark82(p,a)}<span>${esc(p.name)}</span></h2>${badge8(p.external?'mute':p.status==='failing'?'bad':partState(p).tone,p.external?'External':p.status==='failing'?'Restarting':partState(p).word)}</header>
    <dl>${(p.external?[['Provider',esc(p.tech)]]:[['CPU',live('pcpu',id)],['Memory',live('pmem',id)],['Restarts today',p.restarts],['Copies',p.running+' of '+p.copies]]).map(([k,v])=>`<div><dt>${k}</dt><dd>${v}</dd></div>`).join('')}</dl>
    ${orbitMode82(a,orbitParts82(a))==='orbit'?orbitHistory82(a,p):''}
    ${links.length?`<div class="related81">${links.map(x=>`<button class="link" data-act="pick81" data-a="${x.id}">${partMark82(x,a,'sm')} ${esc(x.name)}</button>`).join('')}</div>`:''}
    <footer>${canBrowse10(p)?`<a class="btn primary sm" href="#/app/${a.id}/database/${p.id}">${ic("database","sm")}Look inside</a>`:""}${p.external?jump8('app/'+a.id+'/variables','Variables'):`<a class="btn sm" href="#/app/${a.id}/logs" data-act="partLogs81" data-a="${p.id}">${ic('logs','sm')}Logs</a><a class="btn sm" href="#/app/${a.id}/terminal" data-act="termPartGo" data-a="${p.id}">${ic('terminal','sm')}Terminal</a>`}
    <button class="btn sm" data-act="details81">Details</button></footer></aside>`
}
ACT.details81=()=>{W.expanded81=!W.expanded81;render();$('.pdetail')?.scrollIntoView({block:'nearest'})}
// A background deployment can redraw the page while the user is working in this panel.
const copiesOpen82=new Set()
function rememberCopies82(panel){
  if(!panel?.matches('details[data-copies]')||!panel.isConnected)return
  if(panel.open) copiesOpen82.add(panel.dataset.copies)
  else copiesOpen82.delete(panel.dataset.copies)
}
document.addEventListener('toggle',event=>rememberCopies82(event.target),true)
tabOverview=function(a){
  // A deployment can finish before the browser dispatches the queued toggle.
  rememberCopies82($('details[data-copies]'))
  const p=selectedPart82(a)
  if(!p)return `<section class="panel8 empty8">No parts yet. ${jump8('app/'+a.id+'/settings/parts','Add a part')}</section>`
  const pending=a.todo.filter(t=>!t.done).length
  const env=env7Overview(a)
  const build=openProblems().find(x=>x.app===a.id&&x.kind==='build')
  return `<div class="dash8">
    ${workerAlert82(a)}
    ${build?`<div class="panel8 warning8">${alert8(build)}${jump8('deploy/'+depsOf(a.id)[0].id,'Inspect deployment')}</div>`:''}
    <div class="pair8">${architecture81(a,p)}${inspector81(a,p)}</div>
    ${W.expanded81?partDetail(a,p):''}
    <div class="quick81">${jump8('app/'+a.id+'/way-2',pending?plural(pending,'setup task')+' left':'Setup complete')}
    ${jump8('app/'+a.id+'/settings/backups','Backup settings')}
    ${a.parts.some(x=>x.managed||x.diskGb)?`<button class="link" data-act="backupNow" data-a="${a.id}">${ic('database','sm')} Back up now</button>`:''}</div>
    <details class="panel8 fold81" data-copies="${esc(a.id)}" ${copiesOpen82.has(a.id)||S.ui.promote||S.ui.addEnv===a.id?'open':''}><summary>Copies and previews</summary>
      ${S.ui.addEnv===a.id?'':`<button class="btn sm" data-act="addEnv" data-a="${a.id}">${ic('plus','sm')}Add a copy</button>`}${env}</details>
    <div class="pair8">${performance8(a)}${activity8(a)}</div></div>`
}
