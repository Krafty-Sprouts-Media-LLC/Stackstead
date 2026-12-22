// Local dashboard identities. The portable demo resolves only bundled website artwork.
// Draw uploaded files into a bitmap so no supplied markup enters the dashboard DOM.
const colours82=['#6251d8','#2461c5','#00836d','#b24378','#b8581b','#923ec0','#147890','#424d63']
const glyphs82={
  wordpress:['WordPress','#20719a','<circle cx="12" cy="12" r="9.8"/><path d="M3 7h5m1 0h5M5 7l4.5 12 3-8M11 7l5 12 3-9q1-3-1-4"/>'],
  laravel:['Laravel','#df4238','<path d="m3 6 4-2 4 2v8l5-2V8l3-1.5L22 8v5l-4 2v3l-7 3-8-4zM3 6l4 2 4-2M7 8v8l4 2 7-3m-7 3v3m5-13 3 1.5L22 8m-3 1.5v4L16 12M7 16l4-2"/>'],
  docker:['Docker','#177bce','<path fill="white" stroke="none" d="M2 12h15q2 0 2-3 2 0 2 2h2l-1 2-3 1q-3 6-10 5-6 0-7-7M3 9h2.5v2H3zm3.5 0H9v2H6.5zM10 9h2.5v2H10zm3.5 0H16v2h-2.5zm-7-3H9v2H6.5zM10 6h2.5v2H10zm0-3h2.5v2H10z"/>'],
  postgres:['PostgreSQL','#356690','<path d="M8 6Q2 2 2 9l2 8q1 2 5-3M16 6q7-3 6 3l-3 7q-1 2-4 0M8 13Q4 4 12 4q8 0 4 10l-1 5q-2 4-4 1v-6l-3 3H5m11-3q1 4 5 3-3 3-6 1M9 9h.5m5 0h.5"/>'],
  redis:['Redis','#c73732','<path d="m2 8 10-4 10 4-10 4zM2 12l10 4 10-4M2 16l10 4 10-4"/>'],
  valkey:['Valkey','#186888','<path d="m3 5 9 15 9-15M8 5l4 7 4-7"/>'],
  clickhouse:['ClickHouse','#363446','<path stroke="#ffda46" stroke-width="2.6" d="M4 4v16M9 4v16m5-16v16m5-10v4"/>'],
  github:['GitHub','#303447'],server:['Server','#535eba'],cloud:['Cloud','#277fba'],database:['Database','#087664'],terminal:['Terminal','#32354a'],globe:['Website','#0c828c'],box:['Package','#9b50b8'],rocket:['Launch','#d44972'],layers:['Stack','#604ed3'],cpu:['Processor','#467083'],zap:['Cache','#b76a19'],chart:['Analytics','#316ddd'],files:['Files','#118374']
}
const siteArt82=new Map(S.apps.filter(a=>marks8[a.id]).map(a=>[a.address,marks8[a.id]]))
siteArt82.set('www.telema.app',marks8.telema)
const sources82={auto:'Automatic',favicon:'Website favicon',upload:'Uploaded logo',library:'Icon library',initials:'Custom initials'}
const savedMarks82=new Map()
const storageKey82=key=>'stackstead-v82-identity:'+key
function readMark82(key){
  if(!LATER)return null // chosen icons are for later (#2091)
  if(!savedMarks82.has(key)){
    let data=null
    try{data=JSON.parse(localStorage.getItem(storageKey82(key)))}catch{}
    savedMarks82.set(key,data)
  }
  return savedMarks82.get(key)
}
function dbTech82(p){
  const n=p.name.toLowerCase()
  return n.includes('postgres')?'postgres':['redis','valkey','clickhouse'].find(k=>n.includes(k))||'database'
}
function identityFor82(kind,item,app){
  const key=kind==='workspace'?'workspace':kind==='db'?'db:'+app.id+':'+item.id:kind+':'+item.id
  const title={app:'App icon',workspace:'Workspace logo',server:'Server icon',db:'Database icon',new:'App icon'}[kind]
  const name=item.name,host=item.address||''
  const letters=(kind==='workspace'?item.short:name.slice(0,1)).toUpperCase()
  const icon=kind==='db'?dbTech82(item):kind==='server'?'server':kind==='workspace'?'layers':'globe'
  return {key,title,kind,name,letters,icon,host,hue:item.hue,config:kind==='new'?S.add.iconDraft82?.[item.id]:readMark82(key)}
}
function resolveMark82(r,c=r.config){
  const mode=c?.mode
  if(mode==='upload'&&/^data:image\/png;base64,[A-Za-z0-9+/=]+$/.test(c.src))return {mode,src:c.src}
  if(mode==='initials'&&typeof c.letters==='string')return {mode,text:c.letters.slice(0,2),color:colours82[c.color]||colours82[0]}
  const custom=mode==='library'&&Object.hasOwn(glyphs82,c.icon)
  if(custom||['server','db'].includes(r.kind))return {mode:custom?'library':'auto',icon:custom?c.icon:r.icon}
  const site=siteArt82.get(r.host)
  if(LATER&&site&&r.kind==='app')return {mode:mode==='favicon'?'favicon':'auto',site}
  return {mode:mode==='favicon'?'favicon':'auto',text:r.letters,color:r.kind==='workspace'?'#6355d8':`hsl(${Number(r.hue)||220} 56% 44%)`}
}
function drawMark82(r,c=r.config){
  const {mode,src,text,color,site,icon}=resolveMark82(r,c)
  const [,bg,path]=icon?glyphs82[icon]:[]
  const art=src?`<img src="${src}" alt="">`:site?`<svg fill="white" viewBox="0 0 24 24">${site[1]}</svg>`:
    icon?path?`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round">${path}</svg>`:ic(icon):`<bdi>${esc(text)}</bdi>`
  return `<span class="mark8${src?' bitmap82':''}" aria-hidden="true" data-identity="${esc(r.key)}" data-source="${mode}" style="--mark:${color||bg||site?.[0]||'var(--bg)'}">${art}</span>`
}
const serverMark82=s=>drawMark82(identityFor82('server',s))
const partMark82=(p,a,size='')=>['db','cache'].includes(p.kind)?drawMark82(identityFor82('db',p,a)):ic(partIcon(p),size)
function description82(r,c=r.config){
  const v=resolveMark82(r,c)
  if(v.mode==='library'||v.icon)return glyphs82[v.icon][0]
  if(v.site)return (v.mode==='auto'?'Automatic · ':'')+'Favicon from '+r.host
  if(v.mode==='favicon')return 'No favicon found · Showing initials'
  return v.mode==='auto'?'Automatic · Initials':sources82[v.mode]
}
function identityRow82(r){
  if(!LATER)return '' // choosing an icon is for later (#2091)
  return `<div class="identityrow82">${drawMark82(r)}<div><strong>${r.title}</strong><small>${esc(description82(r))}</small></div>
    <button class="btn sm" data-act="editMark82" data-a="${esc(r.key)}" aria-haspopup="dialog">${ic('pencil82','sm')}Change${r.kind==='workspace'?' logo':' icon'}</button></div>`
}
function settingsResource82(m,t=m.target){
  if(t.thing.part)return t.scope==='pdb'?identityFor82('db',t.thing.part,m.item):null
  return identityFor82(m.workspace?'workspace':m.app?'app':'server',m.item)
}
function newResource82(){
  const id=S.add.repo
  return identityFor82('new',{id,name:nameOf(),hue:300+(id.length*13)%60})
}
const dialog82=document.createElement('dialog')
dialog82.id='icon82'
dialog82.setAttribute('aria-labelledby','markTitle82')
document.body.append(dialog82)
let editor82=null
ACT.editMark82=key=>{
  const m=R.name==='new'?null:model82()
  const r=m?m.targets.map(t=>settingsResource82(m,t)).find(x=>x?.key===key):newResource82()
  if(!r||r.key!==key)return
  editor82={r,draft:{mode:'auto',letters:r.letters,color:0,icon:r.icon,...r.config}}
  paintEditor82()
  dialog82.showModal()
}
function preview82(r,c){
  const art=drawMark82(r,c)
  return `${art}<div><b>${esc(r.name)}</b><small>${esc(description82(r,c))}</small></div><div class="sizes82">${art}${art}</div>`
}
function editorOptions82(r,d){
  if(d.mode==='library')return `<div class="gallery82">${Object.entries(glyphs82).map(([icon,[title]])=>`<button data-icon="${icon}" aria-pressed="${d.icon===icon}">${drawMark82(r,{mode:'library',icon})}${title}</button>`).join('')}</div>`
  if(d.mode==='initials')return `<label for="letters82">Initials</label><input class="input" id="letters82" maxlength="2" value="${esc(d.letters)}" placeholder="AB">
    <p>Background colour</p><div class="swatches82">${colours82.map((col,i)=>`<button aria-label="${['Violet','Blue','Green','Pink','Orange','Purple','Teal','Slate'][i]}" aria-pressed="${d.color===i}" data-color="${i}" style="--color:${col}">${d.color===i?ic('check'):''}</button>`).join('')}</div>`
  if(d.mode==='upload')return `<label class="drop82">${ic('upload')}<b>${d.src?'Replace image':'Choose an image or drop it here'}</b><small>PNG, WebP, SVG or ICO up to 2 MB</small>
    <input type="file" id="iconFile82" aria-label="Choose image" accept=".png,.ico,.webp,.svg"></label><small>Saved in this browser. Your original file stays on your device.</small>`
  if(d.mode==='favicon')return `<p class="note82">${ic('globe')}<span>${siteArt82.has(r.host)?`Sample favicon found for <b>${esc(r.host)}</b>.`:`No sample favicon for ${esc(r.host||'this app yet')}. Initials will appear until an icon is available.`} The offline preview only checks bundled websites. You can also upload a favicon.</span></p>`
  return `<p class="note82">${ic('wand')}<span>${r.kind==='db'?'Use the database technology icon.':r.kind==='server'?'Use the default server symbol.':r.kind==='workspace'?'Use the workspace initials.':'Use the primary website’s favicon when available, otherwise show the first letter of the app name. The preview uses sample favicons.'}</span></p>`
}
function paintEditor82(){
  const {r,draft:d}=editor82
  const modes=[['auto','wand','Auto'],...(['app','new'].includes(r.kind)?[['favicon','globe','Favicon']]:[]),['upload','upload','Upload'],['library','dashboard','Library'],['initials','letters82','Initials']]
  dialog82.innerHTML=`<header><h2 id="markTitle82">${r.title}</h2><button class="tool8" data-dismiss aria-label="Close">${ic('x')}</button></header>
    <div class="iconbody82"><div class="preview82">${preview82(r,d)}</div>
    <div class="modes82" role="group" aria-label="Icon source">${modes.map(([k,i,t])=>`<button data-mode="${k}" aria-pressed="${d.mode===k}">${ic(i)}${t}</button>`).join('')}</div>
    <div class="choices82">${editorOptions82(r,d)}</div><p role="alert"></p></div>
    <footer><button class="btn ghost" data-dismiss>Cancel</button><button class="btn primary" data-save>${ic('check','sm')}Save ${r.kind==='workspace'?'logo':'icon'}</button></footer>`
  updatePreview82()
}
function updatePreview82(){
  const {r,draft:d}=editor82
  $('.preview82',dialog82).innerHTML=preview82(r,d)
  $('[data-save]',dialog82).disabled=d.mode==='initials'&&!d.letters.trim()||d.mode==='upload'&&(!d.src||editor82.loading)
}
ICONS.letters82='<path d="M2 19 8 5l6 14M4 14h8"/><circle cx="18" cy="15" r="3.5"/><path d="M21.5 11v8"/>'

// The dialog keeps a private draft. Escape, closing the dialog or switching apps leaves the saved icon intact.
function storeIcon82(r,c){
  savedMarks82.set(r.key,c)
  try{
    if(c)localStorage.setItem(storageKey82(r.key),JSON.stringify(c))
    else localStorage.removeItem(storageKey82(r.key))
  }catch{
    toast('Icon applied for this session','Browser storage is unavailable. To keep the icon, allow storage or free up space.')
  }
}
function commitIcon82(){
  const {r,draft:d}=editor82
  const c=d.mode==='auto'?null:d.mode==='upload'?{mode:d.mode,src:d.src}:d.mode==='initials'?{mode:d.mode,color:d.color,letters:d.letters.trim().toUpperCase().slice(0,2)}:d.mode==='library'?{mode:d.mode,icon:d.icon}:{mode:d.mode}
  if(r.kind==='new'){
    S.add.iconDraft82??={}
    S.add.iconDraft82[S.add.repo]=c
  }else{
    storeIcon82(r,c)
    log(S.me.name,'changed the '+r.title.toLowerCase()+' for',r.name,description82(r,c))
  }
  dialog82.close()
  render()
  $('main [data-act="editMark82"]')?.focus({preventScroll:true})
}
async function iconFile82(file){
  const edit=editor82,token=Symbol()
  if(!file||!edit)return
  edit.request=token
  edit.loading=true
  updatePreview82()
  const warn=$('[role=alert]',dialog82)
  warn.textContent=''
  let src
  try{
    if(file.size>2*1024*1024||!/[.](png|webp|ico|svg)$/i.test(file.name))throw Error()
    // Decode in an image context only, then keep a small, transparent square.
    const img=new Image()
    src=URL.createObjectURL(file)
    img.src=src
    await img.decode()
    if(!img.naturalWidth||!img.naturalHeight)throw Error()
    const c=document.createElement('canvas')
    c.width=c.height=160
    const scale=160/Math.max(img.naturalWidth,img.naturalHeight)
    const w=img.naturalWidth*scale,h=img.naturalHeight*scale
    c.getContext('2d').drawImage(img,(160-w)/2,(160-h)/2,w,h)
    if(edit.request===token)edit.draft.src=c.toDataURL('image/png')
  }catch{
    if(edit.request===token)warn.textContent='This image could not be used. Your saved icon is unchanged. Choose a PNG, SVG, ICO or WebP file up to 2 MB.'
  }finally{
    if(src)URL.revokeObjectURL(src)
    if(editor82===edit&&edit.request===token){edit.loading=false;updatePreview82()}
  }
}
dialog82.addEventListener('close',()=>{if(!dialog82.open){editor82=null;dialog82.replaceChildren()}})
window.addEventListener('hashchange',()=>dialog82.close())
dialog82.addEventListener('change',e=>{if(e.target.id==='iconFile82')iconFile82(e.target.files[0])})
dialog82.addEventListener('input',e=>{
  if(e.target.id!=='letters82')return
  editor82.draft.letters=e.target.value.toUpperCase().slice(0,2)
  updatePreview82()
})
dialog82.addEventListener('dragover',e=>e.preventDefault())
dialog82.addEventListener('drop',e=>{
  e.preventDefault()
  if(editor82.draft.mode==='upload')iconFile82(e.dataTransfer.files[0])
})
dialog82.addEventListener('click',e=>{
  const b=e.target.closest('button')
  if(!b)return
  const data=b.dataset,d=editor82.draft
  if('dismiss' in data)return dialog82.close()
  if('save' in data)return commitIcon82()
  if(data.mode){
    editor82.request=null;editor82.loading=false
    d.mode=data.mode
    paintEditor82()
    $('[data-mode="'+d.mode+'"]',dialog82).focus({preventScroll:true})
  }else{
    if(data.icon)d.icon=data.icon
    if(data.color)d.color=Number(data.color)
    for(const option of b.parentElement.children)option.setAttribute('aria-pressed',option===b)
    if(data.color)for(const option of b.parentElement.children)option.innerHTML=option===b?ic('check'):''
    updatePreview82()
  }
})
// The new app's icon becomes permanent only after a successful simulated deployment.
const createView82=VIEWS.new,completeApp82=addFinish
VIEWS.new=r=>{
  const html=createView82(r)
  if(r.id!=='app')return html
  if(['deploying','live'].includes(S.add.phase)){
    const mark=appOf(S.add.repo)?mark8(appOf(S.add.repo)):drawMark82(newResource82())
    return html.replace(/<h1[^>]*>/,tag=>tag+mark)
  }
  if(S.add.phase!=='ready'||!LATER)return html
  return html.replace('<div class="dash8" id="add-proposal">',()=>`<div class="dash8" id="add-proposal"><div class="panel8 newidentity82">${identityRow82(newResource82())}</div>`)
}
addFinish=function(){
  const id=S.add.repo
  const draft=S.add.iconDraft82?.[id]
  completeApp82()
  const app=appOf(id)
  if(!app)return
  storeIcon82(identityFor82('app',app),draft||null)
  const confirmation=$('#toasts .toast:last-child')
  if(confirmation)confirmation.insertAdjacentHTML('afterbegin',mark8(app))
  render()
}
// Reuse the existing command actions and ordering, adding visual identities to the matching results.
const originalPalette82=paletteHTML
paletteHTML=function(){
  const doc=document.createElement('template')
  doc.innerHTML=originalPalette82()
  const items=paletteItems()
  for(const el of $$('.pal-item',doc.content)){
    const row=items[Number(el.dataset.a)]
    const app=row.g==='Apps'&&S.apps.find(a=>a.name===row.t)
    const server=row.g==='Servers'&&S.servers.find(s=>s.name===row.t)
    const owner=row.g==='Parts'&&S.apps.find(a=>row.t.startsWith(a.name+', '))
    const part=owner?.parts?.find(p=>row.t===owner.name+', '+p.name)
    const mark=app?mark8(app):server?serverMark82(server):part?partMark82(part,owner):''
    if(mark)el.firstElementChild.outerHTML=mark
  }
  return doc.innerHTML
}

