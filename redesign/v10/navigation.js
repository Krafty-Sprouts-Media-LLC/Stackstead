// V10 keeps the workspace in reach while the second column follows the current resource.
const phone82 = matchMedia('(max-width:1000px)')
const nav82 = { folded:false, expanded:false, scope:'' }
const selectedPart82 = a => partOf(a,S.ui.selPart[a.id]) || a.parts.find(p=>p.status==='failing') || a.parts[0]
const workspaceLinks82 = [...navigation8,['settings','gear','Settings']]

function global82(compact) {
  const count = openProblems().length
  const link = ([path,icon,label]) => {
    const live = path==='deployments' && running().length
    const alert = path==='alerts' && count
    return `<a href="#/${path}" aria-label="${label}${alert?', '+count+' open':''}" ${compact?`title="${label}"`:''} ${area()===(path||'home')?'aria-current="page"':''}>
      ${ic(icon)}<span>${label}</span>${alert?`<em>${count}</em>`:live?'<i class="dot8 busy8"></i>':''}</a>`
  }
  const pins = W.pins.map(appOf).filter(Boolean)
  const controlServer = control()
  return `<div class="global82 ${compact?'compact82':''} ${nav82.expanded?'wide82':''}">
    <a class="brand8" href="#/" aria-label="Stackstead overview">${brand8}<span>Stackstead</span></a>
    <nav class="rail8" aria-label="Workspace">
      <button class="add82" data-act="create82" aria-label="Create or import">${ic('plus')}<span>New</span></button>
      ${navigation8.slice(0,5).map(link).join('')}
      <hr>${navigation8.slice(5).map(link).join('')}
      <h3><span>Pinned apps</span><button data-act="pins8" aria-label="Manage pinned apps" data-tip="Manage pinned apps">${ic('pin','sm')}</button></h3>
      ${pins.map(a=>`<a class="pin8" aria-label="${esc(a.name)}" ${compact?`title="${esc(a.name)}"`:''} href="#/app/${a.id}" ${R.name==='app'&&R.id===a.id?'aria-current="location"':''}>${mark8(a)}<span>${esc(a.name)}</span><i class="dot8 ${appState(a).tone}"></i></a>`).join('')}
    </nav>
    <div class="rail8 foot8">
      <a class="health8" aria-label="Control server" href="#/server/${controlServer.id}"><i class="dot8 ${controlServer.status}"></i><span>Control server</span>${ic('right','sm')}</a>
      ${LATER?link(['design','design82','Design System']):''}
      ${link(workspaceLinks82.at(-1))}
    </div>
    <a class="person8" href="#/settings/people" aria-label="${esc(S.me.name)}, people and access"><strong>${esc(S.me.initials)}</strong><span>${esc(S.me.name)}<small>${esc(S.me.role)}</small></span>${ic('right','sm')}</a>
  </div>`
}

function partList82(a) {
  const current = !R.tab || R.tab==='overview'
  const selected = selectedPart82(a)
  return `<h3>Parts <span>${a.parts.length}</span><a href="#/app/${a.id}/settings/parts" aria-label="Manage parts" data-tip="Manage parts">${ic('sliders','sm')}</a></h3>
    ${a.parts.map(p=>{
      const state = partState(p)
      const value = p.external ? 'External' : p.status==='failing' ? 'Restarting' :
        p.status==='running' ? live('pmemv',a.id+'|'+p.id) : esc(state.word)
      return `<button class="item82 part82" data-act="part82" data-a="${esc(p.id)}" aria-pressed="${current&&p===selected}" data-tip="${esc(p.name)} · ${p.external?'External':esc(state.word)}">
        <i class="dot8 ${p.external?'mute':state.tone}"></i>${partMark82(p,a,'sm')}<span>${esc(p.name)}</span><small>${value}</small></button>`
    }).join('')}`
}

const tabIcons82 = {overview:'dashboard',deployments:'rocket',metrics:'chart',logs:'logs',terminal:'terminal',files:'files',database:'database',variables:'braces',domains:'globe',settings:'gear',activity:'pulse'}
function resource82(item,isApp) {
  const section = isApp?'apps':'servers'
  const tabs = Array.from(document.querySelectorAll('#page > .tabs a'))
  const link = a => {
    const key = a.hash.split('/')[3] || 'overview'
    const n = !isApp ? 0 : key==='deployments'?depsOf(item.id).length:key==='domains'?dom7List(item).length:0
    return `<a class="item82" href="${esc(a.hash)}" ${a.classList.contains('on')?'aria-current="page"':''}>${ic(tabIcons82[key]||'right')}<span>${a.innerHTML}</span>${n?`<small>${n}</small>`:''}</a>`
  }
  const setup = a=>['variables','domains','settings'].includes(a.hash.split('/')[3])
  const server = isApp ? srvOf(envServer(item)) : item
  const apps = isApp ? [] : appsOn(item.id)
  return `<a class="back82" href="#/${section}">${ic('left')}All ${section}</a>
    <button class="switch82" data-act="switch82" aria-haspopup="dialog" aria-label="Switch ${isApp?'app':'server'}, currently ${esc(item.name)}">
      ${isApp?mark8(item):serverMark82(item)}<b>${esc(item.name)}</b>${ic('expand','sm')}</button>
    <div class="sections82">
      ${tabs.filter(a=>!setup(a)).map(link).join('')}
      ${isApp?'<h3>Configuration</h3>':''}
      ${tabs.filter(setup).map(link).join('')}
      ${isApp?partList82(item):`<h3>Hosted apps <span>${apps.length}</span></h3>
        ${apps.map(a=>`<a class="item82" href="#/app/${a.id}">${mark8(a)}<span>${esc(a.name)}</span><i class="dot8 ${appState(a).tone}"></i></a>`).join('') || `<a class="item82" href="#/servers">${ic('server')}View servers</a>`}`}
    </div>
    ${isApp&&server?`<a class="host82" href="#/server/${server.id}">${serverMark82(server)}<span>${esc(server.name)}</span>${ic('right','sm')}</a>`:''}`
}
function deployment82(d) {
  const app = appOf(d.app)
  return `<a class="back82" href="#/deployments">${ic('left')}All deployments</a>
    <a class="switch82" href="#/app/${app.id}">${mark8(app)}<b>${esc(app.name)}</b>${ic('right','sm')}</a>
    <div class="sections82"><a class="item82" href="#/app/${app.id}/deployments">${ic('rocket')}Deployment history</a>
    <h3>Recent releases</h3>
    ${depsOf(app.id).slice(0,15).map(x=>`<a class="item82" data-tip="${esc(x.msg)}" href="#/deploy/${x.id}" ${x===d?'aria-current="page"':''}>
      <i class="dot8 ${({live:'ok',failed:'bad',running:'live'})[x.status]||'mute'}"></i><span class="mono">${esc(x.commit)}</span><small>${rel8(x.at)}</small></a>`).join('')}</div>`
}
function local82() {
  if(R.name==='design')return systemMenu82()
  if (isPrefs82() && $('#page .pref82')) return prefsMenu82()
  if (R.name==='deploy' && dep81()) return deployment82(dep81())
  if (R.name==='app' && appOf(R.id)) return resource82(appOf(R.id),true)
  if (R.name==='server' && srvOf(R.id)) return resource82(srvOf(R.id),false)
  return ''
}

phone82.addEventListener('change',()=>{
  S.ui.navOpen=false
  nav82.expanded=false
  chrome()
})
function drawNavigation82() {
  const side = $('#side')
  const local = local82()
  const scope = R.name+'/'+(R.name==='settings'?'':R.id||'')
  const same = nav82.scope===scope
  if(!same) nav82.expanded=false
  nav82.scope=scope
  const narrow = !!local || (!phone82.matches && nav82.folded)
  const offsets = ['.global82 nav','.sections82'].map(sel=>side.querySelector(sel)?.scrollTop||0)
  side.classList.toggle('double82',!!local)
  side.classList.toggle('open',S.ui.navOpen)
  side.classList.toggle('slim82',narrow&&!local)
  side.inert=phone82.matches&&!S.ui.navOpen
  $('#navveil').hidden=!S.ui.navOpen
  const toggle = $('#top [data-act=nav]')
  toggle.setAttribute('aria-controls','side')
  toggle.setAttribute('aria-expanded',String(phone82.matches?S.ui.navOpen:local?nav82.expanded:!nav82.folded))
  side.innerHTML=global82(narrow)+(local?`<nav class="local82" aria-label="${esc(last(crumbs())[0])} sections">${local}</nav>`:'')
  side.querySelector('.global82 nav').scrollTop=offsets[0]
  if(local&&same) side.querySelector('.sections82').scrollTop=offsets[1]

}
ACT.nav=()=>{
  if(phone82.matches) S.ui.navOpen=!S.ui.navOpen
  else if($('#side.double82')) nav82.expanded=!nav82.expanded
  else nav82.folded=!nav82.folded
  chrome()
  if(phone82.matches) (S.ui.navOpen?$('#side .back82')||$('#side a'):$('#top [data-act=nav]')).focus()
}
ACT.part82=(id,button,e)=>{
  S.ui.navOpen=false
  if(!R.tab) return ACT.pick81(id,button,e)
  S.ui.selPart[R.id]=id
  go('app/'+R.id)
}
ACT.switch82=()=>{
  const app=R.name==='app'
  const list=app?S.apps:S.servers
  const suffix=R.tab==='settings'&&R.sub&&SETTINGS[app?'app2':'server'].some(s=>s.id===R.sub)?'/settings/'+R.sub:R.tab&&tabIcons82[R.tab]?'/'+R.tab:''
  const name=app?'app':'server'
  show8('Switch '+name,`<div class="find82">${ic('search')}<input type="search" aria-label="Find ${name}" placeholder="Find ${name}"></div>
    <nav class="picker8 chooser82">${list.map(item=>`<a href="#/${R.name}/${item.id}${suffix}" ${item.id===R.id?'aria-current="page"':''}>
      ${app?mark8(item):serverMark82(item)}<span>${esc(item.name)}<small>${esc(app?item.address||item.server:madeOf(item))}</small></span>
      ${item.id===R.id?ic('check'):'<i class="dot8 '+(app?appState(item).tone:item.status)+'"></i>'}</a>`).join('')}
      <p hidden>No match. Try a shorter name.</p>
    </nav>`)
  const input=inspect.querySelector('input')
  input.focus()
  input.oninput=()=>{
    const q=input.value.trim().toLowerCase()
    const links=[...inspect.querySelectorAll('a')]
    links.forEach(a=>a.hidden=!a.textContent.toLowerCase().includes(q))
    inspect.querySelector('p').hidden=links.some(a=>!a.hidden)
  }
  input.onkeydown=e=>{if(e.key==='Enter') inspect.querySelector('a:not([hidden])')?.click()}
}
ACT.create82=()=>show8('New',`<nav class="picker8 new82">
  <a href="#/new/app">${ic('box')}Add an app</a>
  <a href="#/new/server">${ic('server')}Connect a server</a>
  <button data-act="database8">${ic('database')}Add a database</button>
  <a href="#/moves">${ic('download')}Import from Dokploy</a></nav>`)

// Dismiss the temporary workspace overlay when leaving it or using the keyboard.
document.addEventListener('pointerdown',e=>{
  if(nav82.expanded && !e.target.closest('.global82,[data-act=nav]')){
    nav82.expanded=false
    $('.global82').classList.remove('wide82')
    $('#top [data-act=nav]').setAttribute('aria-expanded','false')
  }
})
document.addEventListener('keydown',e=>{
  if(e.key==='Escape' && nav82.expanded && !inspect.open) ACT.nav()
  if(e.key!=='Tab'||!S.ui.navOpen||inspect.open) return
  const controls=$$('#side a,#side button').filter(el=>el.getClientRects().length)
  const end=e.shiftKey?controls[0]:last(controls)
  if(document.activeElement===end){e.preventDefault();(e.shiftKey?last(controls):controls[0]).focus()}
},true)

function workerAlert82(a) {
  const problem=openProblems().find(p=>p.app===a.id&&p.kind==='memory')
  if(!problem || curEnv(a)!=='production') return ''
  const part=partOf(a,problem.part)
  return `<section class="warning82">${ic('alert')}
    <div><strong>${esc(part.name)} reached its ${fmtMb(part.memLimit)} memory limit</strong>
      <p>${part.restarts} restarts today. The website is still online.</p></div>
    <div><button data-act="investigate81" data-a="${problem.id}">Inspect logs</button>
      <button class="btn sm" data-act="incident8" data-a="${problem.id}">Review fix ${ic('arrow','sm')}</button></div>
  </section>`
}

