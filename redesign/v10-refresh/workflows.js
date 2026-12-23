// Shared, keyboard-accessible sheets for actions on the local workspace drawing.
const work10=document.createElement('dialog')
work10.id='work10'
work10.setAttribute('aria-labelledby','workTitle10')
document.body.append(work10)
let task10=null,focusWork10=null
function button10(act,text,key='',style='',icon=''){
 return `<button class="btn ${style}" data-act="${act}" data-a="${esc(key)}">${icon?ic(icon,'sm'):''}${esc(text)}</button>`
}
const primary10=(a,t,k='',i='')=>button10(a,t,k,'primary',i)
const close10=(t='Cancel')=>button10('closeWork10',t)
const context10=a=>esc(a.name)+' · '+esc(curEnv(a))
const noteFlow10=(icon,txt)=>`<div class="hintFlow10">${ic(icon)}<span>${txt}</span></div>`
const facts10=rows=>`<dl class="facts10">${rows.map(([k,v])=>`<div><dt>${esc(k)}</dt><dd>${esc(v)}</dd></div>`).join('')}</dl>`
const entry10=(id,label,value='',ph='',type='text')=>`<label class="inputFlow10">${esc(label)}<input class="input" id="${id}" type="${type}" value="${esc(value)}" placeholder="${esc(ph)}" autocomplete="off"></label>`
function pickFlow10(id,label,choices,v,handler=''){
 return `<label class="inputFlow10">${esc(label)}<select class="input" id="${id}" ${handler?'data-ch="'+handler+'"':''}>${choices.map(opt=>{
   const [key,txt]=Array.isArray(opt)?opt:[opt,opt]
   return `<option value="${esc(key)}" ${String(v)===String(key)?'selected':''}>${esc(txt)}</option>`
 }).join('')}</select></label>`
}
function openWork10(icon,name,scope,body,buttons){
 const first=!work10.open
 if(first)focusWork10=document.activeElement
 const old=work10.querySelector('.workBody10')
 const pos=old?.scrollTop||0
 work10.innerHTML=`<header><div class="workIcon10">${ic(icon,'lg')}</div><div><small>${scope}</small><h2 tabindex="-1" id="workTitle10">${esc(name)}</h2></div>
 <button class="tool8" data-act="closeWork10" aria-label="Close panel">${ic('x')}</button></header>
 <div class="workBody10">${body}<div class="problem10" tabindex="-1" role="alert" hidden></div></div>
 <footer class="workFoot10">${buttons}</footer>`
 if(first)work10.showModal()
 work10.querySelector('#workTitle10').focus({preventScroll:true})
 work10.querySelector('.workBody10').scrollTop=pos
}
function problem10(msg){
 const el=work10.querySelector('[role=alert]')
 el.hidden=false;el.textContent=msg;el.focus()
}
ACT.closeWork10=()=>work10.close()
work10.addEventListener('close',()=>{
 if(work10.open)return
 task10=null
 work10.replaceChildren()
 if(focusWork10?.isConnected)focusWork10.focus({preventScroll:true})
 else if(focusWork10?.dataset?.act){
  const b=Array.from(document.querySelectorAll('main button[data-act]')).find(b=>b.dataset.act===focusWork10.dataset.act&&b.dataset.a===focusWork10.dataset.a)
  b?.focus({preventScroll:true})
 }
 focusWork10=null
})
window.addEventListener('hashchange',()=>work10.close())
function fileOut10(name,data,type='text/plain;charset=utf-8'){
 const link=document.createElement('a')
 link.download=name;link.href=URL.createObjectURL(data instanceof Blob?data:new Blob([data],{type}))
 link.click()
 setTimeout(()=>URL.revokeObjectURL(link.href),30000)
}
function snippet10(title,txt){
 return `<div class="snippet10"><div><b>${esc(title)}</b>${button10('copyWork10','Copy','','sm','copy')}</div><pre tabindex="0">${esc(txt)}</pre></div>`
}
ACT.copyWork10=async(_,btn)=>{
 const pre=btn.closest('.snippet10').querySelector('pre')
 try{await navigator.clipboard.writeText(pre.textContent);btn.textContent='Copied'}catch{
  const r=document.createRange();r.selectNodeContents(pre)
  const sel=getSelection();sel.removeAllRanges();sel.addRange(r)
  btn.textContent='Press Ctrl+C'
 }
}
function managedParts10(m,rows){
 const srv=srvOf(envServer(m.item))
 return `<div class="paths82"><div class="partHead10"><div>${serverMark82(srv)}<span><b>${esc(srv.name)}</b><small>${fmtMb(freeMb(srv))} available · ${esc(curEnv(m.item))}</small></span></div>
 ${primary10('s2AddPart','Add a part','','plus')}</div>${rows}</div>`
}
const engines10={
 postgres:['PostgreSQL',['18','17','16'],5432],mariadb:['MariaDB',['12.3','11.8'],3306],mysql:['MySQL',['8.4'],3306],
 redis:['Redis',['8'],6379],valkey:['Valkey',['9'],6379],clickhouse:['ClickHouse',['26.8','26.3'],9000]
}
const types10=[
 ['database','database','Managed database','PostgreSQL, MySQL, MariaDB, Redis, Valkey or ClickHouse'],
 ['image','docker10','Docker image','Run a published image on a private port.'],
 ['worker','cog','Background worker','Process jobs with the app’s existing build.'],
 ['github','github','GitHub repository','Use a connected repository and branch.'],
 ['compose','compose10','Compose file','Import up to four image services from YAML.']
]
function newPart10(a){
 task10={a,env:curEnv(a),kind:'database',engine:'postgres',mem:512,vector:false}
 openWork10('layers','Add a part',context10(a),`<p>Choose what to add to ${esc(a.name)}.</p><div class="choices10">${types10.map(([id,icon,label,desc])=>`<button data-act="kind10" data-a="${id}"><span class="workIcon10">${ic(icon)}</span><span><b>${label}</b><small>${desc}</small></span>${ic('right','sm')}</button>`).join('')}</div>`,close10())
}
function usedNames10(a){
 return new Set(['traffic','constructor','prototype',...partsOf2(a).concat(a.parts).flatMap(p=>[p.id,p.name.toLowerCase()])])
}
// A new app can have a web service. An existing app usually already has one.
function partSample10(a){
 const names=usedNames10(a)
 return sample10.replace(/^  (web|database):$/gm,(_,role)=>{
  const base=role==='web'?'blog':'blog-db'
  let key=base,n=2
  while(names.has(key))key=base+'-'+n++
  return '  '+key+':'
 })
}
ACT.kind10=k=>{
 const {a,env}=task10
 task10={a,env,kind:k,engine:'postgres',mem:k==='database'?512:256,vector:false}
 partForm10()
}
function rememberPart10(){
 for(const el of work10.querySelectorAll('input[id],select[id],textarea[id]'))task10[el.id]=el.value
}
INPUT.engine10=v=>{
 rememberPart10()
 const t=task10;t.engine=v;t.version10=engines10[v][1][0];t.vector=false
 t.reserve10=v==='clickhouse'?1024:['redis','valkey'].includes(v)?128:512
 partForm10();$('#engine10').focus()
}
ACT.pgvector10=(_,b)=>{task10.vector=!task10.vector;b.setAttribute('aria-checked',String(task10.vector));b.classList.toggle('on',task10.vector)}
ACT.partBack10=()=>newPart10(task10.a)
ACT.partEdit10=()=>partForm10()
function partForm10(){
 const t=task10,k=t.kind,a=t.a,db=k==='database',compose=k==='compose'
 const [id,icon,title]=types10.find(x=>x[0]===k)
 const engine=engines10[t.engine],cache=['redis','valkey'].includes(t.engine)
 const srv=srvOf(envServer(a))
 let form=''
 if(db){
  form=`<div class="pairFlow10">${pickFlow10('engine10','Engine',Object.entries(engines10).map(([v,[name]])=>[v,name]),t.engine,'engine10')}${pickFlow10('version10','Version',engine[1],t.version10)}</div>`
  if(t.engine==='postgres')form+=`<div class="toggleFlow10"><span><b>Enable pgvector</b><small>Store embeddings and run similarity searches.</small></span>${sw(t.vector,'pgvector10','','Enable pgvector')}</div>`
  if(cache)form+=pickFlow10('persistence10','Persistence',[['rdb','Periodic snapshots'],['aof','Every write'],['none','None · Clear on restart']],t.persistence10)+pickFlow10('policy10','When memory is full',['noeviction','allkeys-lru','allkeys-lfu','allkeys-random','volatile-lru','volatile-lfu','volatile-random','volatile-ttl'],t.policy10)+entry10('maxMb10','Data memory limit in MB (optional)',t.maxMb10,'No limit','number')+'<small>The eviction policy applies when the data reaches this limit. Leave room in the service allocation for overhead.</small>'
 }else if(k==='worker')form=entry10('command10','Start command',t.command10,'npm run worker')
 else if(k==='github')form=pickFlow10('git10','Repository',S.repos.map(x=>x.full),t.git10)+entry10('branch10','Branch',t.branch10??'main')
 else if(compose)form=`<label class="inputFlow10">Compose YAML<textarea id="partYaml10" spellcheck="false" class="input mono">${esc(t.partYaml10??partSample10(a))}</textarea></label><small>This local preview reads service names, image references and ports. Use sample values only.</small>`
 else form=entry10('partImage10','Image',t.partImage10,'nginx or ghcr.io/team/app')+entry10('tag10','Tag',t.tag10??'latest')
 if(k==='image'||k==='github')form+=entry10('listen10','Port (optional)',t.listen10,'8080','number')
 const source=a.parts.filter(p=>!p.external&&isCompute(p))
 const links=[['','No link'],...source.map(p=>[p.id,p.name])]
 const sizes=[128,256,512,768,1024,2048,4096].filter(v=>!db||t.engine!=='clickhouse'||v>=1024).map(x=>[x,fmtMb(x)])
 openWork10(icon,title,context10(a),`
 ${compose?'':entry10('partName10','Name',t.partName10,db?'app-db':'service-name')}
 ${form}
 <div class="pairFlow10">${pickFlow10('reserve10',compose?'Memory per service':cache?'Service allocation':'Memory limit',sizes,t.reserve10||t.mem)}
 ${pickFlow10('parent10',db?'Linked app part':'Connected to',links,t.parent10??(db?source[0]?.id:''))}</div>
 ${noteFlow10('server',`<b>${esc(srv.name)}</b> has ${fmtMb(freeMb(srv))} available. New services are private by default.`)}`,
 button10('partBack10','Back')+primary10('partReview10','Review','','arrow'))
}
ACT.partReview10=()=>{
 rememberPart10()
 const t=task10,a=t.a,k=t.kind,db=k==='database',name=t.partName10?.trim(),mem=Number(t.reserve10)
 const [engine,,port]=engines10[t.engine]
 if(k!=='compose'&&!/^[a-z][a-z0-9-]{0,48}[a-z0-9]$|^[a-z]$/.test(name))return problem10('Choose a name starting with a letter. Use lowercase letters, numbers and internal hyphens.')
 if(k==='image'&&(!/^[a-z0-9][a-z0-9./:_-]*$/.test(t.partImage10)||!/^[\w.-]+$/.test(t.tag10)))return problem10('Enter an image name and tag.')
 if(t.listen10&&(!Number.isInteger(+t.listen10)||+t.listen10<1||+t.listen10>65535))return problem10('Choose a port from 1 to 65535.')
 if(k==='worker'&&!t.command10.trim())return problem10('Enter the command that starts the worker.')
 if(k==='github'&&!t.branch10.trim())return problem10('Enter the branch to build.')
 const cache=db&&['redis','valkey'].includes(t.engine)
 if(cache&&t.maxMb10&&(!Number.isInteger(+t.maxMb10)||+t.maxMb10<1||+t.maxMb10>mem))return problem10('Choose a whole number of MB within the service allocation, or leave the data limit empty.')
 const tech=db?engine+' '+t.version10+(t.vector?' · pgvector':cache?' · '+t.persistence10+' · '+t.policy10:''):
 k==='worker'?t.command10:k==='github'?t.git10+' · '+t.branch10:t.partImage10+':'+t.tag10
 const rows=k==='compose'?composeParts10(t.partYaml10):[{name,kind:db?(cache?'cache':'db'):k==='worker'?'worker':'web',port:db?port:Number(t.listen10)||null}]
 if(!rows)return problem10('Use one to four services and give each an image.')
 const names=usedNames10(a)
 t.rows=[]
 for(const row of rows){
  const key=row.name.toLowerCase().replace(/_/g,'-')
  if(!/^[a-z][a-z0-9-]{0,49}$/.test(key)||names.has(key))return problem10('Choose a unique service name. '+row.name+' is invalid or already in use.')
  names.add(key)
  t.rows.push(part(key,row.name,row.kind,{tech:row.image||tech,managed:db,...(cache?{cache10:{maxMb:Number(t.maxMb10),policy:t.policy10,persistence:t.persistence10}}:{}),version10:db?t.version10:null,engine10:db?t.engine:null,port:row.port,memLimit:mem,mem:Math.round(mem*.23),diskGb:db&&!cache ? 0.05 : 0,public:false,reaches:[]}))
 }
 const srv=srvOf(envServer(a)),left=freeMb(srv)-mem*rows.length
 if(left<0)return problem10(srv.name+' needs '+fmtMb(-left)+' more memory. Reduce the allocation or free space on this server.')
 openWork10('layers','Review new parts',context10(a),`<p>${esc(srv.name)} will run ${plural(rows.length,'new service')}.</p>
 ${facts10([...t.rows.map(p=>[p.name,p.tech+(p.port?' · Port '+p.port:'')]),...(cache?[['Data memory limit',t.maxMb10?t.maxMb10+' MB':'No limit']]:[]),['Link',partOf(a,t.parent10)?.name||'None'],['Memory',fmtMb(mem*rows.length)],['Remaining',fmtMb(left)]])}
 ${noteFlow10('info','This preview updates the app, its settings and Architecture for this session. No live deployment runs.')}`,
 button10('partEdit10','Back')+primary10('partSave10',rows.length===1?'Add part':'Add parts','','plus'))
}
ACT.partSave10=()=>{
 const {a,rows,parent10,env}=task10
 if(curEnv(a)!==env||freeMb(srvOf(envServer(a)))<sum(rows,p=>p.memLimit))return problem10('The environment or available memory changed. Review the parts again.')
 const target=partOf(a,parent10)
 const web=rows.find(p=>p.kind==='web')
 for(const p of rows){
  a.parts.push(p)
  if(target)(target.reaches??=[]).push(p.id)
  else if(web&&web!==p)web.reaches.push(p.id)
 }
 log(S.me.name,'added',rows.map(p=>p.name).join(', '),'to '+a.name)
 work10.close();render()
 toast('Added to '+a.name,rows.map(p=>p.name).join(', ')+' · '+env)
}

// Only a demonstrator string is displayed. No key or connection is created.
function openCi10(a){
 task10={a,view:'actions'}
 showCi10()
}
function showCi10(){
 const t=task10,a=t.a,hook=t.view==='hook'
 const step=[
 '- name: Deploy to Stackstead',
 '  env:',
 '    STACKSTEAD_URL: https://panel.example.com',
 '    STACKSTEAD_TOKEN: ${{ secrets.STACKSTEAD_TOKEN }}',
 '    TAG: ${{ github.sha }}',
 '  run: |',
 '    curl --fail-with-body --silent --show-error \\',
 '      -X POST "$STACKSTEAD_URL/api/v1/deploy" \\',
 '      -H "Authorization: Bearer $STACKSTEAD_TOKEN" \\',
 '      -H "Content-Type: application/json" \\',
 '      -d "{\\"tag\\": \\"$TAG\\"}"'
 ].join('\n')
 openWork10('branch','Deploy from CI',context10(a),`
 ${segHTML('ciView10',[['actions','GitHub Actions'],['hook','Webhook']],t.view)}
 ${hook?`<h3>GitHub or GitLab</h3><p>Use the address for this service or its deploy group. Replace the example host and group ID with the ones from your dashboard.</p>
 ${snippet10('Example webhook','https://panel.example.com/hooks/deploy/'+a.id)}
 ${noteFlow10('lock','Create a separate signing secret in API tokens. Keep the deploy token out of the webhook address.')}
 <h3>Choose a trigger</h3><p>Configure the provider to send a published release, pushed tag or published image. The event supplies the version to deploy.</p>`:
 `<h3>1. Set the repository secret</h3><p>Use a deploy token scoped to ${esc(a.name)} or its deploy group. In GitHub Actions, save it as <code>STACKSTEAD_TOKEN</code>.</p>
 ${t.sample?snippet10('Example only · Expires in 365 days','DEMO_ONLY_NO_ACCESS_'+a.id):button10('ciSample10','Preview token','','sm','key')}
 <h3>2. Add the step after the image push</h3><p>Replace the sample dashboard address and push the image with the commit SHA as its tag. The step waits for deployment to finish.</p>
 ${snippet10('GitHub Actions · YAML',step)}`}`,close10('Done'))
}
ACT.ciView10=k=>{task10.view=k;showCi10()}
ACT.ciSample10=()=>{task10.sample=true;showCi10()}
function engineFor10(p){
 return p.engine10||Object.keys(engines10).find(k=>(p.name+' '+p.tech).toLowerCase().includes(k))||(p.kind==='cache'?'redis':'postgres')
}
function openTrial10(t){
 const p=t.part,engine=engines10[engineFor10(p)]
 const from=p.version10?.split(' · ')[0]||p.name.match(/\d+(?:\.\d+)?/)?.[0]||engine[1][0]
 const next=engine[1].filter(v=>parseFloat(v)>parseFloat(from)).at(-1)
 task10={...t,from,to:next||from+' · test patch',engine:engine[0],patch:!next}
 trialPage10('ready')
}
function trialPage10(stage){
 const t=task10,p=t.part,check=stage==='check',final=stage==='confirm',ready=stage==='ready'
 const changed=t.mismatch
 const total=p.kind==='cache'?'Keys':'Rows'
 const n=Math.max(1500,Math.round((p.diskGb||.4)*18400))
 const pair=(k,x,y)=>`<div><span>${k}</span><b>${esc(x)}</b><b>${esc(y)}</b></div>`
 openWork10('database',ready?'Try an upgrade on a copy':final?'Use the tested copy?':'Compare the test copy',context10(t.app)+' · '+esc(p.name),`
 <div class="trial10">${pair(t.engine,'Current','Test copy')}${pair('Version',t.from,t.to)}${ready||check?'':pair(total,n.toLocaleString(),(n-(changed?3:0)).toLocaleString())+pair('Connection','Passed','Passed')}</div>
 ${t.patch?'<small>No newer major version is configured in this drawing. This trial uses a simulated patch.</small>':''}
 ${ready?`<p>Make a temporary copy, update it and compare the data before deciding. The current database continues serving the app.</p>
 ${pickFlow10('scenario10','Sample result',[['ok','Matching data'],['bad','Data mismatch']],'ok')}`:
 check?checklist10([['Prepare a recovery copy'],['Apply the update'],['Compare data and connectivity']],t.done):
 final?noteFlow10('warn','The demo will point the app at the tested version. The current version will remain available to restore during this session.'):
 changed?noteFlow10('warn','The counts differ. Your current database is unchanged. Discard this copy or run a new trial.'):
 noteFlow10('okc','The sample counts match and the connection passed. The current version is still running.')}
 ${ready&&p.previous10?button10('restoreTrial10','Restore previous version','','sm','undo'):''}`,
 ready?close10()+primary10('startTrial10','Test on a copy','','copy'):
 check?close10('Cancel test'):final?button10('reviewTrial10','Back')+primary10('commitTrial10','Use tested copy'):
 close10('Discard copy')+(changed?primary10('retryTrial10','New trial'):primary10('useTrial10','Review switch')))
}
ACT.startTrial10=()=>{
 const t=task10
 t.mismatch=$('#scenario10').value==='bad';t.done=0
 function tick(){
  if(task10!==t||!work10.open)return
  if(t.done===3){trialPage10('results');return}
  trialPage10('check');t.done++;setTimeout(tick,380)
 }
 tick()
}
ACT.reviewTrial10=()=>trialPage10('results')
ACT.retryTrial10=()=>trialPage10('ready')
ACT.useTrial10=()=>{if(!task10.mismatch)trialPage10('confirm')}
function applyTrial10(restore){
 const t=task10,p=t.part
 if(restore){Object.assign(p,p.previous10);delete p.previous10}
 else{
  if(t.mismatch||t.done!==3)return
  p.previous10={name:p.name,tech:p.tech,version10:p.version10||t.from}
  p.version10=t.to
  if(p.name===t.engine+' '+t.from&&!t.patch)p.name=t.engine+' '+t.to
  p.tech=t.engine+' '+t.to+(p.cache10?' · '+p.cache10.persistence+' · '+p.cache10.policy:p.tech.includes('pgvector')?' · pgvector':'')
 }
 s2Thing(t.app,p).name=p.name
 log(S.me.name,restore?'restored':'updated',p.name,'in '+t.app.name)
 work10.close();render();toast('Preview updated',p.tech)
}
ACT.commitTrial10=()=>applyTrial10(false)
ACT.restoreTrial10=()=>applyTrial10(true)
const tunnels10=new Map()
const tunnelKey10=t=>[t.app.id,curEnv(t.app),t.part.id].join('|')
function tunnel10(t){return tunnels10.get(tunnelKey10(t))}
function openTunnel10(t){task10={...t,linkKey:tunnelKey10(t)};tunnelPage10()}
function tunnelPage10(){
 const t=task10,active=tunnel10(t),p=t.part
 const name=curEnv(t.app)+'/'+p.id
 const clockTime=v=>new Date(v).toLocaleTimeString([],{hour:'2-digit',minute:'2-digit'})
 openWork10('link',active?'Tunnel preview active':'Connect from your computer',context10(t.app)+' · '+esc(p.name),`
 ${noteFlow10('lock','Stackstead uses the CLI on your computer. This preview never opens a port or sends data.')}
 ${active?facts10([['Host','127.0.0.1'],['Local port',active.port],['Service',p.name],['Opened by',S.me.name],['Idle expiry',clockTime(active.last+30*MIN)],['Maximum duration','8 hours']]):
 `<h3>1. Sign in with the Stackstead CLI</h3><p>Use your personal access token on your own computer. Owners and admins have access. Developers need permission for this database.</p>
 <h3>2. Start the connection</h3>${snippet10('Terminal','stackstead db connect '+name)}
 <p>Use the local address printed by the CLI in your database client. Keep the command running while connected.</p>`}
 <small>${tunnels10.size} of 4 sample tunnels open. A tunnel closes when the command stops, after 30 idle minutes or after 8 hours.</small>`,
 close10(active?'Leave open':'Cancel')+(active?button10('endTunnel10','Close tunnel','','primary','x'):primary10('startTunnel10','Preview connection','','play')))
}
ACT.startTunnel10=()=>{
 const t=task10
 if(tunnels10.size>=4)return problem10('Four tunnels are open. Close one before starting another.')
 let port=15432
 while([...tunnels10.values()].some(x=>x.port===port))port++
 tunnels10.set(t.linkKey,{port,last:Date.now(),start:Date.now(),name:t.part.name})
 log(S.me.name,'previewed a tunnel to',t.part.name,t.app.name)
 render();tunnelPage10()
}
ACT.endTunnel10=()=>{
 const t=task10;tunnels10.delete(t.linkKey)
 log(S.me.name,'closed a tunnel to',t.part.name,t.app.name)
 render();tunnelPage10()
}
setInterval(()=>{
 for(const [key,x] of tunnels10)if(Date.now()-x.last>=30*MIN||Date.now()-x.start>=8*HOUR){
  tunnels10.delete(key);render()
  if(task10?.linkKey===key)tunnelPage10()
  toast('Tunnel closed',x.name+' reached its time limit. Preview a new connection when needed.')
 }
},15000)
