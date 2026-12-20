// Shared navigation, workspace shortcuts and alert inspection for the V9 drawing.
const W = {range:'24h', metric:0, compare:true, layout:'list', scope:'all', pins:['telema','teme','bingegy'], sort:'default'}
const inspect = document.getElementById('inspect8')
const brand8 = `<svg width="32" height="32" viewBox="0 0 32 32" aria-hidden="true">
  <path fill="#8f83ff" d="M1 9 16 1l15 8-15 8z"/><path fill="#7465fa" d="M1 16l4.5-2.5L16 19l10.5-5.5L31 16l-15 8z"/>
  <path fill="#5848ed" d="M1 23l4.5-2.5L16 26l10.5-5.5L31 23l-15 8z"/></svg>`
Object.assign(ICONS, {
  dashboard:'<rect x="3" y="3" width="7" height="7" rx="1.5"/><rect x="14" y="3" width="7" height="7" rx="1.5"/><rect x="3" y="14" width="7" height="7" rx="1.5"/><rect x="14" y="14" width="7" height="7" rx="1.5"/>',
  sidebar:'<rect x="2.5" y="4" width="19" height="16" rx="2.5"/><path d="M9 4v16"/>',
  expand:'<path d="m8 9 4-4 4 4m-8 6 4 4 4-4"/>',
  map:'<rect x="9" y="3" width="6" height="5" rx="1"/><rect x="2" y="16" width="6" height="5" rx="1"/><rect x="16" y="16" width="6" height="5" rx="1"/><path d="M12 8v4m-7 4v-4h14v4"/>',
  pin:'<path d="M14 3l7 7-4 1-4 5v4L4 11h4l5-4zm-5 13-6 6"/>',
  star:'<path d="m12 2 3 6.6 7 1-5.2 5 1.3 7-6.1-3.4-6.1 3.4 1.3-7L2 9.6l7-1z"/>',
  disk:'<rect x="2" y="12" width="20" height="8" rx="2"/><path d="m2 14 4-10h12l4 10M6 16h.1M10 16h.1"/>',
  rise8:'<path d="M5 19 19 5M6 5h13v13"/>', fall8:'<path d="M5 5l14 14M6 19h13V6"/>'
})
// Distinct silhouettes keep an app recognizable across the map, table and shortcuts.
const marks8 = {
  telema:['#6356ed','<path d="M3 5h18l-3 5h-5l-4 10H4l4-10H3z"/>'],
  teme:['#f26141','<path d="M3 5h18v4h-7v11h-4V9H3z"/><path opacity=".6" d="M16 11h4v9h-4z"/>'],
  bingegy:['#ce55ad','<path d="M5 4h8a4 4 0 0 1 3 7.1A4.6 4.6 0 0 1 14 20H5z"/><path fill="#ce55ad" d="M10 8l6 4-6 4z"/>'],
  beleteye:['#0caa89','<path d="M3 13 12 2l9 11-5 6-4-5-4 5z"/><circle cx="12" cy="10" r="2" fill="#0caa89"/>'],
  biobele:['#3182ee','<path d="M12 12Q-1 14 4 4q8-2 8 8M12 12Q10-1 20 4q2 8-8 8M12 12q13-2 8 8-8 2-8-8M12 12q2 13-8 8-2-8 8-8"/>'],
  countlytics:['#3266db','<rect x="4" y="12" width="4" height="8" rx="1"/><rect x="10" y="8" width="4" height="12" rx="1"/><rect x="16" y="4" width="4" height="16" rx="1"/>'],
  almanica:['#1a9a71','<path d="M2 19 12 3l10 16h-5l-5-8-5 8z"/>']
}
function mark8(a) {
  const [color,path] = marks8[a.id] || [`hsl(${Number(a.hue)||220} 56% 46%)`,'']
  return `<span class="mark8" style="--mark:${color}" aria-hidden="true">${path?`<svg fill="white" viewBox="0 0 24 24">${path}</svg>`:esc(a.name[0].toUpperCase())}</span>`
}
const navigation8 = [
  ['','dashboard','Overview'],['apps','box','Apps'],['deployments','rocket','Deployments'],['servers','server','Servers'],
  ['addresses','globe','Addresses'],['backups','database','Backups'],['alerts','bell','Alerts'],['activity','pulse','Activity']
]
function sidebar8(){
  const count = openProblems().length
  const nav = ([path,icon,name]) => `<a href="#/${path}" ${area()===(path||'home')?'aria-current="page"':''}>
    ${ic(icon)}<span>${name}</span>${path==='alerts'&&count?`<em>${count}</em>`:path==='deployments'&&running().length?'<i class="dot8 busy8"></i>':''}</a>`
  const pins = W.pins.map(appOf).filter(Boolean)
  return `<a class="brand8" href="#/">${brand8}Stackstead</a>
    <nav class="rail8" aria-label="Main">
      <h3>Workspace</h3>${navigation8.map(nav).join('')}
      <h3>Pinned apps<button data-act="pins8" aria-label="Manage pinned apps" data-tip="Manage pinned apps">${ic('plus','sm')}</button></h3>
      ${pins.map(a=>`<a href="#/app/${a.id}" class="pin8" ${R.name==='app'&&R.id===a.id?'aria-current="location"':''}>${mark8(a)}<span>${esc(a.name)}</span><i class="dot8 ${appState(a).tone}" data-tip="${esc(appState(a).word)}"></i></a>`).join('')||'<button data-act="pins8">Pin an app</button>'}
    </nav>
    <div class="rail8 foot8">${nav(['settings','gear','Settings'])}
      <a href="#/server/control-01" class="health8"><i class="dot8"></i><span>Control server</span>${ic('right','sm')}</a>
    </div>
    <a class="person8" href="#/settings/people"><strong>${esc(S.me.initials)}</strong><span>${esc(S.me.name)}<small>${esc(S.me.role)}</small></span>${ic('right','sm')}</a>`
}
function top8(){
  const label=S.ui.theme==='dark'?'Use light theme':'Use dark theme'
  const cr=crumbs()
  document.title=`${R.name==='home'?'Overview':last(cr)[0]} · Stackstead 9`
  return `<button class="tool8" data-act="nav" aria-label="Toggle navigation">${ic('sidebar')}</button>
    <span class="rule8"></span><div class="rel">
    <button class="org8" data-act="menu" data-a="org8" aria-expanded="${S.ui.menu==='org8'}"><b>${esc(S.workspace.short)}</b><span>${esc(S.workspace.name)}</span>${ic('expand','sm')}</button>
    ${S.ui.menu==='org8'?`<div class="menu orgmenu8"><a href="#/settings">${ic('gear')}Workspace settings</a><a href="#/settings/people">${ic('users')}People and access</a></div>`:''}</div>
    ${cr.length>1?`<nav class="trail8">${cr.map(([name,path])=>`<span>/</span>${path?`<a href="#/${path}">${esc(name)}</a>`:`<b>${esc(name)}</b>`}`).join('')}</nav>`:''}
    <span class="grow"></span>
    <button class="search8" data-act="palette" aria-label="Search workspace">${ic('search','sm')}<span>Search anything...</span><kbd>Ctrl K</kbd></button>
    <button class="tool8" data-act="theme" aria-label="${label}" data-tip="${label}">${ic(S.ui.theme==='dark'?'sun':'moon')}</button>
    <a class="tool8" href="#/alerts" aria-label="Alerts">${ic('bell')}${openProblems().length?'<i></i>':''}</a>
    <button class="ask8" data-act="ai" aria-label="Ask Stackstead" data-tip="Ask Stackstead (Ctrl J)">${ic('sparkle')}<span>Ask AI</span></button>`
}
// Keep simulation state and the palette, assistant and change confirmations in sync.
chrome = function(){
  const side=$('#side'), offset=side.querySelector('nav')?.scrollTop||0
  side.innerHTML=sidebar8()
  side.querySelector('nav').scrollTop=offset
  side.classList.toggle('open',S.ui.navOpen)
  $('#navveil').hidden=!S.ui.navOpen
  $('#top').innerHTML=top8()
  document.body.classList.toggle('ai-open',!!S.ai?.open)
  document.body.dataset.view=R.name
  drawPending()
  drawLayer()
  drawAI()
  const active=$('.tabs a.on')
  if(active&&!$('.browse81')){
    active.setAttribute('aria-current','page')
    active.parentElement.insertAdjacentHTML('beforeend',`<button class="browse81 btn sm" data-act="tabs81">All sections ${ic('down','sm')}</button>`)
  }
}
ACT.tabs81=()=>show8('All sections',`<nav class="picker8">${$$('.tabs a').map(a=>a.outerHTML).join('')}</nav>`)
ACT.nav=()=>{
  if(matchMedia('(max-width:1000px)').matches) S.ui.navOpen=!S.ui.navOpen
  else document.body.classList.toggle('fold8')
  chrome()
}
ACT.theme=()=>{
  S.ui.theme=S.ui.theme==='light'?'dark':'light'
  document.documentElement.dataset.theme=S.ui.theme
  try{localStorage.setItem('stackstead-v9-theme',S.ui.theme)}catch{}
  chrome()
}
function show8(title,html){
  inspect.innerHTML=`<header><h2 id="inspectTitle">${title}</h2><button class="tool8" data-act="close8" aria-label="Close">${ic('x')}</button></header>${html}`
  if(!inspect.open) inspect.showModal()
}
ACT.close8=()=>inspect.close()
ACT.pins8=()=>show8('Pinned apps',`<div class="picker8">${S.apps.map(a=>`<button data-act="pin8" data-a="${a.id}" aria-pressed="${W.pins.includes(a.id)}">${mark8(a)}${esc(a.name)}${ic('pin','sm')}</button>`).join('')}</div>`)
ACT.pin8=(id,button)=>{
  W.pins=W.pins.includes(id)?W.pins.filter(x=>x!==id):[...W.pins,id]
  button.setAttribute('aria-pressed',W.pins.includes(id))
  try{localStorage.setItem('stackstead-v9-pins',JSON.stringify(W.pins))}catch{}
  chrome()
}
ACT.incident8=id=>{
  const p=openProblems().find(p=>p.id===id)
  if(!p) return
  const next={
    memory:'Increase the memory limit and restart just the worker. The website stays online.',
    build:'Give the build more memory and try again. Visitors stay on the current version until the new one passes its checks.',
    disk:'Remove unused images. App data, backups and images needed for rollback stay in place.'
  }
  const evidence={memory:'Inspect worker logs',build:'View failed step',disk:'View server capacity'}
  show8('Review alert',`<section>${problemHTML(p)}<p class="explain8">${next[p.kind]}</p>
    <button class="evidence81" data-act="investigate81" data-a="${p.id}">${evidence[p.kind]} ${ic('arrow','sm')}</button></section>`)
}
inspect.addEventListener('click',e=>{
  const action=e.target.closest('[data-act]')?.dataset.act
  if(e.target===inspect){
    const r=inspect.getBoundingClientRect()
    if(e.clientX<r.left||e.clientX>r.right||e.clientY<r.top||e.clientY>r.bottom) inspect.close()
  } else if(action==='fixPick'){
    const [id,mb]=e.target.closest('[data-act]').dataset.a.split(':')
    S.ui.fixPick[id]=Number(mb)
    ACT.incident8(id)
    inspect.querySelector('[data-a="'+id+':'+mb+'"]')?.focus()
    e.stopPropagation()
  } else if(e.target.closest('a') || (action && !['pin8','toggle81','shift81','reset81'].includes(action))) inspect.close()
})
window.addEventListener('hashchange',()=>inspect.close())
$('#side').addEventListener('click',event=>{
  const link=event.target.closest('a')
  if(S.ui.navOpen && link && link.hash===(location.hash||'#/')){
    S.ui.navOpen=false
    chrome()
  }
})
matchMedia('(max-width:1000px)').addEventListener('change',()=>{
  S.ui.navOpen=false
  chrome()
})
function startWorkspace(){
  // The host list and the app page should agree on which address visitors see.
  const telema=appOf('telema')
  const syncMain=()=>{
    const domains=dom7List(telema)
    telema.address=domains.find(d=>d.main)?.name||telema.address
    for(const row of S.addresses.filter(x=>x.app===telema.id)){
      const domain=domains.find(d=>d.name===row.host)
      if(domain) row.kind=domain.redirect?'redirect':domain.own?'own':'app'
    }
  }
  syncMain()
  for(const key of ['dom7Main','dom7Serve']){
    const change=ACT[key]
    ACT[key]=value=>{ change(value);syncMain();render() }
  }
  // The optional reachability exercise is separate from the healthy public addresses.
  const reachExercise=new URLSearchParams(location.search).has('reach')
  const reachCheck=srvUnreachable
  srvUnreachable=server=>reachExercise&&reachCheck(server)
  const theme=new URLSearchParams(location.search).get('theme')
  let saved
  try {
    saved=localStorage.getItem('stackstead-v9-theme')
    const pins=JSON.parse(localStorage.getItem('stackstead-v9-pins'))
    if(Array.isArray(pins)) W.pins=pins.filter(id=>appOf(id))
  } catch {}
  boot()
  document.documentElement.dataset.theme=S.ui.theme=(theme||saved)==='dark'?'dark':'light'
  chrome()
}
