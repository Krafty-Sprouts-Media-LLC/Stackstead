// Source picker and local image and Compose previews. Nothing here runs a supplied file.
const sources10=[['gh','github','GitHub'],['image','docker10','Docker image'],['compose','compose10','Compose'],['dokploy','dok10','Dokploy']]
const appMarks10={
 happy:['#ffda69','<circle fill="#502a15" cx="9" cy="10" r="1"/><circle fill="#502a15" cx="15" cy="10" r="1"/><path d="M6 13q6 9 12 0" stroke="#502a15" fill="none" stroke-width="1.9" stroke-linecap="round"/>'],
 plantnimals:['#178663','<path d="M4 5q8 0 7 9-7 0-7-9m8 9q0-11 9-11 0 10-8 12v6h-2v-7z"/>'],
 sise:['#ed7056','<path d="m4 9 6-6h11l-4 5H9l11 6-6 7H3l4-5h8z"/>'],
 imagepressor:['#407bdd','<path d="m2 18 6-9 4 5 3-4 7 9H2z"/><circle cx="15" cy="6" r="2.7"/>']
}
const sourceTitle10=()=>S.add.custom?.what||S.repos.find(r=>r.id===S.add.repo)?.full||''
function heading10(title,desc,n){
 return `<header class="head10"><div><h1 tabindex="-1">${esc(title)}</h1><p>${desc}</p></div>
 <ol class="steps10" aria-label="App creation progress">${['Source','Configure','Deploy'].map((t,i)=>`<li ${i===n?'aria-current="step"':''} class="${i<n?'past10':''}"><span>${i<n?ic('check','sm'):i+1}</span>${t}</li>`).join('')}</ol></header>`
}
function repoList10(){
 const {owner,q}=S.add
 const owners=[...new Set(S.repos.map(x=>x.full.split('/')[0]))]
 const filtered=S.repos.filter(r=>(!owner||r.full.startsWith(owner+'/'))&&(r.full+' '+r.lang).toLowerCase().includes(q.trim().toLowerCase())).sort((a,b)=>b.pushed-a.pushed)
 const ready=filtered.filter(r=>!r.added),added=filtered.filter(r=>r.added)
 function row(r){
  const [bg,path]=appMarks10[r.id]||[]
  const icon=r.added?mark8(appOf(r.added)):`<span class="repoMark10" style="background:${bg}"><svg viewBox="0 0 24 24" fill="white" aria-hidden="true">${path}</svg></span>`
  return `<button class="repo10" data-act="pickRepo" data-a="${esc(r.id)}">${icon}
  <span class="repoName10"><strong>${esc(r.name)}</strong><small>${esc(r.full.split('/')[0])}</small></span>
  <span class="repoMeta10"><span><i class="lang10 ${r.lang}"></i>${esc(r.lang)}</span><small>${esc(agoText(r.pushed))}</small></span>
  <span class="import10">${r.added?'Open':pendingMove10(r.id)?'Resume':'Import'} ${ic('arrow','sm')}</span></button>`
 }
 return `<div class="sourceBody10">
 <div class="flex10"><h2>Choose a repository</h2><span class="connected10">Connected</span></div>
 <div class="filters10">${query10('addq','addQ',q,'Search repositories')}${select10('GitHub account','owner10',[['','All accounts'],...owners.map(v=>[v,v])],owner)}</div>
 ${ready.map(row).join('')}
 ${added.length?`<details class="existing10" ${q.trim()||!ready.length?'open':''}><summary>${ic('right','sm')}Already deployed <b>${added.length}</b></summary>${added.map(row).join('')}</details>`:''}
 ${filtered.length?'':`<div class="empty10">${ic('search','lg')}<h2>No matching repositories</h2><p>Try another name or account.</p><button class="btn" data-act="resetRepos10">Clear filters</button></div>`}
 </div><footer class="access10">${ic('github')} Missing a repository? <a href="#/settings/git">Manage GitHub access ${ic('arrow','sm')}</a></footer>`
}
INPUT.owner10=v=>{S.add.owner=v;render()}
ACT.resetRepos10=()=>{S.add.q='';S.add.owner='';render()}
function suggested10(){
 if(!LATER)return '' // templates are for later (#2091)
 return `<aside class="surface10 suggest10">${art10()}
 <div class="sourceBody10"><h2>Start with a template</h2><p>Launch a preconfigured app with its database and storage.</p>
 ${catalog10.slice(0,4).map(t=>`<button class="suggestRow10 flex10" data-act="template10" data-a="${t.id}">${stamp10(t)}<span><strong>${t.name}</strong><small>${t.category}</small></span>${ic('right','sm')}</button>`).join('')}
 <a href="#/templates" class="btn">Browse all ${catalog10.length} templates ${ic('arrow','sm')}</a></div></aside>`
}
const sample10='services:\n  web:\n    image: ghost:5\n    ports:\n      - "2368:2368"\n  database:\n    image: mysql:8'
function otherSource10(){
 const a=S.add,image=a.source==='image'
 return `<div class="sourceBody10 other10">
 <h2>${image?'Use a Docker image':'Import a Compose file'}</h2>
 <p>${image?'Choose a prebuilt image and the port your app listens on.':'Paste a services block or open a local YAML file. This preview reads service names, images and ports.'}</p>
 ${image?`<label>Image reference<input class="input mono" id="image10" data-in="sourceInput10" data-k="image" placeholder="nginx:alpine" value="${esc(a.image)}"></label>
 <label>Listening port<input class="input" id="port10" type="number" min="1" max="65535" data-in="sourceInput10" data-k="port" placeholder="80" value="${esc(a.port)}"></label>`:
 `<label>Compose YAML<textarea spellcheck="false" id="compose10" data-in="sourceInput10" data-k="compose" placeholder="services:">${esc(a.compose)}</textarea></label>
 <label class="file10">${ic('upload','sm')} Open YAML<input type="file" accept=".yaml,.yml" data-ch="upload10"></label>`}
 <button class="link" data-act="example10">Load example</button>
 <div class="invalid10" role="alert" ${a.error?'':'hidden'}>${esc(a.error)}</div>
 <footer><span>${ic('lock','sm')} Local preview only. Use sample values.</span>
 <button class="btn primary" data-act="reviewSource10">Review ${image?'image':'services'} ${ic('arrow','sm')}</button></footer></div>`
}
function picker10(){
 const a=S.add
 return `${heading10('Add an app',LATER?'Import your code, use a Docker image or start from a template.':'Import your code, or use a Docker image or a Compose file.',0)}
 ${a.from?`<p class="from10">${ic('server')}Adding to ${esc(srvOf(a.from).name)} · ${fmtMb(freeMb(srvOf(a.from)))} room</p>`:''}
 <div class="${LATER?'split10':''}"><section class="surface10 source10"><nav class="tabs10" aria-label="App source">${sources10.map(([id,icon,t])=>`<button data-act="codeFrom" data-a="${id}" aria-pressed="${a.source===id}">${ic(icon)}${t}${id==='dokploy'?ic('rise8','sm'):''}</button>`).join('')}</nav>${a.source==='gh'?repoList10():otherSource10()}</section>${suggested10()}</div>`
}
ACT.codeFrom=v=>{
 if(v==='dokploy')return go('moves')
 S.add.source=v;S.add.error='';render()
 $('.tabs10 [aria-pressed=true]')?.focus({preventScroll:true})
}
INPUT.sourceInput10=(v,el)=>{S.add[el.dataset.k]=v;S.add.error='';$('.invalid10').hidden=true}
INPUT.upload10=async(_,el)=>{
 const a=S.add,file=el.files[0]
 if(!file)return
 if(file.size>256*1024)return sourceError10('Choose a sample YAML file smaller than 256 KB.')
 try{a.compose=await file.text();if(S.add===a){a.error='';render()}}catch{sourceError10('The file could not be read. Paste its contents here instead.')}
}
ACT.example10=()=>{
 const a=S.add
 if(a.source==='image'){a.image='nginx:alpine';a.port='80'}else a.compose=sample10
 a.error='';render()
}
function sourceError10(t){S.add.error=t;render()}
function freeId10(base){
 const id=base.toLowerCase().replace(/[^a-z0-9-]+/g,'-').slice(0,43).replace(/^-+|-+$/g,'')||'app'
 let next=id,n=2
 while(appOf(next)||pendingMove10(next)||S.repos.some(r=>r.id===next)||Object.hasOwn(Object.prototype,next))next=id+'-'+n++
 return next
}
function startReview10(){
 $('#scroll').scrollTop=0
 $('.head10 h1')?.focus({preventScroll:true})
}
function configure10(custom){
 const a=S.add
 a.repo=freeId10(custom.id);a.custom={found:[],vars:[],leftOut:[],...custom}
 a.phase='ready';a.auto=false;a.backup=custom.data
 if(a.source==='template')a.iconDraft82={[a.repo]:{mode:'library',icon:custom.id==='wordpress'?'wordpress':'tpl-'+custom.id}}
 if(!custom.parts.some(p=>p.public))a.addr='none'
 const requested=a.from&&srvOf(a.from)
 a.server=requested?a.from:bestServer()?.id||null
 render({top:true});startReview10()
}
function fromTemplate10(id){
 const t=templateBy10(id)
 S.add.source='template'
 configure10({...t,what:t.name+' template',data:true})
}
for(const t of catalog10)if(t.id!=='wordpress')glyphs82['tpl-'+t.id]=[t.name,t.color,t.art]
function composeParts10(text){
 const services=[]
 let start=false,indent=0
 for(let line of text.split(/\r?\n/)){
  line=line.replace(/\s+#.*$/,'').trimEnd()
  if(!line||line.trimStart().startsWith('#'))continue
  if(!line.startsWith(' ')){start=line==='services:';continue}
  if(!start)continue
  const service=line.match(/^( +)([a-zA-Z0-9_-]+):$/)
  if(service&&(!indent||service[1].length===indent)){
    indent=service[1].length
    services.push({name:service[2],id:'part-'+services.length})
    continue
  }
  const cur=services.at(-1)
  if(!cur)continue
  const image=line.match(/^\s+image:\s*["']?([a-zA-Z0-9.\/:@_-]+)["']?$/)
  if(image)cur.image=image[1]
  const port=line.match(/^\s*-\s*["']?(?:\d+:)?(\d+)["']?$/)
  if(port)cur.port=Number(port[1])
 }
 if(!services.length||services.length>4||services.some(s=>!s.image||s.port>65535)||new Set(services.map(s=>s.name)).size!==services.length)return null
 const web=services.find(s=>s.port)||services.find(s=>!/(redis|postgres|mysql|mariadb|mongo)/i.test(s.image))
 return services.map(s=>({...s,kind:s===web?'web':/redis/i.test(s.image)?'cache':/postgres|mysql|mariadb|mongo/i.test(s.image)?'db':'worker',line:esc(s.image)+(s.port?' · Port '+s.port:''),public:s===web,mem:256}))
}
ACT.reviewSource10=()=>{
 const a=S.add
 if(a.source==='image'){
  const image=a.image.trim(),port=Number(a.port||80)
  if(!/^[a-z0-9][a-z0-9._-]*(?::\d+)?(?:\/[a-z0-9][a-z0-9._-]*)*(?::[\w.-]+)?$/.test(image)||image.length>180)return sourceError10('Enter an image name and optional tag, such as nginx:alpine.')
  if(!Number.isInteger(port)||port<1||port>65535)return sourceError10('Choose a listening port from 1 to 65535.')
  const id=image.split('/').at(-1).split(':')[0]
  configure10({id,name:id,image,what:image,data:false,parts:[{id:'web',name:'Web',line:esc(image)+' · Port '+port,public:true,kind:'web',mem:256,port}]})
 }else{
  const parts=composeParts10(a.compose)
  if(!parts)return sourceError10('Use one to four named services with an image for each. Load the example to see the supported format.')
  configure10({id:'compose-app',name:'Compose app',what:'Compose · '+plural(parts.length,'service'),parts,data:true})
 }
}
function backToSources10(){
 const a=S.add
 resetAdd()
 if(a.phase!=='live')for(const key of ['from','image','port','compose','owner','source','q'])S.add[key]=a[key]
 if(S.add.source==='template'){S.add.source='gh';return go('templates')}
 render({top:true});startReview10()
}
