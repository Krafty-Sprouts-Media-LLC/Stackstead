// The offline V10 preview shares panel framing without replacing the editors' event handlers.
const drawerHead10=(icon,title,context,close,id)=>`<header class="slideHead10"><span class="workIcon10">${ic(icon,'lg')}</span>
 <div><small>${esc(context)}</small><h2 tabindex="-1" id="${id}">${esc(title)}</h2></div>
 <button class="tool8" aria-label="Close panel" data-act="${close}">${ic('x')}</button></header>`
const drawerNames10={
 'Review alert':['bell','Alert details'],'Log context':['logs','Diagnostics'],'New':['plus','Create or import'],
 'Pinned apps':['pin','Pinned apps'],'Switch app':['apps','Switch app'],'Switch server':['server','Switch server'],
 'Customize overview':['sliders','Customize overview'],'All sections':['sidebar','All sections'],
 'Choose an app for the database':['database','Choose an app']
}
show8=(title,html)=>{
 const [icon,label]=drawerNames10[title]||['layers',title]
 const same=inspect.open&&inspect.dataset.panelName===title
 const y=same?inspect.querySelector('.slideBody10')?.scrollTop||0:0
 inspect.dataset.panelName=title
 const scope=title==='Log context'||title==='All sections'?last(crumbs())[0]:S.workspace.name
 inspect.innerHTML=drawerHead10(icon,label,scope,'close8','inspectTitle')+`<div class="slideBody10">${html}</div>`
 if(!inspect.open)inspect.showModal()
 inspect.querySelector('#inspectTitle').focus({preventScroll:true})
 inspect.querySelector('.slideBody10').scrollTop=y
}
const managePins10=ACT.pins8
ACT.pins8=()=>{
 managePins10()
 const box=inspect.querySelector('.picker8')
 box.classList.add('pinList10')
 box.insertAdjacentHTML('beforebegin',`<label class="find82">${ic('search')}<input type="search" id="pinSearch10" aria-label="Find an app to pin" placeholder="Find an app"></label>
 <div class="pinSummary10"><b></b><span>Saved in this browser</span></div>`)
 for(const b of box.querySelectorAll('button')){
  const app=appOf(b.dataset.a)
  b.innerHTML=`${mark8(app)}<span>${esc(app.name)}<small>${esc(app.address||app.server)}</small></span>${ic('pin')}`
 }
 box.insertAdjacentHTML('afterend','<p class="pinEmpty10" hidden>No matching app. Try its name or address.</p>')
 const field=$('#pinSearch10')
 field.oninput=()=>{
  for(const b of box.querySelectorAll('button'))b.hidden=!b.textContent.toLowerCase().includes(field.value.trim().toLowerCase())
  $('.pinEmpty10',inspect).hidden=!!box.querySelector('button:not([hidden])')
 }
 countPins10()
 field.focus()
}
function countPins10(){
 const count=inspect.querySelector('.pinSummary10 b')
 if(count)count.textContent=W.pins.length+' of '+S.apps.length+' pinned'
}
const savePin10=ACT.pin8
ACT.pin8=(id,b)=>{savePin10(id,b);countPins10()}

// The application controls already update in place. Keep the draft and its preview together.
const paintMark10=paintEditor82
paintEditor82=()=>{
 paintMark10()
 const title=dialog82.querySelector('#markTitle82')
 title.outerHTML=`<span class="workIcon10">${ic('wand')}</span><div><small>Appearance</small>${title.outerHTML}</div>`
 dialog82.querySelector('header').classList.add('slideHead10')
}
const templatePreview10=ACT.template10
ACT.template10=id=>{
 templatePreview10(id)
 const host=detail10.querySelector('.start10')
 host.querySelector('header').classList.add('slideHead10')
 const body=makeBox10('div','drawerContent10')
 for(const node of Array.from(host.children))if(!node.matches('header,footer'))body.append(node)
 host.querySelector('footer').before(body)
}
for(const d of [dialog82,detail10]){
 d.addEventListener('click',e=>{if(e.target===d&&e.clientX<d.getBoundingClientRect().left)d.close()})
 window.addEventListener('hashchange',()=>d.close())
}
const showGallery10=ACT.gallery10
ACT.gallery10=()=>{
 showGallery10()
 if(gateNames10.includes(R.name))return
 const actions=[['pins','pin','Pins'],['ai','sparkle','Ask AI'],['new','plus','Create'],['alert','bell','Alert'],['template','templates10','Template'],['part','layers','Add part']]
 work10.querySelector('.workBody10').insertAdjacentHTML('afterbegin',`<section class="tryPanels10"><h3>Slide-out panels</h3><div>${actions.filter(([k])=>k!=='alert'||openProblems().length).map(([k,i,label])=>button10('drawerDemo10',label,k,'sm',i)).join('')}</div></section>`)
}
ACT.drawerDemo10=key=>{
 const trigger=focusWork10
 work10.close()
 trigger?.focus({preventScroll:true})
 focusWork10=null
 const demos={pins:ACT.pins8,new:ACT.create82,ai:()=>openAI(),alert:()=>ACT.incident8(openProblems()[0].id),part:()=>newPart10(appOf('telema')),template:()=>ACT.template10(catalog10[0].id)}
 demos[key]()
}

// Keep navigation in both rails. The part list can fold independently of the workspace rail.
const foldedParts10=new Set()
const sideContent10=resource82
resource82=(item,isApp)=>{
 const raw=sideContent10(item,isApp)
 const host=makeBox10('div','',raw)
 const sections=host.querySelector('.sections82')
 if(!sections)return raw
 const switcher=host.querySelector('.switch82')
 if(switcher){
  const name=switcher.querySelector('b')
  name.outerHTML=`<span class="sideName10">${name.outerHTML}<small>${esc(isApp?curEnv(item):item.region)}</small></span>`
 }
 if(isApp){
  const setup=sections.querySelector('h3')
  const links=[['environments','layers','Environments'],['way-2','list','Setup checklist']]
  if(setup){
   const cfg=setup.nextElementSibling
   for(const [key,icon,label] of links){
    const a=makeBox10('a','item82',ic(icon)+'<span>'+label+'</span>')
    a.href='#/app/'+item.id+'/'+key
    if(R.tab===key){sections.querySelector('[aria-current=page]')?.removeAttribute('aria-current');a.setAttribute('aria-current','page')}
    sections.insertBefore(a,cfg)
   }
  }
  const parts=sections.querySelector('h3:has(a[href$="/settings/parts"])')
  if(parts){
   const open=!foldedParts10.has(item.id)
   const manage=parts.querySelector('a')
   parts.innerHTML=`<button data-act="foldParts10" aria-expanded="${open}" aria-controls="partNav10">${ic('down','sm')} Parts <span>${item.parts.length}</span></button>`
   parts.append(manage)
   const list=makeBox10('div','')
   list.id='partNav10';list.hidden=!open
   for(const part of sections.querySelectorAll('.part82'))list.append(part)
   parts.after(list)
  }
 }
 return host.innerHTML
}
ACT.foldParts10=(_,b)=>{
 const closed=b.getAttribute('aria-expanded')==='true'
 if(closed)foldedParts10.add(R.id);else foldedParts10.delete(R.id)
 b.setAttribute('aria-expanded',String(!closed))
 $('#partNav10').hidden=closed
}
const sidebarBase10=drawNavigation82
drawNavigation82=()=>{
 sidebarBase10()
 const side=$('#side')
 const nav=side.querySelector('.global82 nav')
 const create=nav.querySelector('.add82')
 create.querySelector('span').textContent='Create'
 const h=nav.querySelector('.pinsHead10')
 h.querySelector('span').textContent='Pinned apps · '+W.pins.length
 if(!W.pins.length)h.insertAdjacentHTML('afterend','<button class="emptyPins10" data-act="pins8">Pin an app here</button>')
 const close=makeBox10('button','sideClose10',ic('x','sm'))
 close.dataset.act='hideSide10';close.setAttribute('aria-label','Close navigation')
 side.append(close)
 if(!side.classList.contains('double82'))close.classList.add('onRail10')
}
ACT.hideSide10=()=>{if(S.ui.navOpen)ACT.nav()}

// On large screens the assistant sits beside the current page. On phones it covers the page.
const overlayAssistant10=matchMedia('(max-width:1279px)')
let unsent10='',wasOpen10=false
function assistantScope10(){
 return crumbs().map(([label])=>label).filter(Boolean).join(' / ')||'Workspace overview'
}
function aiPrompts10(){
 return `<div class="aiPrompts10">${aiSuggestions().map(q=>`<button data-act="ask" data-a="${esc(q)}">${ic('arrow','sm')}<span>${esc(q)}</span></button>`).join('')}</div>`
}
function aiQueue10(){
 const items=S.suggestions
 return `<div class="aiQueue10"><h3>Changes to review</h3><p>Check the impact of each suggestion before approving it.</p>
 ${items.map(s=>`<article><small>${esc(appOf(s.app)?.name||'Workspace')} · ${agoText(s.at)}</small><h4>${esc(s.title)}</h4><p>${esc(s.why)}</p>
 <footer>${button10('decline','Decline',s.id,'ghost')}${primary10('approve','Approve',s.id,'check')}</footer></article>`).join('')||`<p class="queueEmpty10">${ic('okc')}All caught up. No changes need approval.</p>`}</div>`
}
drawAI=function(){
 const root=$('#ai-root')
 const input=$('#ai-input')
 const active=document.activeElement
 if(input)unsent10=input.value
 const visible=S.ai.open&&!gateNames10.includes(R.name)
 const modal=overlayAssistant10.matches
 const frame=$('.frame')
 if(frame&&!frame.contains(root))frame.inert=visible&&modal
 if(!visible){
  if(wasOpen10){
   root.replaceChildren()
   if(!gateNames10.includes(R.name))$('#top .ask8')?.focus({preventScroll:true})
  }
  wasOpen10=false
  return
 }
 const tab=S.ai.tab,asking=tab==='ask',empty=!S.ai.msgs.length
 const body=asking?(empty?`<div class="aiWelcome10"><h3>What would you like to check?</h3>
 <p>Try a question about this page. You can review suggested changes before applying them.</p>${aiPrompts10()}</div>`:aiChat()):aiQueue10()
 const segment=[['ask','Conversation'],['waiting','Approvals']]
 root.innerHTML=`${modal?'<div class="aiVeil10" data-act="aiClose"></div>':''}
 <aside class="aipanel" aria-labelledby="assistantTitle10" ${modal?'role="dialog" aria-modal="true"':''}>
 ${drawerHead10('sparkle','Ask Stackstead',assistantScope10(),'aiClose','assistantTitle10')}
 <div class="aiTabs10">${segment.map(([id,l])=>`<button data-act="aiTab" data-a="${id}" aria-pressed="${tab===id}">${l}${id==='waiting'?amount8(S.suggestions.length):''}</button>`).join('')}</div>
 <div class="ai-body" id="ai-scroll">${body}</div>
 ${asking?`<div class="ai-foot">
 ${empty||S.ai.busy?'':`<details><summary>Suggested questions</summary>${aiPrompts10()}</details>`}
 <form onsubmit="return false"><input id="ai-input" data-enter="ai" type="text" aria-label="Ask the assistant" placeholder="Ask about this workspace" autocomplete="off">
 <button class="btn primary icon" data-act="aiSend" aria-label="Send question" ${S.ai.busy?'disabled':''}>${ic(S.ai.busy?'spin':'send')}</button></form>
 <small>Offline preview · Sample responses</small></div>`:''}</aside>`
 const next=$('#ai-input')
 if(next)next.value=unsent10
 if(asking&&!empty)$('#ai-scroll').scrollTop=$('#ai-scroll').scrollHeight
 if(next&&active===input)next.focus({preventScroll:true})
 else if(active?.dataset?.act==='aiTab')$('.aiTabs10 [aria-pressed=true]').focus({preventScroll:true})
 wasOpen10=true
}
ACT.aiSend=()=>{
 const input=$('#ai-input')
 if(!input||S.ai.busy||!input.value.trim())return
 const q=input.value.trim()
 input.value=unsent10=''
 askAI(q)
 $('#ai-input')?.focus()
}
overlayAssistant10.addEventListener('change',()=>{if(S.ai.open)drawAI()})
document.addEventListener('keydown',e=>{
 if(e.key!=='Tab'||!overlayAssistant10.matches||!wasOpen10||$('dialog[open],#layer [role=dialog]'))return
 const items=focusables82($('.aipanel'))
 if(!$('.aipanel').contains(e.target)||e.target===(e.shiftKey?items[0]:items.at(-1))){
  e.preventDefault();(e.shiftKey?items.at(-1):items[0])?.focus()
 }
},true)

// Show the impact before the user applies the existing simulated fix.
ACT.incident8=id=>{
 const problem=openProblems().find(x=>x.id===id)
 if(!problem)return
 const app=problem.app&&appOf(problem.app)
 const host=srvOf(app?app.server:problem.server)
 const source=makeBox10('div','',problemHTML(problem))
 const apply=source.querySelector('.acts .primary')
 const ask=source.querySelector('[data-act=ask]')
 const kind=problem.kind
 let label,before,after,tip,link,selector=''
 if(kind==='memory'){
  const part=partOf(app,problem.part)
  const choice=S.ui.fixPick[id]||1024
  label='Worker memory limit';before=fmtMb(part.memLimit);after=fmtMb(choice)
  tip='Only the worker restarts. The website stays online. '+fmtMb(freeMb(host)+part.memLimit-choice)+' will remain available on '+host.name+'.'
  link='Inspect worker logs'
  selector=`<h3>Choose a memory limit</h3><div class="fixSize10">${memChoices(app,part).map(n=>`<button data-act="fixPick" data-a="${id}:${n}" aria-pressed="${choice===n}">${fmtMb(n)}<small>${n===part.memLimit?'Current':n===1024?'Suggested':''}</small></button>`).join('')}</div>`
  if(choice===part.memLimit)apply.disabled=true
 }else if(kind==='disk'){
  label='Free disk space';before=fmtGb(host.diskGb-host.diskUsed);after=fmtGb(host.diskGb-host.diskUsed+host.oldImagesGb)
  link='View server capacity'
  tip='Only unused images will be removed. App data, backups and rollback images stay in place.'
  apply.textContent='Free '+fmtGb(host.oldImagesGb)
 }else{
  label='Build memory limit';before=fmtMb(host.buildMb||1024);after=fmtMb(2048)
  link='View failed step'
  tip='Stackstead will retry the build. Visitors stay on the current release until the new version passes its checks.'
 }
 show8('Review alert',`<section class="incidentDetail10">
 <div class="alertScope10">${app?mark8(app):serverMark82(host)}<b>${esc(app?app.name:host.name)}</b>${badge8(problem.tone,kind==='disk'?'Warning':'Needs attention')}<small>${rel8(problem.at)}</small></div>
 <h3>${esc(problem.title)}</h3><p>${esc(problem.cause.replace('{t}',clock(problem.at)))}</p>
 <button class="evidence81" data-act="investigate81" data-a="${id}">${link} ${ic('arrow','sm')}</button>
 ${selector}
 <div class="impact10"><b>${label}</b><div><span>Now<strong>${before}</strong></span>${ic('arrow')}<span>After change<strong>${after}</strong></span></div></div>
 <p>${esc(tip)}</p></section>`)
 const foot=makeBox10('footer','workFoot10')
 foot.append(ask,apply)
 inspect.append(foot)
}
