// App settings, organised by what you want to do (#2463). The part is chosen in one place, at the
// top of the page, on every page that has parts; what it changes sits under it; the menu never
// swaps. Sample data only.
{const a=appOf('countlytics');if(a&&!partOf(a,'jobs'))a.parts.splice(1,0,part('jobs','Jobs','worker',{tech:'Counts visits every few minutes',memLimit:384,mem:109,cpu:2,reaches:['ch','pg']}))}
const s47={part:{},pend:[],find:'',fail:false,more:new Set(),val:{},seq:0,busy:null}
const role47=p=>({web:'Website',worker:'Background work',db:'Database',cache:'Fast storage',job:'Runs on a schedule',search:'Search',files:'Files',proxy:'Front door'})[p.kind]||'Part'
const data47=p=>['db','cache','search'].includes(p.kind)
const parts47=a=>a.parts.filter(p=>!p.external)
const chosen47=a=>{const id=s47.part[a.id];return parts47(a).length>1?partOf(a,id):null}
const key47=(a,p,id)=>a.id+'|'+(p?p.id:'')+'|'+id
const value47=(a,p,r)=>{const k=key47(a,p,r.id);return k in s47.val?s47.val[k]:r.value}
const pendOf47=(a,p,id)=>s47.pend.find(x=>x.key===key47(a,p,id))
const mem47=mb=>mb<1000?Math.round(mb)+' MB':+(mb/1024).toFixed(mb%256?1:2)+' GB'
const sizes47=[128,192,256,384,512,640,768,1024,1280,1536,2048,2560,3072,4096,5120,6144,8192]
/** The sizes a part may have: never less than it uses, with a little to spare. */
const fits47=p=>[...new Set([...sizes47,p.memLimit])].sort((m,n)=>m-n).filter(m=>m>=p.mem*1.15||m===p.memLimit)
/** What is suggested: the first size it would fill by less than 60%. */
const want47=p=>fits47(p).find(m=>m>p.memLimit&&p.mem/m<.6)||fits47(p).find(m=>m>p.memLimit)||p.memLimit
const stopped47=p=>p.status==='stopped'
const full47=p=>p.mem/p.memLimit>.7

/* ---------- the menu: no list of parts, and Settings first ---------- */
const menu47=resource82
resource82=(item,isApp)=>{
 const raw=menu47(item,isApp)
 if(!isApp)return raw
 const box=makeBox10('div','',raw),sec=box.querySelector('.sections82')
 if(!sec)return raw
 sec.querySelector('h3:has(a[href$="/settings/parts"])')?.remove()
 sec.querySelector('#partNav10')?.remove()
 sec.querySelectorAll('.part82').forEach(x=>x.remove())
 const head=[...sec.querySelectorAll('h3')].find(h=>/Configuration/.test(h.textContent))
 const link=[...sec.querySelectorAll('a')].find(x=>x.hash.endsWith('/'+item.id+'/settings'))
 if(head&&link){head.textContent='Change it';head.after(link)}
 return box.innerHTML
}

/* ---------- the one place a part is chosen ---------- */
function bar47(a,cur,noAll,codeOnly,databases){
 const list=parts47(a).filter(p=>databases?canBrowse10(p):!codeOnly||!data47(p))
 if(list.length<2)return ''
 const b=(id,mark,name,sub,tone)=>`<button data-act="part47" data-a="${id}" aria-pressed="${cur===id}">${mark}<span><b>${esc(name)}</b><small>${tone?`<i class="dot8 ${tone}"></i>`:''}${esc(sub)}</small></span></button>`
 return `<nav class="bar47" aria-label="Which part">${noAll?'':b('all',mark8(a),'All of '+a.name,codeOnly?'Every part that reads them':list.length+' parts')}${list.map(p=>b(p.id,`<i class="mark47">${partMark82(p,a)}</i>`,p.name.replace(/ \d+$/,''),stopped47(p)?'Stopped':full47(p)?'Low on memory':role47(p),stopped47(p)?'mute':full47(p)?'warn':partState(p).tone)).join('')}</nav>`
}
ACT.part47=id=>{
 const a=appOf(R.id);s47.part[a.id]=id;s47.find='';s47.asked=null
 if(['settings','database'].includes(R.tab)){const h='app/'+a.id+'/'+R.tab+(id==='all'?'':'/'+id);if('#/'+h!==location.hash)return go(h)}
 render();$(`.bar47 [data-a="${id}"]`)?.focus({preventScroll:true})
}

/* ---------- what can be changed, in plain words ---------- */
const row47=(id,label,hint,value,more={})=>({id,label,hint,value,after:'restart',...more})
/** A setting of several fields, changed in one panel. fields: [id, label, value, choices or placeholder]. */
const form47=(id,label,hint,say,fields,more={})=>row47(id,label,hint,say,{kind:'form',fields,cta:'Change',...more})
/* Every setting the live app has (AppSettings.tsx, 3.2.1) is here once, or on Addresses, Variables, Environments, Backups or Files. */
function groups47(a,p){
 const one=parts47(a).length===1
 if(!p){
  const out=[['About this app','info',[
   row47('icon','Icon','Shown wherever the app is.','',{kind:'icon'}),
   row47('name','Name','What everyone sees.',a.name,{kind:'text',after:'now'}),
   row47('what','What it is','One line, shown under its name.',a.what,{kind:'text',after:'now',tech:'Description'}),
   row47('server','Where it runs','To move it, open the server and choose Move an app here.',envServer(a),{kind:'open',open:'#/server/'+envServer(a),cta:'Open the server'})]],
  ['New versions','rocket',updates47(a)],
  ['Backups','download',[
   row47('plan','Plan','Its databases and files are copied together. Plans are made on Backups.',a.id==='countlytics'?'Every 6 hours, kept 7 days':'Every night, kept 30 days',{kind:'open',open:'#/backups',cta:'Change on Backups',tech:'Backup schedule'}),
   row47('last','Last backup','It worked.',clock(S.backups.lastAt)+' today',{kind:'act',act:'backup47',cta:'Back up now'}),
   ...(parts47(a).some(q=>/PostgreSQL/.test(q.name))?[row47('pitr','Every change in between','PostgreSQL can go back to any second of the last 7 days.','On',{kind:'info',tech:'Point-in-time recovery'})]:[])]],
  ['Tell me when','bell',[
   row47('loud','When it stops working','Data at risk always wakes you, whatever you choose.','Wake me, day or night',{kind:'pick',options:['Wake me, day or night','Wait for the morning'],after:'now'}),
   form47('people','Who else is told','Besides the workspace’s owners.','Nobody else',[['who','Add a person','',['Nobody else','Ada Obi','Tunde Bello']]],{after:'now'}),
   form47('limits','My own alerts','Such as: memory over 80% for 5 minutes.','None',[['measure','Tell me when','Memory',['Memory','Processor','Requests a minute','Response time','Errors']],['over','Goes over','80%','80%'],['mins','For at least','5 minutes',['1 minute','5 minutes','15 minutes']]],{after:'now',cta:'Add one'}),
   row47('quiet','Copies such as staging','Your production copy is always as loud as above.','Wait for the morning',{kind:'pick',options:['Wait for the morning','Same as production'],after:'now',adv:true}),
   row47('prod','Which copy is the real one','The one your visitors use. Change it on Environments.',curEnv(a),{kind:'open',open:'#/app/'+a.id+'/environments',cta:'Open Environments',adv:true,tech:'Production'})]]]
  if(one){const own=groups47(a,parts47(a)[0]).filter(g=>g[0]!=='This part');out.splice(2,0,own[0]);out.push(...own.slice(1))}
  return out
 }
 const db=data47(p),pg=/PostgreSQL/.test(p.name),redis=/Redis|Valkey/.test(p.name),uses=parts47(a).filter(q=>(q.reaches||[]).includes(p.id))
 const size=['Size','chart',[
  {kind:'mem',p,id:'memory',label:'Memory'},
  ...(db?[]:[row47('copies','Copies running at once','Two or more share the visitors, and one can fail without anyone noticing.','1',{kind:'pick',options:['1','2','3','4','5'],tech:'Replicas'})]),
  row47('cpu','Processor','The most it may use, so it cannot slow the others.','As much as it needs',{kind:'pick',options:['As much as it needs','Half a core','1 core','2 cores'],tech:'CPU limit',adv:true}),
  ...(db?[]:[row47('shm','Memory for a built-in browser','Only for apps that open web pages themselves, to make pictures or PDFs.','64 MB',{kind:'pick',options:['64 MB','256 MB','512 MB','1 GB'],tech:'Shared memory',adv:true})])]]
 if(db)return [size,
  ['What runs','database',[
   row47('ver','Version',p.name.replace(/ \d+$/,'')+'. Small updates are offered here, with a backup first.',p.id==='ch'?'26.8':(p.name.match(/\d+/)?.[0]||'Current')+(pg?'.1':''),{kind:'act',act:'look47',cta:'Look for updates',tech:'Exact version'}),
   ...(p.id==='ch'?[]:[form47('major','Move to a newer version','Tried on a copy first. The old data is kept 7 days.','Newest already',[['to','To',pg?'PostgreSQL 18':'The newest',[pg?'PostgreSQL 18':'The newest']]],{adv:true,tech:'Major version',cta:'Try it on a copy'})]),
   ...(pg?[row47('vector','Search by meaning','For apps with AI search. Once on, it stays on.',false,{kind:'toggle',tech:'pgvector',adv:true})]:[]),
   ...(redis?[row47('full','When it is full','','Refuse new data',{kind:'pick',options:['Refuse new data','Delete what is used least'],tech:'maxmemory policy'}),row47('persist','What it keeps after a restart','','A copy every few minutes',{kind:'pick',options:['A copy every few minutes','Everything','Nothing'],tech:'Persistence'})]:[]),
   ...(pg?[form47('dbs','Databases in it','One PostgreSQL can hold several.',a.id.replace(/-/g,'_'),[['n','Add a database','','shop']],{adv:true,cta:'Add one'})]:[])]],
  ['Who can use it','users',[
   ...uses.map(q=>row47('use-'+q.id,q.name,'Signs in as its own user.','Linked',{kind:'act',act:'user47',arg:q.id,cta:'New password'})),
   form47('link','Link another part','It gets the address and a user of its own.','',[['p','Part',parts47(a).find(q=>!data47(q)&&!uses.includes(q))?.name||'Every part is linked',parts47(a).filter(q=>!data47(q)&&!uses.includes(q)).map(q=>q.name).concat(uses.length===parts47(a).filter(q=>!data47(q)).length?['Every part is linked']:[])]],{cta:'Link',adv:true}),
   ...(p.id==='ch'?[]:[row47('tunnel','Open it from your computer','For a database program. A private way in; each use is in Activity.','',{kind:'act',act:'tunnel47',cta:'Show me how',adv:true,tech:'Tunnel'}),
   row47('devs','Developers may open it too','Owners and admins always can.',false,{kind:'toggle',after:'now',adv:true})])]],
  ['Keeping it safe','lock',[row47('protect','Protect it from deletion','While this is on, nobody can delete it.',true,{kind:'toggle',after:'now'})]]]
 return [size,
  ['Checking that it works','okc',[
   row47('health','How Stackstead checks it','Visitors only get a new version that passes.',p.kind==='web'?'It opens a page':'It stays up 10 seconds',{kind:'pick',options:['It opens a page','Its door answers','A command works','The image’s own check','It stays up 10 seconds'],tech:'Health check'}),
   ...(p.kind==='web'?[row47('path','Page to open','','/healthz',{kind:'text',tech:'Health check path'})]:[]),
   row47('wait','Time it gets to start','After that, the old version stays.','1 minute',{kind:'pick',options:['30 seconds','1 minute','2 minutes','5 minutes'],tech:'Start timeout',adv:true}),
   row47('after','Start it after','Parts that must work first.',p.kind==='web'&&partOf(a,'jobs')?'Jobs':'',{kind:'text',ph:'None',tech:'Start order',adv:true}),
   row47('zero','Change versions without a break','Turn off only if two may never run at once.',true,{kind:'toggle',after:'deploy',tech:'No downtime',adv:true})]],
  ['How it runs','cog',[
   row47('pname','Its name','The other parts find it by this name.',p.name.toLowerCase(),{kind:'text',after:'deploy'}),
   row47('sched','Run it only at certain times','Such as every night, then stop until the next time.','All the time',{kind:'pick',options:['All the time','Every hour','Every night at 03:00','Every Monday'],tech:'Schedule, cron',after:'deploy'}),
   form47('keep','Folders it keeps','Files here stay when a new version goes online.','None',[['f','Folder','','/app/uploads'],['ro','It may','Read and write',['Read and write','Only read']]],{tech:'Volumes',cta:'Add one'}),
   row47('port','Door it listens on','A number the app’s maker chose.',p.kind==='web'?String(p.port||3000):'',{kind:'text',ph:'None',tech:'Port',adv:true}),
   row47('start','Command that starts it','Empty means the usual one.','',{kind:'text',ph:'The usual one',tech:'Start command',adv:true}),
   row47('user','Run it as','Empty means the image’s own user.','',{kind:'text',ph:'The usual one',tech:'Run as user',adv:true}),
   row47('grace','Time to finish before it stops','So it can end what it is doing.','10 seconds',{kind:'pick',options:['10 seconds','30 seconds','1 minute','5 minutes'],tech:'Stop grace period',adv:true}),
   form47('ports','Open a door that is not a website','For mail or devices. Websites do not need it.','None',[['port','Port','','25'],['proto','Kind','TCP',['TCP','UDP']]],{tech:'Published ports',adv:true,cta:'Add one'})]]]
}
const updates47=a=>[
 row47('when','Put new versions online','',a.repo?'When I push to GitHub':'When a new image is published',{kind:'pick',options:['When I push to GitHub','When a new image is published','When my own build says so'],after:'now',tech:'Deploy on push, CI',app:true}),
 form47('from','Where the code comes from','',a.repo||'An image someone publishes',[['kind','It is',a.repo?'My own code on GitHub':'An image someone publishes',['My own code on GitHub','An image someone publishes']],['repo','Repository or image',a.repo||'',''],['tag','Version, for an image','','latest'],['login','Sign-in, for a private image','None',['None','ghcr.io']]],{tech:'Source, repository, image, tag, registry login',app:true,after:'deploy'}),
 row47('branch','Branch it follows','',a.branch,{kind:'text',after:'now',app:true}),
 row47('checks','Wait for GitHub’s tests','Only goes online once they pass.',true,{kind:'toggle',after:'now',tech:'Checks',app:true,adv:true}),
 row47('tags','Only marked versions','Such as v*. Empty means every push.','',{kind:'text',ph:'Every push',after:'now',tech:'Tags',app:true,adv:true}),
 row47('where','Where it is built','Building on GitHub spares your server.','On this server',{kind:'pick',options:['On this server','On GitHub'],after:'now',tech:'Build',app:true,adv:true}),
 form47('build','How it is built','','By itself',[['how','Built','By itself, from the code',['By itself, from the code','With a Dockerfile']],['file','Dockerfile','Dockerfile',''],['dir','Folder','.',''],['watch','Only when these change','','apps/web/**'],['args','Build values','','PLAN=gold'],['sec','Secret build values','','NPM_TOKEN']],{tech:'Dockerfile, stage, build folder, watch paths, build arguments',app:true,adv:true,after:'deploy'}),
 form47('cmds','Commands around each new version','Before: often prepares the database. After: often ends maintenance.','None',[['pre','First','','php artisan down'],['rel','Then, before visitors move over','','npm run migrate'],['post','Last, whatever happened','','php artisan up']],{tech:'Release command, before, after, migrations',app:true,adv:true,after:'deploy'}),
 form47('group','Parts that change together','Parts made from the same code go online as one.',parts47(a).filter(q=>!data47(q)).map(q=>q.name).join(' and '),[['n','Name of the group',a.name,'']],{tech:'Deploy group',app:true,adv:true,after:'deploy'})]

function memRow47(a,r,flash){
 const p=r.p,k=key47(a,p,'memory'),x=s47.pend.find(q=>q.key===k),lim=x?x.to:p.memLimit,full=p.mem/lim,tight=full>.7
 const opts=[...new Set([...fits47(p),lim])].sort((m,n)=>m-n)
 return `<div class="row47 mem47 ${x?'on47':''} ${flash?'flash47':''}" id="r47-${r.id}"><div><b>${r.id==='memory'?'Memory':`<i class="mark47 s">${partMark82(p,a,'sm')}</i>${esc(p.name)}`}</b><small>Uses ${mem47(p.mem)} now.${stopped47(p)?' It is stopped.':tight?' <em>Nearly full: give it more.</em>':''}</small><div class="meter47 ${tight?'warn':''}" role="img" aria-label="${Math.round(full*100)}% used"><i style="width:${Math.min(100,full*100)}%"></i></div></div>
 <label class="ctl47"><span class="sr47">Most it may use</span><select class="input" data-ch="mem47" data-a="${p.id}" id="mem-${r.id}">${opts.map(m=>`<option value="${m}" ${m===lim?'selected':''}>${mem47(m)}</option>`).join('')}</select></label></div>`
}
function line47(a,p,r,flash){
 if(r.kind==='mem')return memRow47(a,r,flash===r.id)
 const own=r.app?null:p,v=value47(a,own,r),x=pendOf47(a,own,r.id),now=x?x.to:v,id='c47-'+(own?own.id:'')+'-'+r.id,at=`data-a="${(own?own.id:'')+'|'+r.id}"`
 const c=new Map(Object.entries({
  text:()=>`<input class="input" id="${id}" data-ch="set47" ${at} value="${esc(now)}" placeholder="${esc(r.ph||'')}" autocomplete="off">`,
  pick:()=>`<select class="input" id="${id}" data-ch="set47" ${at}>${r.options.map(o=>`<option ${o===now?'selected':''}>${esc(o)}</option>`).join('')}</select>`,
  toggle:()=>`<button class="sw ${now?'on':''}" id="${id}" role="switch" aria-checked="${!!now}" aria-label="${esc(r.label)}" data-act="flip47" ${at}></button>`,
  info:()=>`<span class="say47">${esc(now)}</span>`,
  open:()=>`<span class="say47">${esc(now)}</span><a class="btn sm" href="${r.open}">${r.cta}</a>`,
  icon:()=>`<span class="ico47">${mark8(a)}</span>${button10('editMark82','Change',identityFor82('app',a).key,'sm')}`,
  form:()=>`<span class="say47">${esc(now)}</span>${button10('form47',r.cta,(own?own.id:'')+'|'+r.id,'sm')}`,
  act:()=>`<span class="say47">${esc(now)}</span>${button10(r.act,r.cta,r.arg||(p?p.id:''),'sm')}`
 })).get(r.kind)?.()??""
 const lab=['text','pick'].includes(r.kind)?`<label for="${id}">${esc(r.label)}</label>`:`<b>${esc(r.label)}</b>`
 return `<div class="row47 ${x?'on47':''} ${flash===r.id?'flash47':''}" id="r47-${r.id}"><div>${lab}${r.hint||r.tech&&r.adv?`<small>${esc(r.hint||'')}${r.tech&&r.adv?` <span class="tech47">Also called: ${esc(r.tech.toLowerCase().replace('cpu','CPU').replace(/\bci\b/,'CI'))}.</span>`:''}</small>`:''}</div><div class="ctl47 ${r.kind}">${c}</div></div>`
}
function findRow47(a,k){const [pid,id]=k.split('|'),p=pid?partOf(a,pid):null;for(const g of groups47(a,p))for(const r of g[2])if(r.id===id)return {p,r};for(const q of parts47(a))for(const g of groups47(a,q))for(const r of g[2])if(r.id===id&&(r.app||!pid))return {p:null,r}}

/* ---------- what do you want to do ---------- */
function tasks47(a,p){
 const all=!p,who=p?p.name.replace(/ \d+$/,''):parts47(a).length>1?'the whole app':'it',off=all?parts47(a).every(stopped47):stopped47(p)
 const t={
  mem:['mem','chart','Give '+(p?who:'it')+' more memory',all?(parts47(a).length>1?'Choose which part needs it':'When it is slow or stops by itself'):'It uses '+mem47(p?.mem||0)+' of '+mem47(p?.memLimit||0)],
  addr:['addr','globe','Add an address','Opens Addresses'],
  pass:['var','lock','Change a password or key','Opens Variables'],
  dbpass:['pass','lock','Change its password','The app’s parts are updated too'],
  back:['back','clock','Go back to an earlier version','When the newest one has a problem'],
  save:['backup','download','Back up now','Takes about a minute'],
  put:['restore','refresh','Bring back older data','From one of its backups'],
  again:['again','refresh','Restart '+who,'Offline for a few seconds'],
  stop:['stop',off?'rocket':'ban',(off?'Start ':'Stop ')+who,off?'Everything it had is still there':'Nothing is deleted'],
  add:['add','plus','Add a part','A database, a worker, another site']}
 const pick=all?['mem','addr','pass','back','put','again','stop','add']:data47(p)?['mem','save','put','again','stop']:p.kind==='web'?['mem','addr','pass','back','again','stop']:['mem','pass','back','again','stop']
 return pick.map(k=>t[k]).map(([act,icon,l,s])=>`<button data-act="do47" data-a="${act}">${ic(icon)}<span><b>${l}</b><small>${esc(s)}</small></span></button>`).join('')
}
function results47(a){
 const q=s47.find.trim().toLowerCase(),words=q.split(/\s+/).filter(Boolean),also={memory:'ram slow crash limit size bigger',health:'health',addr0:'domain website url link',pass:'secret credential',often:'backup',auto:'deploy github update',cpu:'cpu slow',copies:'scale replicas',from:'git repository branch code',keep:'volume disk storage'}
 const hit=[]
 const add=(p,r,g)=>{const label=r.kind==='mem'?'Memory':r.label;const text=[label,r.hint,r.tech,g,p?p.name+' '+role47(p):a.name,also[r.kind==='mem'?'memory':r.id]].join(' ').toLowerCase();if(words.every(w=>text.includes(w))&&(!s47.only||(r.kind==='mem'?s47.mems?.has(a.id+p.id):key47(a,r.app?null:p,r.id) in s47.val)))hit.push({p,r,label,g})}
 for(const [g,,rows] of groups47(a,null))for(const r of rows)add(null,r,g)
 if(parts47(a).length>1)for(const p of parts47(a))for(const [g,,rows] of groups47(a,p))for(const r of rows)if(!r.app)add(p,r,g)
 const out=pages47(a).filter(([,,l,h,also])=>!s47.only&&words.every(w=>(l+' '+h+' '+also).toLowerCase().includes(w))),n=hit.length+out.length
 return `<section class="panel8 found47"><header><h2>${s47.only?(n?n+' changed':'Nothing changed yet'):n?n+' found':'Nothing found'}</h2>${button10('clear47','Clear','','sm ghost')}</header>${out.map(([t,i,l,h])=>`<a href="#/app/${a.id}/${t}"><i class="mark47">${ic(i,'sm')}</i><span><b>${l}</b><small>${esc(h)}</small></span>${ic('right','sm')}</a>`).join('')}${hit.map(h=>`<button data-act="goto47" data-a="${(h.p?h.p.id:'all')+'|'+(h.r.kind==='mem'?'memory':h.r.id)}">${h.p?`<i class="mark47">${partMark82(h.p,a)}</i>`:mark8(a)}<span><b>${esc(h.label)}</b><small>${esc(h.p?h.p.name:'All of '+a.name)} · ${esc(h.g)}</small></span>${ic('right','sm')}</button>`).join('')||(out.length?'':s47.only?'<p class="none47">Every setting is as it was when the app was added.</p>':`<p class="none47">Try another word, such as <b>memory</b>, <b>address</b> or <b>password</b>.</p>`)}</section>`
}

/* ---------- what has a page of its own ---------- */
const pages47=a=>[['domains','globe','Addresses','Names that open the app, such as '+a.address,'address domain website url link dns https certificate',ACT.addr47],
 ['variables','braces','Variables','Passwords, keys and values the app reads','password key secret variable token env credential',ACT.var47],
 ['environments','layers','Environments','Copies of the app, such as staging, and previews','copy staging environment preview test branch',ACT.copy47]]

/* ---------- the page ---------- */
function page47(a){
 const p=chosen47(a),many=parts47(a).length>1,flash=s47.flash
 const name=p?p.name:a.name
 const body=s47.find.trim()||s47.only?results47(a):`<section class="do47" aria-label="What do you want to do?">${tasks47(a,p)}</section>
 <div class="groups47">${groups47(a,p).map(([g,icon,rows,act])=>{
   const first=rows.filter(r=>!r.adv),adv=rows.filter(r=>r.adv),gk=a.id+(p?p.id:'')+g,open=s47.more.has(gk)||adv.some(r=>r.id===flash)
   return `<section class="panel8 group47"><header><h2>${ic(icon)}${esc(g)}</h2>${act?button10(act[0],act[1],'','sm',act[2]):''}</header>${first.map(r=>line47(a,p||(!many?rowPart47(a,r):null),r,flash)).join('')}${adv.length?`<button class="more47" data-act="more47" data-a="${esc(gk)}" aria-expanded="${open}">${ic('down','sm')}${open?'Hide':'Show'} ${adv.length} more, for experts</button>${open?adv.map(r=>line47(a,p||(!many?rowPart47(a,r):null),r,flash)).join(''):''}`:''}</section>`}).join('')}
  <section class="panel8 group47 end47"><header><h2>${ic('alert')}Delete ${esc(name)}</h2></header>
   <div class="row47"><div><b>${p?'Delete this part':'Delete the app'}</b><small>${p?(data47(p)?'Only with the app: alone, its backups would be lost.':'The other parts stay.'):'All its parts and data. A last backup is kept for 30 days.'}</small></div><div class="ctl47">${p&&data47(p)?'<span class="say47">Protected</span>':button10('del47','Delete','','danger')}</div></div></section></div>`
 s47.flash=null
 return `<header class="toolhead82 head47"><div><h1>Settings</h1>${envSwitch(a)}</div><button class="btn only47" data-act="only47" aria-pressed="${!!s47.only}">${ic('sliders','sm')}Only what I changed</button><label class="find47">${ic('search','sm')}<input class="input" id="find47" data-in="find47" value="${esc(s47.find)}" placeholder="What do you want to change?" aria-label="What do you want to change?" autocomplete="off"></label></header>
 ${bar47(a,p?p.id:'all')}
 <div class="body47">${body}</div>${wait47(a)}
 <aside class="demo47" aria-label="Try the drawing"><b>Try the drawing</b><a class="btn sm" href="#/app/countlytics/settings" ${a.id==='countlytics'?'aria-current="true"':''}>An app with 4 parts</a><a class="btn sm" href="#/app/telema/settings/worker" ${a.id==='telema'?'aria-current="true"':''}>A part with 512 MB</a><a class="btn sm" href="#/app/almanica/settings" ${a.id==='almanica'?'aria-current="true"':''}>An app with 1 part</a><button class="btn sm" data-act="fail47" aria-pressed="${s47.fail}">Next change fails${s47.fail?': on':''}</button></aside>`
}
const rowPart47=(a,r)=>r.app||groups47({...a,parts:a.parts.concat(a.parts)},null).some(g=>g[2].some(x=>x.id===r.id))?null:parts47(a)[0]
function wait47(a){
 const l=s47.pend.filter(x=>x.app===a.id)
 if(!l.length)return ''
 const who=[...new Set(l.filter(x=>x.after!=='now').map(x=>x.who))]
 return `<section class="wait47" role="region" aria-label="Changes not used yet"><div><b>${l.length===1?'1 change':l.length+' changes'} not used yet</b><ul>${l.map(x=>`<li><span>${esc(x.what)}</span><del>${esc(x.fromText)}</del>${ic('arrow','sm')}<ins>${esc(x.toText)}</ins></li>`).join('')}</ul><small>${esc(who.join(' and '))} ${who.length>1?'restart':'restarts'}: offline for about 10 seconds.</small></div><div>${button10('undo47','Forget '+(l.length>1?'them':'it'))}${button10('apply47','Use '+(l.length>1?'them':'it')+' now','','primary','check')}</div></section>`
}
const text47=v=>v===true?'On':v===false?'Off':v===''?'Not set':String(v)
function stage47(a,p,r,to){
 const k=key47(a,p,r.id),from=r.kind==='mem'?p.memLimit:value47(a,p,r)
 s47.pend=s47.pend.filter(x=>x.key!==k)
 if(to!==from)s47.pend.push({key:k,app:a.id,part:p?.id,id:r.id,mem:r.kind==='mem',after:r.after,from,to,who:p?p.name:a.name,what:(p&&parts47(a).length>1?p.name+': ':'')+(r.kind==='mem'?'memory':r.label.toLowerCase()),fromText:r.kind==='mem'?mem47(from):text47(from),toText:r.kind==='mem'?mem47(to):text47(to)})
 render()
}
function set47(a,k,to){
 const f=findRow47(a,k);if(!f)return
 let {p,r}=f;if(r.app)p=null
 if(r.after==='now'){const key=key47(a,p,r.id),from=value47(a,p,r);if(from===to)return;s47.val[key]=to;if(r.id==='name'){a.name=to||from}if(r.id==='what')a.what=to;render();return toast('Saved',r.label+': '+text47(to),'ok',()=>{s47.val[key]=from;if(r.id==='name')a.name=from;if(r.id==='what')a.what=from;render()})}
 stage47(a,p,r,to)
}
INPUT.find47=v=>{s47.find=v;s47.only=false;render()}
INPUT.set47=(v,el)=>set47(appOf(R.id),el.dataset.a,v.trim())
INPUT.mem47=(v,el)=>{const a=appOf(R.id),p=partOf(a,el.dataset.a);stage47(a,p,{id:'memory',kind:'mem',label:'Memory',after:'restart'},+v)}
ACT.flip47=(k,b)=>set47(appOf(R.id),k,b.getAttribute('aria-checked')!=='true')
ACT.form47=k=>{
 const a=appOf(R.id),{p,r}=findRow47(a,k),key=key47(a,r.app?null:p,r.id),v=s47.forms?.[key]||{}
 openWork10('sliders',r.label,esc((p&&!r.app?p:a).name),(r.hint?`<p>${esc(r.hint)}</p>`:'')+r.fields.map(([id,l,val,c])=>Array.isArray(c)?pickFlow10('f47-'+id,l,c,v[id]??val):entry10('f47-'+id,l,v[id]??val,c)).join('')+(r.after==='now'?'':noteFlow10('info',r.after==='deploy'?'Used from the next new version.':esc((p||a).name)+' restarts: offline for about 10 seconds.')),close10()+button10('formgo47',r.cta==='Change'?'Save':r.cta,k,'primary','check'))
}
ACT.formgo47=k=>{
 const a=appOf(R.id),{p,r}=findRow47(a,k),own=r.app?null:p,key=key47(a,own,r.id),v={}
 for(const [id] of r.fields)v[id]=$('#f47-'+id).value.trim()
 const first=r.fields.find(([id])=>v[id]);if(!first)return problem10('Fill in the first field.')
 const say=r.fields.map(([id,,val])=>v[id]!==val||id===first[0]?v[id]:'').filter(Boolean).slice(0,2).join(', ')
 s47.forms={...s47.forms,[key]:v};work10.close();set47(a,(own?own.id:'')+'|'+r.id,say)
}
ACT.look47=()=>{const p=chosen47(appOf(R.id));run47('refresh','Looking for updates',esc(p.name),['Ask for the newest version','Compare'],p.name+' is up to date.')}
ACT.user47=id=>{const a=appOf(R.id),q=partOf(a,id);run47('lock','A new password for '+q.name,where47(a),['Make a second user','Restart '+q.name+' with it','Remove the old user'],q.name+' has a new password.')}
ACT.tunnel47=()=>{const p=chosen47(appOf(R.id));openWork10('terminal','Open it from your computer',esc(p.name),'<p>Run this, then point your database program at the address it shows.</p>'+snippet10('Terminal','stackstead db connect '+p.name.toLowerCase().replace(/ .*/,'')),close10('Close'))}
ACT.only47=()=>{s47.only=!s47.only;s47.find='';render()}
ACT.more47=k=>{s47.more.has(k)?s47.more.delete(k):s47.more.add(k);render()}
ACT.clear47=()=>{s47.find='';s47.only=false;render();$('#find47')?.focus()}
ACT.goto47=k=>{const [pid,id]=k.split('|'),a=appOf(R.id);s47.find='';s47.only=false;s47.part[a.id]=pid;s47.flash=id;const h='#/app/'+a.id+'/settings'+(pid==='all'?'':'/'+pid);if(location.hash!==h)location.hash=h;else render();setTimeout(()=>$('#r47-'+id)?.scrollIntoView({block:'center'}),80)}
ACT.fail47=()=>{s47.fail=!s47.fail;render()}
ACT.undo47=()=>{s47.pend=s47.pend.filter(x=>x.app!==R.id);render();toast('Forgotten','Nothing was changed.')}

/* ---------- making a change: always the same three things (steps, result, undo) ---------- */
const nap47=ms=>new Promise(r=>setTimeout(r,ms))
async function run47(icon,title,scope,steps,done,apply,back){
 const id=++s47.seq,fail=s47.fail;s47.fail=false
 const draw=(at,st)=>openWork10(icon,title,scope,`<ol class="steps47">${steps.map((t,i)=>{const s=i<at?'ok':i>at?'':st;return `<li class="${s}">${ic(s==='ok'?'check':s==='bad'?'x':s==='now'?'spin':'clock',s==='now'?'spin':'')}<span>${esc(t)}</span></li>`}).join('')}</ol>${st==='bad'?noteFlow10('alert','<b>It did not work, so everything was put back.</b> Nothing has changed for your visitors.'):at>=steps.length?noteFlow10('okc','<b>Done.</b> '+esc(done)):''}`,
  st==='bad'?close10('Close')+button10('retry47','Try again','','primary','refresh'):at>=steps.length?(back?button10('takeback47','Undo'):'')+button10('closeWork10','Close','','primary'):close10('Carry on in the background'))
 s47.busy={retry:()=>run47(icon,title,scope,steps,done,apply,back),back}
 for(let i=0;i<steps.length;i++){
  if(work10.open||i===0)draw(i,'now');await nap47(800);if(s47.seq!==id)return
  if(fail&&i===steps.length-1){if(work10.open)draw(i,'bad');render();return}
 }
 apply?.();render();log(S.me.name,'changed:',done)
 if(work10.open)draw(steps.length,'ok');else toast('Done',done)
}
ACT.retry47=()=>s47.busy?.retry()
ACT.takeback47=()=>{s47.busy?.back?.();work10.close();render();toast('Undone','It is as it was before.')}
function use47(l,a){
 for(const x of l){if(x.mem){partOf(a,x.part).memLimit=x.to;(s47.mems??=new Set()).add(a.id+x.part)}else s47.val[x.key]=x.to}
 s47.pend=s47.pend.filter(x=>!l.includes(x))
}
const unuse47=(l,a)=>()=>{for(const x of l){if(x.mem)partOf(a,x.part).memLimit=x.from;else s47.val[x.key]=x.from}}
ACT.apply47=()=>{
 const a=appOf(R.id),l=s47.pend.filter(x=>x.app===a.id),who=[...new Set(l.map(x=>x.who))].join(' and ')
 run47('check','Using your changes',esc(a.name),['Save','Restart '+who,'Check that it works'],l.map(x=>x.what+' is now '+x.toText).join(', ')+'.',()=>use47(l,a),unuse47(l,a))
}

/* ---------- the tasks ---------- */
const where47=a=>esc(a.name)
function which47(a,p,name,list){return `<fieldset class="which47"><legend>Which part?</legend>${list.map(q=>{const f=q.mem/q.memLimit;return `<label><input type="radio" name="${name}" value="${q.id}" ${q===p?'checked':''}><i class="mark47">${partMark82(q,a)}</i><span><b>${esc(q.name)}</b><small>${role47(q)} · uses ${mem47(q.mem)} of ${mem47(q.memLimit)}</small></span>${f>.7?badge8('warn','Nearly full'):''}</label>`}).join('')}</fieldset>`}
function memTask47(a,p){
 const list=parts47(a);p??=[...list].sort((x,y)=>y.mem/y.memLimit-x.mem/x.memLimit)[0]
 if(s47.mem?.p!==p||s47.mem.app!==a.id)s47.mem={p,app:a.id,to:want47(p)}
 openWork10('chart','Give it more memory',where47(a),(list.length>1?which47(a,p,'mp47',list):'')+`<div id="step47">${stepper47(p)}</div>`,close10()+button10('memgo47','Set it to '+mem47(s47.mem.to),'','primary','check'))
 sync47()
}
/** One row: less, the amount, more; then how full it would be. The steps suit the part's own size. */
function stepper47(p){
 const to=s47.mem.to,l=fits47(p),i=l.indexOf(to),f=p.mem/to,want=want47(p)
 return `<div class="step47"><div><b>${esc(p.name)} may use</b><small>${to===p.memLimit?'As it is now':'Now '+mem47(p.memLimit)}</small></div>
 <div class="amount47" role="group" aria-label="Memory"><button data-act="less47" aria-label="Less" ${i<=0?'disabled':''}>−</button><output aria-live="polite">${mem47(to)}</output><button data-act="more48" aria-label="More" ${i>=l.length-1?'disabled':''}>+</button></div></div>
 <div class="meter47 wide47 ${f>.7?'warn':''}" role="img" aria-label="${Math.round(f*100)}% used"><i style="width:${Math.min(100,f*100)}%"></i></div>
 <p class="fill47"><span>Uses ${mem47(p.mem)}, ${Math.round(f*100)}% of it</span>${to===want?'<span class="good47">Suggested</span>':`<button class="link" data-act="sugg47">Use the suggested ${mem47(want)}</button>`}</p>
 <p class="then47">${to===p.memLimit?'Nothing changes yet.':`${esc(p.name)} restarts: offline for about 10 seconds. Nothing is lost.`}</p>`
}
function sync47(){const b=$('[data-act=memgo47]');if(!b)return;b.lastChild.textContent='Set it to '+mem47(s47.mem.to);b.disabled=s47.mem.to===s47.mem.p.memLimit}
function amount47(to,act){s47.mem.to=to;$('#step47').innerHTML=stepper47(s47.mem.p);sync47();const b=$(`#step47 [data-act=${act}]`);(b&&!b.disabled?b:$('#step47 button:not([disabled])'))?.focus({preventScroll:true})}
ACT.less47=()=>{const l=fits47(s47.mem.p);amount47(l[Math.max(0,l.indexOf(s47.mem.to)-1)],'less47')}
ACT.more48=()=>{const l=fits47(s47.mem.p);amount47(l[Math.min(l.length-1,l.indexOf(s47.mem.to)+1)],'more48')}
ACT.sugg47=()=>amount47(want47(s47.mem.p),'more48')
document.addEventListener('change',e=>{
 if(e.target.name==='mp47')memTask47(appOf(R.id),partOf(appOf(R.id),e.target.value))
 if(e.target.name==='ver47')$('[data-act=backgo47]').disabled=false
})
ACT.memgo47=()=>{const a=appOf(R.id),{p,to}=s47.mem,from=p.memLimit;s47.pend=s47.pend.filter(x=>x.key!==key47(a,p,'memory'));run47('chart','Setting '+p.name+' to '+mem47(to),where47(a),['Save the new limit','Restart '+p.name,'Check that it works'],p.name+' may now use '+mem47(to)+'.',()=>{p.memLimit=to;(s47.mems??=new Set()).add(a.id+p.id)},()=>{p.memLimit=from;s47.mems?.delete(a.id+p.id)})}
/** A shortcut: the page that has it, with its form ready. */
function lead47(tab,sel,a){
 s47.lead={tab,sel};const h='#/app/'+a.id+'/'+tab
 if(tab==='variables'){const p=chosen47(a);S.ui.v2.part[a.id]=p&&!data47(p)?p.id:'all'}
 if(location.hash!==h)location.hash=h;else render()
}
ACT.addr47=()=>lead47('domains','[data-act=dom7Add]',appOf(R.id))
ACT.var47=()=>lead47('variables','[data-act=v2Add]',appOf(R.id))
ACT.copy47=()=>lead47('environments','[data-act=addEnv]',appOf(R.id))
function arrive47(){
 const l=s47.lead;if(!l||l.tab!==R.tab)return
 setTimeout(()=>{const b=$('#page '+l.sel);if(!b||s47.lead!==l)return;s47.lead=null;let f=b.parentElement;while(f&&!f.querySelector('input')&&f.id!=='page')f=f.parentElement;if(!f||f.id==='page')f=b.parentElement;f.classList.add('lead47');f.scrollIntoView({block:'center'});(f.querySelector('textarea,input:not([type=checkbox])')||b).focus({preventScroll:true});setTimeout(()=>f.classList.remove('lead47'),2600)},120)
}
ACT.pass47=()=>{const a=appOf(R.id),p=chosen47(a)||parts47(a).find(data47);openWork10('lock','Change its password',esc(p.name),'<p>Stackstead makes a new one and gives it to every part that uses this database. You do not need to write it down.</p>'+noteFlow10('info','The app restarts: offline for about 10 seconds.'),close10()+button10('passgo47','Change it','','primary','check'));s47.db=p}
ACT.passgo47=()=>{const a=appOf(R.id),p=s47.db;run47('lock','Changing the password',esc(p.name),['Make a new password','Give it to the app’s parts','Check that they can sign in'],p.name+' has a new password.')}
ACT.back47=()=>{const a=appOf(R.id),l=depsOf(a.id).filter(d=>d.status!=='failed'&&d.status!=='running').slice(0,4);const live=l[0];const list=[...l.slice(1),...[['9d21f0c','Faster report pages',26],['4c1e7b2','New colours for charts',50],['77ab031','Fix the weekly email',98]].map(([commit,msg,h])=>({commit,msg,at:Date.now()-h*HOUR}))].slice(0,4)
 openWork10('clock','Go back to an earlier version',where47(a),`${live?`<p>Online now: <b>${esc(live.msg)}</b>, ${agoText(live.at)}.</p>`:''}<fieldset class="which47"><legend>Which one?</legend>${list.map(d=>`<label><input type="radio" name="ver47" value="${esc(d.commit)}"><span><b>${esc(d.msg)}</b><small>${agoText(d.at)} · it worked</small></span></label>`).join('')}</fieldset>`+noteFlow10('okc','Visitors move over once the older version answers. Your data stays as it is now.'),close10()+`<button class="btn primary" data-act="backgo47" disabled>${ic('clock','sm')}Go back to it</button>`)}
ACT.backgo47=()=>{const a=appOf(R.id),t=$('[name=ver47]:checked').closest('label').querySelector('b').textContent;run47('clock','Going back',where47(a),['Start the older version','Check that it works','Move visitors over'],'“'+t+'” is online again.',null,()=>{})}
ACT.backup47=()=>{const a=appOf(R.id),p=chosen47(a);run47('download','Backing up',esc((p||a).name),['Copy the data','Send it to your storage','Check the copy'],'The backup is safe, off the server.',()=>{S.backups.lastAt=Date.now()})}
ACT.stop47=()=>{const a=appOf(R.id),p=chosen47(a),l=p?[p]:parts47(a),off=l.every(stopped47),n=(p||a).name
 if(off)return run47('rocket','Starting '+n,where47(a),['Start it','Check that it works'],n+' works again.',()=>l.forEach(q=>q.status='running'))
 openWork10('ban','Stop '+n+'?',where47(a),`<p>${p?(data47(p)?'The app cannot read or save anything until you start it again.':p.kind==='web'?'Visitors see “This site is not running”.':'Its background work waits until you start it again.'):'Visitors see “This site is not running”.'}</p>`+noteFlow10('okc','Nothing is deleted. Start it again here at any time.'),close10()+button10('stopgo47','Stop it','','primary','ban'))}
ACT.stopgo47=()=>{const a=appOf(R.id),p=chosen47(a),l=p?[p]:parts47(a),n=(p||a).name;run47('ban','Stopping '+n,where47(a),['Let it finish what it is doing','Stop it'],n+' is stopped.',()=>l.forEach(q=>q.status='stopped'),()=>l.forEach(q=>q.status='running'))}
ACT.again47=()=>{const a=appOf(R.id),p=chosen47(a),n=(p||a).name;run47('refresh','Restarting '+n,where47(a),['Stop it','Start it','Check that it works'],n+' was restarted.')}
ACT.restore47=()=>{location.hash='#/restore/'+R.id}
ACT.add47=()=>newPart10(appOf(R.id))
ACT.do47=k=>new Map(Object.entries({mem:()=>memTask47(appOf(R.id),chosen47(appOf(R.id))||undefined),addr:ACT.addr47,var:ACT.var47,pass:ACT.pass47,back:ACT.back47,backup:ACT.backup47,restore:ACT.restore47,again:ACT.again47,stop:ACT.stop47,add:ACT.add47})).get(k)?.()
ACT.del47=()=>{const a=appOf(R.id),p=chosen47(a),n=(p||a).name;openWork10('alert','Delete '+n+'?',where47(a),`<p>${p?(data47(p)?'Its data is deleted, and the app stops working without it.':'Only this part is deleted.'):'All '+parts47(a).length+' of its parts and its data are deleted.'} A last backup is kept for 30 days.</p>`+entry10('dn47','Type '+n+' to be sure','',n),close10()+button10('delgo47','Delete it','','danger'))}
ACT.delgo47=()=>{const a=appOf(R.id),p=chosen47(a),n=(p||a).name;if($('#dn47').value.trim()!==n)return problem10('Type '+n+' exactly.');work10.close()
 if(p){const i=a.parts.indexOf(p);a.parts.splice(i,1);s47.part[a.id]='all';go('app/'+a.id+'/settings');render();return toast('Deleted '+n,'A last backup is kept for 30 days.','ok',()=>{a.parts.splice(i,0,p);render()})}
 const i=S.apps.indexOf(a);S.apps.splice(i,1);go('apps');toast('Deleted '+n,'A last backup is kept for 30 days.','ok',()=>{S.apps.splice(i,0,a);render()})}

/* ---------- where it appears ---------- */
const view47=VIEWS.app
VIEWS.app=r=>{
 const a=appOf(r.id)
 if(!a)return view47(r)
 if(r.tab==='settings'){
  const pid=(r.sub||'').split(':')[0]
  s47.part[a.id]=partOf(a,pid)&&parts47(a).length>1?pid:'all';s47.asked=null
  const box=makeBox10('div','',view47({...r,tab:'variables',sub:''})),tabs=box.querySelector('.tabs')
  tabs?.querySelectorAll('a').forEach(x=>{const on=x.hash.split('/')[3]==='settings';x.classList.toggle('on',on);on?x.setAttribute('aria-current','page'):x.removeAttribute('aria-current')})
  afterRender.length=0
  return (tabs?tabs.outerHTML:'')+page47(a)
 }
 const tool=['logs','metrics','terminal','variables'].includes(r.tab)&&parts47(a).length>1
 if(tool&&r.tab==='variables'){const c=partOf(a,s47.part[a.id]);S.ui.v2.part[a.id]=c&&!data47(c)?c.id:'all'}
 if(s47.lead&&s47.lead.tab!==r.tab)s47.lead=null
 if(['domains','variables','environments'].includes(r.tab))afterRender.push(arrive47)
 if(tool&&r.tab==='terminal'){const id=s47.part[a.id];S.ui.termPart[a.id]=partOf(a,id)?id:S.ui.termPart[a.id]||parts47(a)[0].id}
 if(r.tab==='database'&&!r.sub){const c=partOf(a,s47.part[a.id]);if(c&&canBrowse10(c))r={...r,sub:c.id}}
 const html=view47(r)
 if(r.tab==='database')afterRender.push(()=>database47(a,r.sub))
 if(r.tab==='files')afterRender.push(()=>places47(a))
 if(r.tab==='metrics'||tool)afterRender.push(()=>r.tab==='variables'?setTimeout(()=>follow47(a,r.tab,tool),0):follow47(a,r.tab,tool))
 return html
}
/** Logs, Metrics and Terminal: the same choice, in the same place, in place of their own. Metrics has charts only. */
function follow47(a,tab,tool){
 const page=$('#page'),at=page.querySelector('.toolhead82')
 if(!at||page.querySelector('.bar47,.charts47'))return
 let cur=partOf(a,s47.part[a.id])?s47.part[a.id]:'all'
 if(tab==='metrics')page.querySelector('.logs81')?.remove()
 if(tab==='logs'){
  const own=page.querySelector('select[aria-label="Part"]')
  if(own){(own.closest('label')||own).style.display='none';if(own.value!==cur&&s47.asked!==a.id+cur){s47.asked=a.id+cur;setTimeout(()=>INPUT.part81(cur,own),0)}}
 }
 if(tab==='terminal'){cur=S.ui.termPart[a.id]||parts47(a)[0].id;page.querySelectorAll('[data-act=termPart]').forEach(b=>{const g=b.closest('[role=group],.seg')||b;g.style.display='none'})}
 if(tab==='variables'){const c=partOf(a,cur);if(c&&data47(c))cur='all';page.querySelectorAll('[data-act=v2Part]').forEach(b=>{const g=b.closest('[role=group],.seg')||b;g.style.display='none'})}
 let html=tool?bar47(a,cur,tab==='terminal',tab==='variables'):''
 if(tab==='metrics'&&(cur!=='all'||!tool)){
  const p=cur==='all'?parts47(a)[0]:partOf(a,cur)
  html+=`<div class="charts47">${chart47(p,'Memory',p.hist.mem,mem47(Math.round(p.mem)),'of '+mem47(p.memLimit)+' it may use')}${chart47(p,'Processor',p.hist.cpu,Math.round(p.cpu)+'%','of the server')}</div>`
  if(cur!=='all')page.querySelectorAll('.perf8,.incident81,.usage81').forEach(x=>x.remove())
 }
 at.insertAdjacentHTML('afterend',html)
}
let grad47=0
function chart47(p,name,v,now,of){
 const W=600,H=150,lo=Math.min(...v)*.97,hi=Math.max(...v)*1.03,pt=v.map((y,i)=>(i*W/(v.length-1)).toFixed(1)+' '+(H-8-(y-lo)/(hi-lo||1)*(H-24)).toFixed(1)),g='g47'+(++grad47)
 return `<section class="panel8 chart47"><header><h2>${name}</h2><span class="now47"><b>${now}</b> ${esc(of)}</span></header><svg viewBox="0 0 ${W} ${H}" preserveAspectRatio="none" role="img" aria-label="${esc(p.name)}: ${name.toLowerCase()} over the last hour"><defs><linearGradient id="${g}" x1="0" x2="0" y1="0" y2="1"><stop stop-color="currentColor" stop-opacity=".22"/><stop offset="1" stop-color="currentColor" stop-opacity="0"/></linearGradient></defs><path d="M${pt.join('L')}L${W} ${H}L0 ${H}Z" fill="url(#${g})"/><path d="M${pt.join('L')}" fill="none" stroke="currentColor" stroke-width="1.8" vector-effect="non-scaling-stroke" stroke-linejoin="round"/></svg><footer><span>1 hour ago</span><span>Now</span></footer></section>`
}
/* ---------- Database: every database of the app, chosen at the top, ClickHouse too ---------- */
Object.assign(partOf(appOf('countlytics'),'ch'),{managed:true,tech:'Run by Stackstead'})
const canLook47=canBrowse10
canBrowse10=p=>canLook47(p)||/clickhouse/i.test(p?.name||'')
const fixtures47=dbFixtures10
dbFixtures10=(a,p,env)=>{
 if(a.id!=='countlytics')return fixtures47(a,p,env)
 if(p.id==='ch')return fixtures47(a,p,env)
 const day=i=>new Date(Date.UTC(2026,11,22-i)).toISOString().slice(0,10)
 const table=(name,cols,rows,size)=>({name,cols:['id',...cols],rows:rows.map((r,i)=>[1001+i,...r]),size})
 return [table('sites',['name','host','timezone','created_on'],[['Beleteye','beleteye.example','Africa/Lagos',day(80)],['Biribo','biribo.example','Africa/Lagos',day(61)],['Plantnimals','plantnimals.example','Europe/London',day(33)]],'24 KB'),
  table('members',['name','role','joined_on'],[['Ada Okafor','Owner',day(90)],['Mina Cole','Editor',day(44)]],'16 KB')]
}
function database47(a,sub){
 const page=$('#page'),at=page.querySelector('.toolhead82'),list=parts47(a).filter(canBrowse10),p=partOf(a,sub)||list[0]
 if(!at||!p||page.querySelector('.bar47'))return
 at.insertAdjacentHTML('afterend',bar47(a,p.id,true,false,true))
 const own=page.querySelector('#dbSource10')
 if(own)own.outerHTML=`<strong>${esc(p.name)}</strong>`
 const where=page.querySelector('.dbSchema10');if(where&&/clickhouse/i.test(p.name))where.textContent=a.id
}

/* ---------- Files: folders on the server and storage outside it, side by side ---------- */
FILES.telema=[...(FILES.telema||[]),{id:'reports',gb:.3,path:'/app/reports',parts:['Worker'],tree:{'':[['weekly','dir',.3,1],['last-run.txt','file',.000002,0,'Finished in 41 seconds.']],weekly:[['2026-12-21.pdf','file',.0012,5]]}},{id:'telema-uploads',gb:6.2,path:'telema-uploads',parts:['Web','Worker'],outside:'Cloudflare R2',tree:{
 '':[['avatars','dir',.4,1],['exports','dir',1.1,0],['uploads','dir',4.7,0],['robots.txt','file',.000001,40]],
 avatars:[['ada.webp','file',.00004,12],['mina.webp','file',.00003,1]],
 exports:[['keywords-2026-12-26.csv','file',.0021,0],['keywords-2026-12-19.csv','file',.0019,7]],
 uploads:[['2026','dir',4.7,0]],'uploads/2026':[['brief-landing-page.pdf','file',.0031,2],['cover.png','file',.0008,0]]}}]
function places47(a){
 const page=$('#page'),at=page.querySelector('.toolhead82'),l=filesOf(a)
 if(!at||!l.length||page.querySelector('.bar47'))return
 const v=l.find(x=>x.id===S.ui.files.vol)||l[0]
 page.querySelectorAll('.places82,.l7-fs').forEach(x=>x.remove())
 at.insertAdjacentHTML('afterend',`${l.length>1?`<nav class="bar47" aria-label="Which files">${l.map(x=>`<button data-act="fileVol" data-a="${esc(x.id)}" aria-pressed="${x===v}"><i class="mark47">${ic(x.outside?'cloud':'files')}</i><span><b>${esc(x.id)}</b><small>${esc(x.outside?x.outside+', outside the server':'On '+envServer(a))}</small></span></button>`).join('')}</nav>`:''}
  ${v.outside?`<p class="look47">${ic('lock','sm')}<span><b>Look and download only.</b> ${esc(v.id)} is on ${esc(v.outside)}. Stackstead opens it with the keys ${esc(a.name)} already has, and never shows them.</span></p>`:''}`)
 if(!v.outside)return
 page.querySelector('.l7-rail,.fileinfo82')?.remove();page.querySelector('.f7-path')?.remove();page.querySelector('.l7.f7')?.classList.add('outside47')
 page.querySelectorAll('[data-act=fileFolder],[data-act=fileUpload],[data-act=fileSave],.f7-acts .rel').forEach(x=>x.remove())
 const note=page.querySelector('.f7-main>p:last-child');if(note)note.textContent=v.id+' is used by '+v.parts.join(' and ')+'.'
 const text=page.querySelector('#fileText10');if(text)text.readOnly=true
}

/* From the Overview, a part's Settings opens that part's, with the choice shown at the top. */
if(!location.hash||location.hash==='#/')location.replace('#/app/countlytics/settings')
