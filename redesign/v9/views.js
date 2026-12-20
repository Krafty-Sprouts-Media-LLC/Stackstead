// Dashboard and drill-down views. Reuse the existing mock actions for changes and deploys.
const jump8=(path,label='View all')=>`<a class="jump8" href="#/${path}">${label} ${ic('arrow','sm')}</a>`
const amount8=n=>`<span class="amount8">${n}</span>`
const badge8=(tone,label)=>`<span class="badge8 ${tone}"><i class="dot8"></i>${esc(label)}</span>`
const rel8=time=>agoText(time).replace(' min ago','m ago').replace(' h ago','h ago').replace(' d ago','d ago')
function title8(title,action='',info=''){
  return `<header class="title8"><h1>${title}${info}</h1>${action}</header>`
}
function new8(){
  return `<div class="rel"><button class="btn primary create8" data-act="menu" data-a="create8" aria-expanded="${S.ui.menu==='create8'}">${ic('plus')}New ${ic('down','sm')}</button>
    ${S.ui.menu==='create8'?`<div class="menu createMenu8"><a href="#/new/app">${ic('box')}Add an app</a><a href="#/new/server">${ic('server')}Connect a server</a><button data-act="database8">${ic('database')}Add a database</button><a href="#/moves">${ic('download')}Import from Dokploy</a></div>`:''}</div>`
}
ACT.database8=()=>{
  S.ui.menu=null
  render()
  show8('Choose an app for the database',`<div class="picker8">${S.apps.map(a=>`<a href="#/app/${a.id}/settings/parts">${mark8(a)} ${esc(a.name)}${ic('right')}</a>`).join('')}</div>`)
}
function alert8(p){
  const [icon,title,detail]={
    memory:['cpu','Worker out of memory','Telema · 3 restarts'],
    build:['badc','Deployment failed','Beleteye · Build step'],
    disk:['disk','Disk space running low','apps-01 · 81% used']
  }[p.kind]
  return `<button class="issue8" data-act="incident8" data-a="${p.id}">
    <span class="symbol8 ${p.tone}">${ic(icon)}</span>
    <span><b>${title}</b><small>${detail} · ${rel8(p.at)}</small></span>${ic('right','sm')}</button>`
}
function queue8(){
  const open=openProblems()
  return `<section class="panel8 queue8"><header><h2>Needs attention ${amount8(open.length)}</h2>${jump8('alerts')}</header>
    <div class="issues8">${open.map(alert8).join('')||`<div class="empty8">${ic('okc','ok-t')} All clear. No open alerts.</div>`}</div>
    <a href="#/alerts" class="advice8">${ic('sparkle')}${S.suggestions.length?plural(S.suggestions.length,'suggestion')+' to review':'View alert history'}${ic('right','sm')}</a>
    </section>`
}
function activity8(app){
  const items=app?depsOf(app.id).map(d=>({
    who:d.by==='you'?'You':'GitHub',what:d.msg,thing:'',at:d.at,note:d.commit,
    path:'deploy/'+d.id,icon:d.status==='failed'?'badc':'rocket',tone:d.status==='failed'?'bad':d.status==='running'?'live':'ok'
  })):S.activity.filter(e=>e.at<=Date.now())
  return `<section class="panel8 timeline8"><header><h2>${app?'Deployments':'Recent activity'}</h2>${jump8(app?'app/'+app.id+'/deployments':'activity')}</header>
    <ol>${items.slice(0,6).map(e=>{
      const a=S.apps.find(a=>e.thing.startsWith(a.name))
      const [icon,tone]=e.icon?[e.icon,e.tone]:/backup|backed/.test(e.what)?['database','ok']:/restart|alert/.test(e.what)?['refresh','warn']:/server/.test(e.what)?['server','blue']:/stopped/.test(e.note)?['badc','bad']:/deploy/.test(e.what)?['rocket','live']:['check','ok']
      const path=e.path||(a?'app/'+a.id+(/deploy/.test(e.what)?'/deployments':''):srvOf(e.thing)?'server/'+e.thing:icon==='database'?'backups':'activity')
      return `<li><a href="#/${path}"><span class="symbol8 ${tone}">${ic(icon,'sm')}</span><span><b>${esc(e.what[0].toUpperCase()+e.what.slice(1))} ${esc(e.thing)}</b><small>${esc(e.who===S.me.name?'You':e.who)}${e.note?' · '+esc(e.note):''}</small></span><time>${rel8(e.at)}</time></a></li>`
    }).join('')||'<li class="empty8">No deployments yet.</li>'}</ol></section>`
}
function appBadge8(a){
  const {tone,word}=appState(a)
  if(tone==='warn') return a.parts.some(p=>p.status==='failing')?badge8('warn','Degraded'):badge8('bad','Build failed')
  return badge8(tone,word==='Running'?'Healthy':word)
}
function appRow8(a){
  const dep=depsOf(a.id)[0]
  return `<a class="row8" href="#/app/${a.id}"><span>${mark8(a)}<b>${esc(a.name)}</b></span>
    <span>${appBadge8(a)}</span><span>${esc(a.server)}</span>
    <span class="traffic8">${spark8(a)} ${live('arpm',a.id)}</span>
    <span>${dep?rel8(dep.at):'Never'}</span>${ic('right','sm')}</a>`
}
function map8(list){
  return `<div class="map8">${hosts().filter(s=>!appsOn(s.id).length||list.some(a=>a.server===s.id)).map(s=>`<section>
    <a class="host8" href="#/server/${s.id}">${ic('server')} <b>${esc(s.name)}</b><small>${esc(s.region)} · ${fmtMb(room9(s))} room for new apps</small></a>
    <div>${list.filter(a=>a.server===s.id).map(a=>`<a href="#/app/${a.id}">${mark8(a)}${esc(a.name)}<i class="dot8 ${appState(a).tone}"></i><small>${plural(a.parts.length,'part')}</small></a>`).join('')||`<button data-act="addTo" data-a="${s.id}">${ic('plus','sm')} Add an app</button>`}</div>
  </section>`).join('')}</div>`
}
ACT.layout8=(v,b)=>redraw8('layout',v,b)
ACT.scope8=(v,b)=>redraw8('scope',v,b)
ACT.sort8=(v,b)=>redraw8('sort',W.sort===v?'default':v,b)
function inventory8(full=false){
  const q=full?S.ui.appQ.toLowerCase().trim():''
  const apps=S.apps.filter(a=>!full||((W.scope==='all'||(W.scope==='needs'&&appState(a).tone==='warn')||(W.scope==='pinned'&&W.pins.includes(a.id))||(W.scope==='exceptions'&&a.exceptions.length))&&[a.name,a.server,a.address,a.what,...a.parts.map(p=>p.name)].join(' ').toLowerCase().includes(q)))
  const time=a=>depsOf(a.id)[0]?.at||0
  const sort={name:(a,b)=>a.name.localeCompare(b.name),rate:(a,b)=>b.rps-a.rps,deploy:(a,b)=>time(b)-time(a),server:(a,b)=>a.server.localeCompare(b.server)}
  if(sort[W.sort]) apps.sort(sort[W.sort])
  const col=(label,key)=>`<button data-act="sort8" data-a="${key}" aria-pressed="${W.sort===key}">${label}${ic(W.sort===key?'down':'expand','sm')}</button>`
  const n=full||W.layout==='map'?apps.length:6
  return `<section class="panel8 inventory8">
    <header>${full?`<div class="switch8">${[['all','All'],['needs','Needs attention'],['pinned','Pinned'],['exceptions','Exceptions']].map(([v,l])=>`<button aria-pressed="${W.scope===v}" data-act="scope8" data-a="${v}">${l}</button>`).join('')}</div>`:`<h2>Apps ${amount8(S.apps.length)}</h2>`}
      <div class="tools8">${full?`<label>${ic('search','sm')}<input type="search" id="appq" data-in="appQ" value="${esc(S.ui.appQ)}" placeholder="Find an app or server"></label>`:''}
        <div class="switch8">${[['list','list','List'],['cards','dashboard','Cards'],['map','map','Server map']].map(([v,i,label])=>`<button data-act="layout8" data-a="${v}" aria-pressed="${W.layout===v}" aria-label="${label}" data-tip="${label}">${ic(i,'sm')}</button>`).join('')}</div>
        ${full?'':jump8('apps')}</div></header>
    ${!apps.length?'<div class="empty8">No apps match these filters.</div>':W.layout==='cards'?cards81(apps.slice(0,n)):W.layout==='map'?map8(apps):`<div class="row8 labels8">${col('App','name')}<span>Status</span>${col('Server','server')}${col('Req/min','rate')}${col('Last deploy','deploy')}</div>${apps.slice(0,n).map(appRow8).join('')}`}
    ${apps.length>n?`<footer>${jump8('apps','All '+apps.length+' apps')}</footer>`:''}
  </section>`
}
function servers8(){
  return `<section class="panel8 fleet8"><header><h2>Servers ${amount8(S.servers.length)}</h2>${R.name==='home'?jump8('servers'):''}</header>
  <div>${S.servers.map(s=>`<article>
    <a href="#/server/${s.id}">${ic('server')} ${esc(s.name)} <i class="dot8 ${srvUnreachable(s)?'bad':s.status}"></i>${ic('right','sm')}</a>
    <small>${esc(s.region)} · ${s.role==='control'?'Control server':plural(appsOn(s.id).length,'app')} · ${fmtMb(s.ramMb)}</small>
    ${live('load8',s.id)}
    ${R.name==='servers'?`<p>${s.role==='control'?jump8('server/'+s.id,'Stackstead '+s.version):appsOn(s.id).map(a=>`<a href="#/app/${a.id}" data-tip="${esc(a.name)}" aria-label="${esc(a.name)}">${mark8(a)}</a>`).join('')||`<button class="jump8" data-act="addTo" data-a="${s.id}">Add first app ${ic('plus','sm')}</button>`}</p>`:''}
  </article>`).join('')}</div></section>`
}
BIND.load8=id=>{
  const s=srvOf(id)
  return [['CPU',Math.round(s.cpu)],['Memory',memPct(s)],['Disk',diskPct(s)]].map(([label,val])=>`<span class="load8">${label}<span><i class="${toneOf(val)}" style="width:${Math.min(val,100)}%"></i></span>${val}%</span>`).join('')
}
VIEWS.apps=()=>title8('Apps',`<a href="#/new/app" class="btn primary">${ic('plus')}Add an app</a>`,amount8(S.apps.length))+inventory8(true)
VIEWS.servers=()=>title8('Servers',`<a href="#/new/server" class="btn primary">${ic('plus')}Connect a server</a>`)+`<div class="dash8">${servers8()}<section class="panel8"><header><h2>Apps by server</h2>${jump8('apps','All apps')}</header>${map8(S.apps)}</section></div>`

const appPage8=VIEWS.app
VIEWS.app=r=>{
  const a=appOf(r.id)
  if(!a) return VIEWS.notfound()
  return appPage8(r).replace(monoTile(a,'lg'),mark8(a))
}
ACT.deployFilter8=(v,b)=>redraw8('deployFilter',v,b)
VIEWS.deployments=()=>{
  const key=W.deployFilter||'all'
  const list=S.deployments.filter(d=>key==='all'||d.status===key)
  return title8('Deployments',new8())+`<section class="panel8 releases8"><header><div class="switch8">
    ${[['all','All'],['running','Deploying'],['live','Live'],['failed','Failed']].map(([v,label])=>`<button data-act="deployFilter8" data-a="${v}" aria-pressed="${key===v}">${label}</button>`).join('')}</div></header>
    ${list.map(d=>{
      const a=appOf(d.app)
      const [tone,status]=({live:['ok','Live'],running:['live','Deploying'],failed:['bad','Failed'],done:['mute','Replaced'],cancelled:['mute','Cancelled']})[d.status]||['mute',d.status]
      return `<a href="#/deploy/${d.id}"><span>${mark8(a)}${esc(a.name)}</span><span><b>${esc(d.msg)}</b><small>${esc(d.commit)} · ${esc(d.by==='push'?'GitHub':d.by)}</small></span>${badge8(tone,status)}<time>${d.status==='running'?live('elapsed',d.id):rel8(d.at)}</time>${ic('right','sm')}</a>`
    }).join('')||'<div class="empty8">No matching deployments.</div>'}</section>`
}
