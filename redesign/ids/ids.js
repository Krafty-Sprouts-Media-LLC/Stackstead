// One ID for each app and part, shown, copied and searched for everywhere (#2493), and names for what a
// deleted app left (#2491). Sits on the app settings drawing. Sample data only: every ID is made up.
/** The same letters for the same thing, every time the drawing opens. */
const hex52=(s,n)=>{let h=2166136261,o='';for(let i=0;o.length<n;i++){for(const c of s+i){h^=c.charCodeAt(0);h=Math.imul(h,16777619)>>>0}o+=h.toString(16).padStart(8,'0')}return o.slice(0,n)}
const id52=a=>a.id==='telema'?'7c41e09ab352':hex52('app'+a.id,12)
const pid52=(a,p)=>hex52('part'+a.id+p.id,8)
/** What an app has on its server: what it is in words, then what the server calls it. */
function has52(a){
 const parts=a.parts.filter(p=>!p.external),v=[]
 for(const p of parts)if(data47(p))v.push({part:p,what:p.name+', its data',name:`ss-vol-${id52(a)}-${p.id}`,size:p.diskGb||.3})
 for(const f of filesOf(a).filter(f=>!f.outside))v.push({part:parts[0],what:f.parts.join(' and ')+', '+f.id,name:`ss-vol-${id52(a)}-${f.id}`,size:f.gb})
 return {copies:parts.flatMap(p=>Array.from({length:p.status==='stopped'?0:p.copies||1},(_,i)=>({part:p,what:p.name+((p.copies||1)>1?', copy '+(i+1):''),name:`ss-${pid52(a,p)}-${hex52('v'+a.id,8)}-${i+1}`}))),volumes:v,network:[{what:'Joins its parts, closed to everyone else',name:'ss-env-'+id52(a)}]}
}
const GONE52=[
 {name:'My Old Blog',id:'2f90b1c7d3e4',on:'24 December',made:'19 December',why:'deleted',list:[['WordPress files','wordpress',24.6],['MariaDB, its data','db-mariadb',1.4],['Redis, its data','db-redis',.01]]},
 {name:'Shop test',id:'b81d44e0a97c',on:'12 December',made:'10 December',why:'deleted',list:[['PostgreSQL, its data','db-postgres',.33]]},
 {name:'Recipes',id:'50ce7f12ab68',on:'9 December',made:'2 December',why:'moved to test-01',list:[['Uploads','media',.5]]}]
const vol52=(g,k)=>`ss-vol-${g.id}-${k}`
const code52=(name,what='ID')=>`<span class="code52"><code>${esc(name)}</code><button class="btn ghost icon sm" data-act="copy52" data-a="${esc(name)}" aria-label="Copy ${esc(name)}" data-tip="Copy">${ic('copy','sm')}</button></span>`
ACT.copy52=v=>copy(v,'ID')

/* ---------- on the app: its ID, and what it has on the server ---------- */
const groups52=groups47
groups47=(a,p)=>{
 const out=groups52(a,p)
 if(p){
  const at=out.find(g=>/How it runs|What runs/.test(g[0]))||out[0]
  at[2].unshift(row47('id52','Its ID','What this part is called on the server. It never changes.',pid52(a,p),{kind:'info',tech:'Service ID'}))
 }else{
  out[0][2].push(row47('id52','Its ID','What this app is called on the server. It stays the same when you rename or move it.',id52(a),{kind:'info',tech:'Environment ID'}),
   row47('has52','What it has on the server','Its running copies, its files and data, and its network.','',{kind:'act',act:'has52',cta:'See it all'}))
 }
 return out
}
const line52=line47
line47=(a,p,r,flash)=>{const h=line52(a,p,r,flash);return r.id==='id52'?h.replace(/<span class="say47">([^<]*)<\/span>/,(_,v)=>code52(v)):h}
const row52=(what,name,right='',hit='')=>`<li class="${hit&&name===hit?'hit52':''}"><div><b>${esc(what)}</b>${code52(name)}</div><span>${right}</span></li>`
function hasPanel52(a,hit=''){
 const h=has52(a),gb=h.volumes.reduce((n,v)=>n+v.size,0)
 openWork10('layers',`What ${a.name} has on ${envServer(a)}`,'ID '+id52(a),`
 <h3 class="h52">Running copies</h3><ul class="list52">${h.copies.map(x=>row52(x.what,x.name,'',hit)).join('')||'<li>Nothing is running.</li>'}</ul>
 <h3 class="h52">Files and data <small>${fmtGb(gb)}</small></h3><ul class="list52">${h.volumes.map(x=>row52(x.what,x.name,fmtGb(x.size),hit)).join('')||'<li>It keeps nothing on the server.</li>'}</ul>
 <h3 class="h52">Network</h3><ul class="list52">${h.network.map(x=>row52(x.what,x.name,'',hit)).join('')}</ul>
 <div class="how52"><b>In the server’s terminal</b><p>Its name is on everything it runs there, so you can list it by name.</p>${code52('docker ps --filter label=stackstead.app='+a.id)}</div>`,close10('Close'))
 $('.hit52')?.scrollIntoView({block:'center'})
}
ACT.has52=()=>hasPanel52(appOf(R.id))

/* ---------- search: a whole code, or a piece of one ---------- */
const items52=paletteItems
paletteItems=function(){
 const out=items52(),q=S.ui.pq.trim().toLowerCase()
 if(q.length<4||!/^[a-z0-9-]+$/.test(q))return out
 const hits=[],add=(icon,t,s,run)=>hits.push({g:'By its ID',icon,t,s,run})
 for(const a of S.apps){
  const h=has52(a)
  if(id52(a).includes(q))add('apps',a.name,'App · '+id52(a),()=>go('app/'+a.id+'/settings'))
  for(const v of h.volumes)if(v.name.includes(q))add('files',a.name+', '+v.what,v.name,()=>{go('app/'+a.id+'/settings');setTimeout(()=>hasPanel52(a,v.name),350)})
  for(const p of a.parts.filter(p=>!p.external))if(pid52(a,p).includes(q)||h.copies.some(c=>c.part===p&&c.name.includes(q)))add(partIcon(p),a.name+', '+p.name,'Part · '+pid52(a,p),()=>go('app/'+a.id+'/settings/'+p.id))
 }
 for(const g of GONE52)if(g.id.includes(q)||g.list.some(x=>vol52(g,x[1]).includes(q)))add('trash',g.name+' ('+(g.why==='deleted'?'deleted '+g.on:g.why)+')',fmtGb(g.list.reduce((n,x)=>n+x[2],0))+' left on apps-01',()=>{go('server/apps-01');setTimeout(()=>review52(g.id),350)})
 return [...hits.slice(0,12),...out]
}

/* ---------- on the server: names first, the code under them ---------- */
const disk52=hostDisk10
hostDisk10=s=>{
 const h=disk52(s)
 if(s.id!=='apps-01')return h
 const left=GONE52.reduce((n,g)=>n+g.list.reduce((m,x)=>m+x[2],0),0)
 return h.replace('<footer>',`<div class="left52"><p><b>${fmtGb(left)} left by apps no longer here.</b> The most is from ${esc(GONE52[0].name)}, deleted ${GONE52[0].on}.</p>${button10('review52','Review','','sm')}${button10('each52','See each app','','sm ghost')}</div><footer>`)
}
const pick52=new Set()
function review52(hit=''){
 openWork10('database','Left by apps no longer here','apps-01',`<p>Nothing uses these now. Removing one deletes its files for good.</p>
 ${GONE52.length?GONE52.map(g=>`<section class="gone52 ${g.id===hit?'hit52':''}"><header><label><input type="checkbox" data-ch="tick52" data-a="${g.id}" ${pick52.has(g.id)?'checked':''}><b>${esc(g.name)}</b></label><strong>${fmtGb(g.list.reduce((n,x)=>n+x[2],0))}</strong></header>
  <p>${g.why==='deleted'?'Deleted '+g.on:g.why[0].toUpperCase()+g.why.slice(1)+' on '+g.on} · made ${g.made} · ${code52(g.id)}</p>
  <ul class="list52">${g.list.map(([w,k,n])=>row52(w,vol52(g,k),n<.05?Math.round(n*1000)+" MB":fmtGb(n))).join('')}</ul></section>`).join(''):'<p class="none52">Nothing is left.</p>'}`,
 `${button10('drop52','Remove'+(pick52.size?' '+plural(pick52.size,'app')+'’s files':''),'','danger')}${close10('Close')}`)
 $('.workFoot10 [data-act=drop52]').disabled=!pick52.size
 $('.gone52.hit52')?.scrollIntoView({block:'center'})
}
INPUT.tick52=(v,el)=>{el.checked?pick52.add(el.dataset.a):pick52.delete(el.dataset.a);review52()}
ACT.review52=()=>review52()
ACT.drop52=()=>{
 const l=GONE52.filter(g=>pick52.has(g.id));work10.close()
 confirmBox({title:'Remove what '+l.map(g=>g.name).join(' and ')+' left?',body:`<b>${fmtGb(l.reduce((n,g)=>n+g.list.reduce((m,x)=>m+x[2],0),0))}</b> of files and data on apps-01 go for good. Backups you kept are not touched.`,cta:'Remove for good',tone:'bad',run:()=>{
  for(const g of l){GONE52.splice(GONE52.indexOf(g),1);log('You','removed what',g.name,'left on apps-01')}
  pick52.clear();toast('Removed','Activity says what, by name and ID.');render()}})
}
ACT.each52=()=>{
 const apps=appsOn('apps-01').map(a=>({a,h:has52(a)})).map(x=>({...x,gb:x.h.volumes.reduce((n,v)=>n+v.size,0)})).sort((p,q)=>q.gb-p.gb)
 openWork10('server','What apps keep on apps-01','Largest first',apps.map(({a,h,gb})=>`<section class="gone52"><header><button class="app52" data-act="go52" data-a="${a.id}">${mark8(a)}<b>${esc(a.name)}</b></button><strong>${fmtGb(gb)}</strong></header><p>${code52(id52(a))}</p>${h.volumes.length?`<ul class="list52">${h.volumes.map(v=>row52(v.what,v.name,fmtGb(v.size))).join('')}</ul>`:''}</section>`).join(''),close10('Close'))
}
ACT.go52=id=>{work10.close();go('app/'+id+'/settings')}

const try52=document.createElement('aside')
try52.className='try52';try52.innerHTML=`<b>Try the drawing</b><button data-act="find52" data-a="7c41e09ab352">Search an app’s ID</button><button data-act="find52" data-a="ss-vol-2f90b1c7d3e4-wordpress">Search a volume you met</button><a href="#/app/telema/settings">An app</a><a href="#/server/apps-01">A server</a>`
document.body.append(try52)
ACT.find52=q=>{ACT.palette();S.ui.pq=q;drawLayer();const e=$('#pal-input');e?.focus();e?.setSelectionRange(q.length,q.length)}
