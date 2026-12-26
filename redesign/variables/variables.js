// Variables, one row for each name (#2478, #2479). Sits on the app settings drawing, so the choice of
// a part at the top is the same one. Sample data only: every value here is made up.
{
 const from=appOf('countlytics')
 if(from&&!appOf('plantnimals')){
  const a=structuredClone(from),pg=a.parts.find(p=>p.kind==='db')
  const worker=(id,name)=>part(id,name,'worker',{tech:'Works in the background',memLimit:512,mem:210,cpu:3,reaches:[pg.id]})
  const web=a.parts.find(p=>p.public)||a.parts[0]
  Object.assign(a,{id:'plantnimals',name:'plantnimals',address:'plantnimals.example'})
  a.parts=[web,worker('gen','worker-generation'),worker('mnt','worker-maintenance'),worker('med','worker-media'),worker('sea','worker-search'),pg]
  web.name='web'
  S.apps.unshift(a)
 }
 const every='all',W=['gen','mnt','med','sea'],five=[appOf('plantnimals').parts[0].id,...W],web=five[0]
 const each=(k,v,ids,more={})=>ids.map(id=>({k,v,from:'you',applies:[id],...more}))
 const secret={secret:true}
 S.ui.v2=S.ui.v2||{show:{},edit:null,part:{}}
 S.v2={...S.v2,plantnimals:[
  {k:'ANTHROPIC_API_KEY',v:'sample-key-for-the-site',from:'you',applies:[web],...secret},
  ...each('ANTHROPIC_API_KEY','sample-key-for-the-workers',W,secret),
  ...each('BATCH_FLUSH_MAX_AGE_MS','300000',W),
  {k:'LOG_LEVEL',v:'info',from:'you',applies:every},
  {k:'LOG_LEVEL',v:'debug',from:'you',applies:['med']},
  {k:'S3_ENDPOINT',v:'https://files.example',from:'you',applies:every},...each('S3_ENDPOINT','',five),
  {k:'S3_ACCESS_KEY_ID',v:'sample-access-key',from:'you',applies:every,...secret},...each('S3_ACCESS_KEY_ID','',five,secret),
  {k:'S3_SECRET_ACCESS_KEY',v:'sample-secret-access-key',from:'you',applies:every,...secret},...each('S3_SECRET_ACCESS_KEY','',five,secret),
  {k:'S3_BUCKET',v:'plantnimals-files',from:'you',applies:every},...each('S3_BUCKET','',five),
  {k:'SITE_URL',v:'https://plantnimals.example',from:'you',applies:every},
  {k:'WORKER_ROLE',v:'generation',from:'you',applies:['gen']},{k:'WORKER_ROLE',v:'maintenance',from:'you',applies:['mnt']},
  {k:'WORKER_ROLE',v:'media',from:'you',applies:['med']},{k:'WORKER_ROLE',v:'search',from:'you',applies:['sea']},
  {k:'DATABASE_URL',v:'postgresql://app@db:5432/app',from:'stackstead',src:'PostgreSQL',applies:every,...secret},
  {k:'PUBLIC_URL',v:'https://plantnimals.example',from:'stackstead',src:'Its address',applies:every},
  {k:'PORT',v:'3000',from:'stackstead',src:'Each part with a port',applies:[web]},
 ]}
}
const s48={open:new Set(),show:new Set(),edit:null,q:'',mode:'all'}
const runs48=a=>v2Runs(a)
const live48=x=>x.staged!=='gone'
const gets48=(x,id)=>x.applies==='all'||x.applies.includes(id)
/** The row a part really reads: its own before the one for every part. */
const used48=(rows,id)=>rows.find(x=>live48(x)&&x.applies!=='all'&&gets48(x,id))||rows.find(x=>live48(x)&&x.applies==='all')
const name48=(a,id)=>partOf(a,id).name
/** "Every part", "web", "web and worker-media", "web and 3 others". */
function who48(a,ids){
 const all=runs48(a),n=ids.map(id=>name48(a,id))
 if(!n.length)return 'No part'
 if(ids.length===all.length)return 'Every part'
 return n.length===1?n[0]:n.length===2?n.join(' and '):n[0]+' and '+(n.length-1)+' others'
}
/** The same after "Empty on": "all 5 parts". */
const on48=(a,ids)=>ids.length===runs48(a).length?`all ${ids.length} parts`:who48(a,ids)
/** One name: its values, each with the parts that read it, and what stands in the way of the one for every part. */
function group48(a,k){
 const rows=v2List(a).filter(x=>x.k===k),parts=runs48(a).map(p=>p.id),values=[]
 for(const id of parts){
  const x=used48(rows,id)
  if(!x)continue
  const at=values.find(y=>y.v===x.v)
  if(at){at.ids.push(id);if(!at.rows.includes(x))at.rows.push(x)}else values.push({v:x.v,ids:[id],rows:[x]})
 }
 const shared=rows.find(x=>live48(x)&&x.applies==='all')
 if(shared&&!values.some(y=>y.rows.includes(shared)))values.unshift({v:shared.v,ids:[],rows:[shared]})
 const empty=shared&&shared.v?values.filter(y=>y.v===''&&!y.rows.includes(shared)).flatMap(y=>y.ids):[]
 return {k,rows,values,shared,empty,secret:rows.some(x=>x.secret),from:rows[0].from,src:rows[0].src,staged:rows.some(x=>x.staged)}
}
const groups48=a=>[...new Set(v2List(a).map(x=>x.k))].map(k=>group48(a,k))
const shown48=(g,y)=>y.v===''?'<span class="none48">Empty</span>':!g.secret||s48.show.has(g.k)?`<code>${esc(y.v)}</code>`:'<code>••••••••••••</code>'
const whoTag48=(a,ids)=>`<span class="who48 ${ids.length?'':'off'}" title="${esc(ids.map(id=>name48(a,id)).join(', '))}">${esc(who48(a,ids))}</span>`

function row48(a,g,part){
 const locked=g.from==='stackstead',one=g.values.length===1,open=s48.open.has(g.k)&&!one&&!part
 const y=part?g.values.find(v=>v.ids.includes(part)):one?g.values[0]:null
 if(part&&!y)return ''
 const own=part&&g.shared&&!y.rows.includes(g.shared)
 const note=g.staged?'<span class="wait48">Waits for the next deployment</span>':locked?esc(g.src):own&&y.v!==''?'Its own, in place of the value for every part':''
 const eye=g.secret&&(part?y.v:g.values.some(v=>v.v))?`<button class="btn ghost icon sm" data-act="eye48" data-a="${g.k}" aria-label="${s48.show.has(g.k)?'Hide':'Show'} ${g.k}">${ic(s48.show.has(g.k)?'eyeoff':'eye')}</button>`:''
 const acts=locked?`<span class="lock48">${ic('lock','sm')}</span>`:g.staged?`<button class="btn ghost sm" data-act="undo48" data-a="${g.k}">Undo</button>`:`<button class="btn ghost icon sm" data-act="edit48" data-a="${g.k}|${part||''}" aria-label="Change ${g.k}">${ic('pencil82','sm')}</button>`
 const bad=g.empty.length&&(!part||g.empty.includes(part))
 return `<div class="name48 ${bad?'bad48':''} ${g.staged?'staged48':''}">
 <div class="line48"><div class="n48"><b class="mono">${g.secret?'<i class="dot48"></i>':''}${esc(g.k)}</b>${note?`<small>${note}</small>`:''}</div>
 <div class="v48">${y?shown48(g,y):`<button class="more48" data-act="open48" data-a="${g.k}" aria-expanded="${open}">${g.values.length} values ${ic('down','sm')}</button>`}</div>
 <div class="w48">${part?`<span class="who48">${y.rows.some(x=>x.applies==='all')?'Set for every part':locked?'':'Its own'}</span>`:y?whoTag48(a,y.ids):'<span class="who48 off">By part</span>'}</div>
 <div class="a48">${eye}${acts}</div></div>
 ${open?`<ul class="values48">${g.values.map((v,i)=>`<li><span class="to48">${v.ids.length?esc(v.ids.map(id=>name48(a,id)).join(', ')):'Every part, but none reads it'}</span>${shown48(g,v)}${locked||g.staged?'':`<button class="btn ghost sm" data-act="edit48" data-a="${g.k}|#${i}">Change</button>`}</li>`).join('')}</ul>`:''}
 ${bad?`<div class="fix48">${ic('alert','sm')}<span><b>Empty on ${esc(part?name48(a,part):on48(a,g.empty))}.</b> The value you set for every part is not used there.</span><button class="btn sm" data-act="use48" data-a="${g.k}">Use it</button></div>`:''}
 </div>`
}
function list48(a){
 const c=partOf(a,s47.part[a.id]),part=c&&!data47(c)?c.id:'',all=groups48(a)
 const q=s48.q.trim().toLowerCase(),fits=g=>(!q||g.k.toLowerCase().includes(q)||!g.secret&&g.values.some(v=>v.v.toLowerCase().includes(q)))&&(!part||g.values.some(v=>v.ids.includes(part)))
 const inMode={all:()=>true,secrets:g=>g.secret,look:g=>g.empty.length,staged:g=>g.staged}
 const seen=all.filter(fits),bad=seen.filter(g=>g.empty.length&&(!part||g.empty.includes(part)))
 if(s48.mode==='look'&&!bad.length)s48.mode='all'
 const tabs=[['all','All · '+seen.length],['secrets','Secrets · '+seen.filter(g=>g.secret).length],['staged','Pending · '+seen.filter(g=>g.staged).length]]
 if(bad.length)tabs.splice(1,0,['look','Empty · '+bad.length])
 const pick=seen.filter(inMode[s48.mode]),block=(from,name,note)=>{const l=pick.filter(g=>g.from===from);return l.length?`<div class="head48"><b>${name}</b> ${l.length}${note?`<small>${note}</small>`:''}</div>${l.map(g=>row48(a,g,part)).join('')}`:''}
 return `${bad.length>1?`<section class="top48">${ic('alert')}<div><b>${bad.length} values you set are not used</b><p>${esc(bad.map(g=>g.k).join(', '))} are empty on some parts, and an empty value of a part's own comes first.</p></div>
 <button class="btn primary" data-act="ask48">Use the values for every part</button></section>`:''}
 <section class="panel8 list48"><header><h2>Variables</h2>${switch82('mode48',s48.mode,tabs)}<label class="find48">${ic('search','sm')}<input id="q48" class="input" type="search" data-in="q48" placeholder="Find a variable" aria-label="Find a variable" value="${esc(s48.q)}"></label></header>
 <form class="add48" onsubmit="return false"><input class="input mono" id="nk48" placeholder="NEW_NAME, or paste a .env" aria-label="Name"><input class="input mono" id="nv48" placeholder="Its value" aria-label="Value">
 <select class="input" id="nw48" aria-label="Goes to"><option value="all">Every part</option>${runs48(a).map(p=>`<option value="${p.id}" ${part===p.id?'selected':''}>${esc(p.name)}</option>`).join('')}</select>${primary10('add48','Add','','plus')}</form>
 ${block('needs','Needs a value','')+block('you','Yours','')+block('stackstead','Set by Stackstead','They follow by themselves.')+block('default','Kept from .env.example','')||'<p class="nothing48">No variable by that name.</p>'}</section>`
}
const vars48=tabVars7b
tabVars7b=a=>(S.ui.v7mode||'list')==='env'?vars48(a):`<div class="v7v"><div class="v7-bar">${segHTML('v7Mode',[['list',ic('list','sm')+'List'],['env',ic('logs','sm')+'.env file']],'list','sm')}</div>${list48(a)}</div>`

ACT.open48=k=>{s48.open.has(k)?s48.open.delete(k):s48.open.add(k);render()}
ACT.eye48=k=>{s48.show.has(k)?s48.show.delete(k):s48.show.add(k);render()}
ACT.mode48=m=>{s48.mode=m;render()}
INPUT.q48=v=>{s48.q=v;render();const el=$('#q48');el.focus();el.setSelectionRange(v.length,v.length)}
/** Takes the parts' empty values away, so the one for every part is read. */
function use48(a,ks){
 for(const x of v2List(a))if(ks.includes(x.k)&&x.applies!=='all'&&x.v===''&&live48(x)){x.staged='gone';stage(a.id,'v48.'+v2Key(a,x),x.k+' · '+name48(a,x.applies[0]),'use the value for every part')}
}
ACT.use48=k=>{const a=appOf(R.id);use48(a,[k]);toast(k+' is used everywhere','It waits for the next deployment.');render()}
ACT.ask48=()=>{
 const a=appOf(R.id),bad=groups48(a).filter(g=>g.empty.length)
 openWork10('braces','Use the values for every part',esc(a.name),`<p>These are empty on some parts. The empty ones go, and those parts read the value you set for every part.</p>
 <ul class="ask48">${bad.map(g=>`<li><label><input type="checkbox" checked value="${g.k}"><b>${g.k}</b><small>Empty on ${esc(on48(a,g.empty))}</small></label></li>`).join('')}</ul>
 <p>Leave one out if a part must really have it empty. Nothing runs differently until you deploy.</p>`,close10()+primary10('askgo48','Use them'))
}
ACT.askgo48=()=>{const ks=$$('.ask48 input:checked').map(x=>x.value);work10.close();use48(appOf(R.id),ks);toast(ks.length+' values are used everywhere','They wait for the next deployment.');render()}
ACT.undo48=k=>{
 const a=appOf(R.id),l=v2List(a)
 for(const x of [...l])if(x.k===k&&x.staged){if(x.staged==='new')l.splice(l.indexOf(x),1);else{if(x.staged==='changed')x.v=x.before;x.staged=null}}
 S.pending[a.id]=(S.pending[a.id]||[]).filter(c=>!c.label?.startsWith(k));toast('Undone',k+' is as it was.');render()
}
/** Changing a value: for which parts is asked in the same panel, so one press can change all of them. */
ACT.edit48=key=>{
 const a=appOf(R.id),[k,at]=key.split('|'),g=group48(a,k),y=at?.startsWith('#')?g.values[+at.slice(1)]:at?{v:g.values.find(v=>v.ids.includes(at)).v,ids:[at]}:g.values.length===1?g.values[0]:{v:'',ids:runs48(a).map(p=>p.id)}
 openWork10('braces',k,esc(a.name),`<label class="f48" for="ev48">New value</label><input id="ev48" class="input mono" ${g.secret?'type="password"':''} value="${esc(g.secret?'':y.v)}" placeholder="${g.secret?'Paste the new value':''}" autocomplete="off">
 <fieldset class="for48"><legend>Which parts get it</legend>${runs48(a).map(p=>`<label><input type="checkbox" value="${p.id}" ${y.ids.includes(p.id)?'checked':''}>${esc(p.name)}<small>${esc((v=>!v?'Has none':v.v===''?'Empty now':y.ids.includes(p.id)&&g.values.length===1?'':'Has a value')(g.values.find(v=>v.ids.includes(p.id))))}</small></label>`).join('')}</fieldset>
 <p>Parts you leave out keep what they have.</p>`,close10()+button10('gone48','Remove it',k,'danger')+primary10('save48','Save',k))
}
ACT.save48=k=>{
 const a=appOf(R.id),l=v2List(a),v=$('#ev48').value,ids=$$('.for48 input:checked').map(x=>x.value),g=group48(a,k)
 if(!ids.length)return problem10('Choose at least one part.')
 if(!v&&g.secret)return problem10('Paste the new value.')
 const all=ids.length===runs48(a).length,at=l.findIndex(x=>x.k===k)
 const add=applies=>l.splice(at,0,{k,v,from:'you',applies,secret:g.secret,staged:'new'})
 for(const x of [...l])if(x.k===k&&live48(x)&&(x.applies==='all'?all:x.applies.every(id=>ids.includes(id))))x.staged==='new'?l.splice(l.indexOf(x),1):x.staged='gone'
 if(all)add('all');else for(const id of ids)add([id])
 stage(a.id,'v48.'+k,k,g.secret?'a new value':v);work10.close();toast(k+' changed for '+(all?'every part':who48(a,ids)),'It waits for the next deployment.');render()
}
ACT.gone48=k=>{const a=appOf(R.id);for(const x of v2List(a))if(x.k===k)x.staged='gone';stage(a.id,'v48.'+k,k,'removed');work10.close();toast(k+' removed','It waits for the next deployment.');render()}
ACT.add48=()=>{
 const a=appOf(R.id),k=$('#nk48').value.trim().toUpperCase().replace(/[^A-Z0-9_]/g,'_'),w=$('#nw48').value
 if(!k)return $('#nk48').focus()
 v2List(a).unshift({k,v:$('#nv48').value,from:'you',applies:w==='all'?'all':[w],secret:/KEY|SECRET|TOKEN|PASS/.test(k),staged:'new'});stage(a.id,'v48.'+k,k,'added');toast(k+' added','It waits for the next deployment.');render()
}
