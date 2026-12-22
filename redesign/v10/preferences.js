// V10 settings share the simulation's field definitions, defaults and change actions.
// The URL owns both the selected part and group, including when navigating with Back.
const drafts82 = new Map()
const labels82 = {parts:'Manage parts',previews:'Copies & previews',deploys:'Deployment',notify:'Notifications'}
const icons82 = {previews:'copy',code:'branch',parts:'layers',danger:'alert',general:'sliders'}
const titlePref82 = sec=>labels82[sec.id]||sec.name
const iconPref82 = sec=>icons82[sec.id]||sec.icon||'gear'
const isPrefs82 = ()=>R.name==='settings'||(['app','server'].includes(R.name)&&R.tab==='settings')
function model82(){
  const workspace=R.name==='settings',app=R.name==='app'
  const item=workspace?S.workspace:app?appOf(R.id):srvOf(R.id)
  const targets=app?s2Targets(item):[{thing:item,name:item.name,scope:workspace?'workspace':item.role==='control'?'control':'server'}]
  if(app)for(const p of item.parts.filter(p=>p.external))targets.push({scope:'pext',thing:s2Thing(item,p),name:p.name})
  const [first,second]=(workspace?R.id||'':R.sub||'').split(':')
  const target=targets.find(t=>t.thing.part?.id===first)||targets[0]
  const group=target.thing.part?second:first
  const sections=SETTINGS[target.scope]
  const active=sections.find(s=>s.id===group)||sections[0]
  const base=workspace?'settings':R.name+'/'+item.id+'/settings'
  const url=(t,s)=>'#/'+base+'/'+(t.thing.part?t.thing.part.id+(s?':':''):'')+(s?s.id:'')
  const search=S.ui.sFind.trim().toLowerCase(),filtered=!!search||S.ui.sOnly
  return {workspace,app,item,targets,target,active,sections,base,url,search,filtered}
}
function resetFilters82(){S.ui.sFind='';S.ui.sOnly=false;S.ui.sEdit=null}
ACT.clearPrefs82=()=>{resetFilters82();render()}
ACT.prefLink82=(key,button)=>{
  resetFilters82()
  if(button.hash===location.hash){S.ui.navOpen=false;render({top:true})}
}
window.addEventListener('hashchange',()=>{
  if(isPrefs82()){resetFilters82();$('#scroll').scrollTop=0}
},true)

function prefsMenu82(){
  const {workspace,app,item,targets,target,active,sections,base,url,filtered}=model82()
  const part=target.thing.part
  const back=workspace?'':R.name+'/'+item.id
  const link=sec=>{
    const here=!filtered&&active===sec
    const changed=!sec.custom&&sLines(target.scope,target.thing,sec).some(l=>sChanged(target.scope,target.thing,l))
    return `<a class="item82 group82 ${sec.id==='danger'?'risk82':''}" href="${url(target,sec)}" data-act="prefLink82" ${here?'aria-current="page"':''}>${ic(iconPref82(sec))}<span>${esc(titlePref82(sec))}</span>${changed?'<i class="dot8 live" data-tip="Changed from defaults"></i>':''}</a>`
  }
  return `<a class="back82" href="#/${back}">${ic('left')}<span>${workspace?'Overview':'Back to '+esc(item.name)}</span></a>
  ${workspace?`<div class="switch82">${ic('gear')}<b>Workspace</b></div>`:`<button class="switch82" data-act="switch82" aria-label="Switch ${app?'app':'server'}">${app?mark8(item):serverMark82(item)}<b>${esc(item.name)}</b>${ic('expand','sm')}</button>`}
  <div class="sections82 prefnav82">
    ${part?`<a class="item82" href="#/${base}" data-act="prefLink82">${ic('left')}App settings</a>`:''}
    <h3>${part?esc(part.name):workspace?'Settings':app?'App settings':'Server settings'}</h3>
    ${sections.filter(s=>s.id!=='danger').map(link).join('')}
    ${app?`<h3>Parts <span>${targets.length-1}</span></h3>${targets.slice(1).map(t=>{
      const p=t.thing.part
      const state=p.external?{tone:'mute',word:'External'}:partState(p)
      return `<a href="${url(t)}" data-act="prefLink82" class="item82 target82" ${target===t?'aria-current="location"':''}>
        ${partMark82(p,item)}<span>${esc(t.name)}</span>
        <i class="dot8 ${p.external?'mute':state.tone}" aria-label="${esc(state.word)}" data-tip="${esc(state.word)}"></i></a>`
    }).join('')}`:''}
    ${sections.filter(s=>s.id==='danger').map(link).join('')}
  </div>`
}
const draftKey82=(scope,thing,l)=>[scope,thing.id||'ws',l.k].join('|')
INPUT.draft82=(value,el)=>{
  const {scope,thing,l}=sFind(el.dataset.a)
  if(value===String(sVal(scope,thing,l)??''))drafts82.delete(el.dataset.a)
  else drafts82.set(el.dataset.a,value)
  updateButtons82(el.closest('.edit82'))
}
function updateButtons82(box){
  const inputs=[...box.querySelectorAll('[data-in=draft82]')]
  const dirty=inputs.some(el=>drafts82.has(el.dataset.a))
  box.querySelector('[data-act=discard82]').disabled=!dirty
  box.querySelector('[data-act=saveIdentity82]').disabled=!dirty||inputs.some(el=>el.required&&!el.value.trim())
}
ACT.discard82=(_,btn)=>{
  for(const el of btn.closest('.edit82').querySelectorAll('input')) drafts82.delete(el.dataset.a)
  render()
}
ACT.saveIdentity82=(_,btn)=>{
  const changes=[...btn.closest('.edit82').querySelectorAll('input')].map(el=>[el.dataset.a,el.value.trim()])
  for(const [key,v] of changes){
    if(!drafts82.has(key))continue
    const {scope,thing,l}=sFind(key)
    drafts82.delete(key)
    if(l)sPut(scope,thing,l,v)
  }
  render()
}
function edit82(target,lines){
  const {scope,thing}=target
  const fields=lines.map(l=>{
    const key=draftKey82(scope,thing,l)
    const value=drafts82.get(key)??sVal(scope,thing,l)
    const label=scope==='app2'?({name:'App name',what:'Description'})[l.k]||l.label:l.label
    return `<label id="set-general-${esc(l.k)}">${esc(label)}
      <input class="input" id="identity-${esc(l.k)}" value="${esc(value)}" data-in="draft82" data-a="${esc(key)}" ${l.k==='name'?'required':''}></label>`
  }).join('')
  afterRender.push(()=>$$('.edit82').forEach(updateButtons82))
  return `<div class="edit82">${fields}
    <footer><button class="btn ghost" data-act="discard82" disabled>Discard</button><button class="btn primary" data-act="saveIdentity82" disabled>Save changes</button></footer></div>`
}

function field82(t,s,l,many){
  const {scope,thing}=t, key=draftKey82(scope,thing,l), changed=sChanged(scope,thing,l)
  const help=l.hint||l.tip||''
  const policy=l.apply==='deploy'?'Next deployment':l.apply==='restart'?'Restarts part':''
  const def=l.def!==undefined?'Default value is '+sLabel(thing,l,sDef(thing,l)):''
  const tip=[l.hint?l.tip:'',def,applyWord(l)].filter(Boolean).join('. ')
  let control=sControl(scope,thing,l)
  if(l.type==='text' && S.ui.sEdit!==key){
    const value=sVal(scope,thing,l)
    control=`<button class="inline82" data-act="sEdit" data-a="${esc(key)}" aria-label="Edit ${esc(l.label)}"><span>${esc(value||l.empty||'Empty')}</span>${ic('pencil82','sm')}</button>`
  }
  return `<div class="field82" id="set-${many?esc(thing.id)+'-':''}${s.id}-${l.k}">
    <div><strong>${esc(l.label)} ${tip?hint(tip):''}</strong>${policy?`<small>${policy}</small>`:''}${help?`<p>${esc(help)}</p>`:''}</div>
    <div class="value82">${changed?`<button class="link small" data-act="sReset" data-a="${esc(key)}">Reset</button>`:''}${control}</div></div>`
}
ICONS.pencil82='<path d="M4 16 16 4a2.8 2.8 0 0 1 4 4L8 20l-5 1zM14 6l4 4"/>'
function groupCard82(m,t,s){
  const {scope,thing}=t
  const {filtered,search}=m
  const name=titlePref82(s)
  const matches=text=>String(text).toLowerCase().includes(search)
  let body=''
  const general=!filtered&&s.id==='general'&&scope==='app2'
  const first=s===SETTINGS[scope][0]
  const identity=first?settingsResource82(m,t):null
  const row=identity&&(!S.ui.sOnly||identity.config)&&matches(identity.title+' icon initials colour '+(identity.kind==='app'?'logo favicon ':'')+t.name)?identityRow82(identity):''
  if(s.custom){
    if(scope==='workspace'&&!S.ui.sOnly&&matches([name,...S.people.flatMap(x=>[x.name,x.email])].join(' ')))body=`<div class="people82">${people7()}</div>`
    if(scope==='app2'&&!filtered)body=inventoryPrefs82(m,true)
  }else{
    const lines=sLines(scope,thing,s).filter(l=>
      matches([t.name,s.name,name,l.label,l.tip,l.hint,l.k==='what'?'Description':''].join(' '))&&(!S.ui.sOnly||sChanged(scope,thing,l)))
    if(!lines.length&&!row)return ''
    body=general?edit82(t,lines.filter(l=>l.type==='text')):lines.map(l=>field82(t,s,l,filtered)).join('')
  }
  body=row+body
  if(!body)return ''
  const id=filtered?(thing.part?.id||scope)+'-':''
  const heading=general?'App identity':name
  const danger=s.id==='danger'
  return `<section id="s7-${esc(id+s.id)}" class="s7-sec panel8 groupcard82 ${danger?'danger82':''}">
    <header><h2>${ic(general?'box':iconPref82(s))}${filtered?esc(t.name)+' / ':''}${esc(heading)}</h2>
      ${filtered?`<a class="jump8" data-act="prefLink82" href="${m.url(t,s)}">Open ${ic('arrow','sm')}</a>`:''}</header>
    ${danger?`<p class="caution82">Review changes to ${esc(t.name)} carefully. Check your backups before deleting data.</p>`:''}
    ${body}</section>`
}

function context82(m){
  const {item,app,target,base}=m
  const part=target.thing.part
  const link=(name,value,path,icon)=>`<a href="#/${path}">${ic(icon)}<span><small>${esc(name)}</small><b>${esc(value)}</b></span>${ic('right','sm')}</a>`
  if(!app)return `<aside class="context82 panel8"><header><h2>${serverMark82(item)}${esc(item.name)}</h2></header>${live('load8',item.id)}
    ${link('Server overview',item.role==='control'?'Control server':plural(appsOn(item.id).length,'app'),'server/'+item.id,'dashboard')}</aside>`
  const root='app/'+item.id
  if(part)return `<aside class="context82 panel8"><header><h2>${partMark82(part,item)}${esc(part.name)}</h2></header>
    <div class="partstats82">${part.external?badge8('mute','External'):badge8(partState(part).tone,partState(part).word)}<p>${esc(part.tech)}</p>
    ${part.external?'':`<p>${fmtMb(part.mem)} of ${fmtMb(part.memLimit)} memory</p>`}</div>
    ${part.external?link('Connection','Variables',root+'/variables','braces'):`<a href="#/${root}/logs" data-act="partLogs81" data-a="${part.id}">${ic('logs')}View logs ${ic('right','sm')}</a>`}
    ${link('App',item.name,base,'gear')}</aside>`
  const d=liveDep(item.id)
  const server=srvOf(envServer(item))
  return `<aside class="context82 panel8"><header><h2>${ic('layers')}Environment</h2></header>
    ${link('Server',server?.name||envServer(item),'server/'+envServer(item),'server')}
    ${link('Primary address',envAddress(item)||'Private',root+'/domains','globe')}
    ${link(item.repo?'Repository':'Image',item.repo||item.image||'Source settings',base+'/code',item.repo?'github':'box')}
    ${d?link('Live deployment',d.commit+' · '+rel8(d.at),'deploy/'+d.id,'rocket'):''}
    ${link('Backups',s2Kept(item).length?plural(s2Kept(item).length,'part')+' protected':'View policy',base+'/backups','database')}
    </aside>`
}
function inventoryPrefs82(m,manage=false){
  const rows=m.targets.slice(1).map(t=>{
    const p=t.thing.part,st=p.external?{tone:'mute',word:'External'}:partState(p)
    return `<a href="${m.url(t)}">${partMark82(p,m.item)}<b>${esc(p.name)}</b><span>${p.external?esc(p.tech.split(',')[0]):fmtMb(p.memLimit)+' limit'}</span>
      ${badge8(st.tone,p.status==='failing'?'Restarting':st.word)}${ic('right','sm')}</a>`
  }).join('')
  if(manage)return `<div class="paths82">${rows}<div class="s7-add"><button class="btn sm" data-act="s2AddPart">${ic('plus','sm')}Add a part</button></div></div>`
  return `<section class="panel8 paths82"><header><h2>${ic('layers')}App parts ${amount8(m.targets.length-1)}</h2>${jump8(m.base+'/parts','Manage parts')}</header>${rows}</section>`
}
function preferences82(){
  const m=model82()
  const {target,targets,active,filtered,item,workspace,app}=m
  const part=target.thing.part
  const count=sum(targets,s2Changed)+(LATER?targets.filter(t=>settingsResource82(m,t)?.config).length:0)
  const body=(filtered?targets:[target]).map(t=>(filtered?SETTINGS[t.scope]:[active]).map(s=>groupCard82(m,t,s)).join('')).join('')
  const title=filtered?'Search results':part?esc(part.name)+' settings':app?'App settings':workspace?'Workspace settings':item.role==='control'?'Control server settings':'Server settings'
  const general=app&&!filtered&&active.id==='general'
  const aside=!filtered&&!workspace&&active.id!=='parts'&&active.id!=='danger'
  const menu=workspace?`<nav aria-label="Workspace settings">${m.sections.map(s=>`<a href="${m.url(target,s)}" data-act="prefLink82" ${s===active?'aria-current="page"':''}>${ic(iconPref82(s),'sm')}${esc(titlePref82(s))}</a>`).join('')}</nav>`:''
  return `<div class="pref82">
    <header class="prefhead82"><div><h1>${title}</h1>${app?envSwitch(item):''}</div>
      <div class="query82"><label>${ic('search','sm')}<input type="search" id="sfind" placeholder="Search all settings" aria-label="Search all settings" data-in="sFind" value="${esc(S.ui.sFind)}"></label>
      <button class="btn sm" data-act="sOnly" aria-pressed="${S.ui.sOnly}">${ic('sliders','sm')}Changed only ${count?amount8(count):''}</button>
      ${filtered?'<button class="link" data-act="clearPrefs82">Clear</button>':''}</div></header>
    ${app?envBanner(item):''}
    ${workspace?'':`<button class="btn mobileprefs82" data-act="nav">${ic('sidebar')}${esc(titlePref82(active))} ${ic('down','sm')}</button>`}
    <div class="${workspace?'settings81 ':''}prefgrid82 ${aside?'with82':''}">${menu}
      <div class="dash8">${body||`<button class="panel8 empty8" data-act="clearPrefs82">No matching settings. Clear filters</button>`}
        ${general?inventoryPrefs82(m):''}</div>
      ${aside?context82(m):''}
    </div></div>`
}

