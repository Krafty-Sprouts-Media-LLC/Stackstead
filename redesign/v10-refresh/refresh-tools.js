// Recompose the existing wired controls into task-oriented tool views.
// Move the live elements so editors keep their focus, masking and confirmation handlers.
function makeBox10(tag,cls,html=''){
 const e=document.createElement(tag);e.className=cls;e.innerHTML=html;return e
}
function termDesk10(root){
 const session=root.querySelector('.t7-panel'),commands=root.querySelector('.commands82')
 if(!session||!commands)return
 const target=root.querySelector('.places82'),warning=root.querySelector('.sv7-warn'),note=root.querySelector('.l7-note')
 const frame=makeBox10('section','termdesk10')
 const side=makeBox10('aside','termShelf10 panel8')
 const work=makeBox10('div','termSurface10')
 if(warning){
  warning.innerHTML=ic('shield','sm')+'<span>Owner access · A live server session affects every app on this machine. Commands here are simulated.</span>'
  work.append(warning)
  const head=document.querySelector('#page .app-head')
  if(head)head.outerHTML='<header class="hostTitle10"><div>'+serverMark82(srvOf(R.id))+'<div><h1>Server terminal</h1><p>'+esc(srvOf(R.id).name)+' · '+esc(srvOf(R.id).ip)+'</p></div></div><a class="btn" href="#/server/'+R.id+'/settings">'+ic('gear','sm')+'Settings</a></header>'
 }
 if(target){
  const destinations=makeBox10('div','termTargets10 places82')
  target.querySelectorAll('button').forEach(b=>{b.setAttribute('aria-pressed',b.classList.contains('on'));destinations.append(b)})
  work.append(destinations)
 }
 const top=session.querySelector('.t7-top')
 top.insertAdjacentHTML('afterbegin',ic('terminal','sm'))
 if(!session.querySelector('[data-act=termEnd],[data-act=endSrvTerm]')){
  commands.querySelectorAll('button').forEach(b=>{b.disabled=true})
  session.querySelector('[data-act=t7Clear]').hidden=true
  const box=session.querySelector('.t7-in')
  if(box)box.replaceWith(makeBox10('div','endTerm10',button10('resumeShell10','Reconnect',session.querySelector('[data-act=t7Clear]').dataset.a,'sm','refresh')))
 }
 work.append(session)
 side.innerHTML=`<header><h2>${ic('terminal','sm')}Quick commands</h2></header><p>Select a command, then press Enter in the terminal to run the simulation.</p>`
 if(!session.querySelector('#term-in'))side.querySelector('p').textContent='Reconnect to use quick commands.'
 commands.querySelectorAll('button').forEach(b=>{b.append(makeBox10('i','',ic('left','sm')));side.append(b)})
 if(note)side.append(note)
 frame.append(work,side)
 root.replaceChildren(frame)
}
ACT.resumeShell10=key=>{delete S.ui.terms[key];render();$('#term-in')?.focus()}
function routeCards10(root){
 const page=root.querySelector('.network82')
 if(!page)return
 for(const row of page.querySelectorAll('.dm7-row:not(.dm7-in)')){
  const [domain,behavior,https,dns,actions]=row.children
  if(!actions||!dns||!domain.classList.contains('dm7-a'))continue
  const view=makeBox10('article','domainLine10')
  const head=makeBox10('div','domainTitle10',`<span>${ic('globe')}</span>`)
  head.append(domain,actions)
  const data=makeBox10('div','domainData10')
  for(const [label,el,icon] of [['Routing',behavior,'route'],['Certificate',https,'lock'],['DNS',dns,'server']]){
   const cell=makeBox10('div','',`<small>${ic(icon,'sm')}${label}</small>`)
   cell.append(el);data.append(cell)
  }
  view.append(head,data);row.replaceWith(view)
 }
 page.querySelectorAll('.dm7-table:has(.domainLine10)>.dm7-head').forEach(e=>e.remove())
 const priv=page.querySelector('.dm7-sec:has(.dm7-in)')
 if(priv){
  for(const row of priv.querySelectorAll('.dm7-row.dm7-in')){
   const cells=Array.from(row.children)
   if(cells.length!==4)continue
   const entry=makeBox10('article','privateRoute10')
   const labels=['Part','Private address','Reached by','Public access']
   cells.forEach((c,i)=>{const item=makeBox10('div','',`<small>${labels[i]}</small>`);item.append(c);entry.append(item)})
   row.replaceChildren(entry);row.classList.add('privateGrid10')
  }
  if(priv.querySelector('.privateGrid10'))priv.querySelector('.dm7-head')?.remove()
 }
}
function copiesDesk10(root){
 const grid=root.querySelector('.e7b')
 if(!grid)return
 for(const row of grid.querySelectorAll('.e7b-row')){
  const [name,state,branch,release,address,server,actions,...other]=Array.from(row.children)
  if(!actions)continue
  const preview=row.classList.contains('e7b-p')
  const item=makeBox10('article','envItem10'+(row.classList.contains('is-prod')?' envProd10':''))
  const head=makeBox10('div','envTop10',`<span>${ic(preview?'branch':'layers')}</span>`)
  head.append(name,state,actions)
  const meta=makeBox10('div','envData10')
  for(const [label,el] of [[preview?'Author':'Branch',branch],['Version',release],['Address',address],[preview?'Memory':'Server and memory',server]]){
   if(!el.textContent.trim())continue
   const cell=makeBox10('div','',`<small>${label}</small>`);cell.append(el);meta.append(cell)
  }
  item.append(head,meta,...other);row.replaceWith(item)
 }
 grid.querySelectorAll('.e7b-table:has(.envItem10)>.e7b-head').forEach(el=>el.remove())
 grid.querySelectorAll('.e7b-table').forEach(e=>e.classList.add('envTable10'))
}
function variableDesk10(root){
 const vars=root.querySelector('.v7v')
 if(!vars)return
 const controls=vars.querySelector('.v7-bar'),needed=vars.querySelector('.v7-needs'),note=vars.querySelector('.v7-say'),table=vars.querySelector('.v7-table')
 const pane=makeBox10('div','variableDesk10'),side=makeBox10('aside','variableShelf10')
 if(needed)side.append(needed)
 if(note)side.append(note)
 if(table&&controls){
  const tools=makeBox10('section','variableTools10')
  const scope=controls.querySelector('.seg'),mode=controls.querySelector('.seg.sm')
  if(scope&&scope!==mode)tools.append(scope)
  if(mode)tools.append(mode)
  if(tools.childElementCount)vars.before(tools)
  const search=controls.querySelector('label')
  if(search)table.querySelector('header')?.append(search)
  if(!controls.querySelector('button,input,select'))controls.remove()
  for(const g of table.querySelectorAll('.v7-group'))g.insertAdjacentHTML('afterbegin',ic('layers','sm'))
 }
 vars.before(pane)
 pane.append(vars,side)
}
function rebuildTool10(tab){
 const root=$('#page .tab-body')
 if(!root)return
 root.classList.add('refreshTool10')
 if(tab==='terminal')termDesk10(root)
 if(tab==='domains')routeCards10(root)
 if(tab==='variables')variableDesk10(root)
 if(tab==='environments')copiesDesk10(root)
}
// Resolve bookmarked comparison tabs before building either sidebar or the page.
const readPreviewRoute10=route
route=()=>{
 const r=readPreviewRoute10()
 if(r.name==='app'&&r.tab){
  const tab=r.tab.replace(/-(?:[123]|7[ab])$/,'')
  if(tab==='way')r.tab='way-2'
  else if(tab==='changes')r.tab='overview'
  else if(APP_TABS.some(([k])=>k===tab))r.tab=tab
 }
 return r
}
const appBeforeRefresh10=VIEWS.app
const serverBeforeTools10=VIEWS.server
VIEWS.server=r=>{
 const html=serverBeforeTools10(r)
 if(r.tab==='terminal')afterRender.push(()=>rebuildTool10('terminal'))
 return html
}
VIEWS.app=r=>{
 const tab=r.tab
 const output=appBeforeRefresh10(r)
 if(['variables','domains','terminal','environments'].includes(tab))afterRender.push(()=>rebuildTool10(tab))
 return output
}
const oldTasks10=tabWay
tabWay2=a=>{
 const n=a.todo.filter(t=>t.done).length
 const frag=makeBox10('div','',oldTasks10(a))
 const blocks=Array.from(frag.querySelectorAll('.cols>div:first-child>.sec'))
 const side=frag.querySelector('.side-col')
 return `<div class="reviewShell10 setupView10"><a class="link" href="#/app/${a.id}">${ic('left','sm')}Back to ${esc(a.name)}</a><h1>Setup checklist</h1>
 <div class="setupLayout10"><div><section class="panel8 setupScore10">${ring(n,Math.max(1,a.todo.length))}<div><h2>${n} of ${a.todo.length} tasks complete</h2><p>Keep track of the changes ${esc(a.name)} still needs before deployment.</p></div></section>
 ${blocks.map((b,i)=>`<section class="panel8 setupBlock10">${b.innerHTML.replace('>To do<','>Tasks<')}</section>`).join('')}</div>
 <aside>${side?.innerHTML||''}</aside></div></div>`
}

// Missing and inaccessible resources share one recovery view.
VIEWS.notfound=()=>`<section class="lostLink10">
 <div aria-hidden="true">${ic('layers','lg')}<span></span>${ic('compass','lg')}<span></span>${ic('server','lg')}</div>
 <small>404 · Workspace link</small><h1>This page is unavailable</h1>
 <p>The link may be out of date or belong to a different workspace. Search for the app or server, or switch workspaces from the top bar.</p>
 <footer><a class="btn" href="#/">${ic('home','sm')}Overview</a>${primary10('palette','Search workspace','','search')}</footer>
 </section>`
