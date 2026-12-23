// Read-only database workspace. Only generated fixtures can reach the grid or query evaluator.
ICONS.gridDb10='<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M3 9h18M3 14.5h18M9 9v11"/>'
ICONS.sortDb10='<path d="m6 9 6-6 6 6m0 6-6 6-6-6"/>'
ICONS.colsDb10='<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M9 4v16m6-16v16"/>'
function canBrowse10(p){
 return p?.kind==='db'&&!p.external&&(p.engine10==='postgres'||(!p.engine10&&/postgres/i.test(p.name+' '+p.tech)))
}
function dbFixtures10(a,p,env){
 const tables=[]
 const date=i=>new Date(Date.UTC(2026,11,22-i,9,17)).toISOString().slice(0,10)
 const members=['Ada Okafor','Elijah Moss','Mina Cole','Tari James','Lara King','David Gray']
 const articles=['A guide to coastal birds','What makes a city walkable?','The quiet hours of a rainforest','Inside the night garden','A beginner’s guide to maps','How stars get their names']
 const teams=['Search refresh','Content desk','Mobile launch','Help centre','Design system','Onboarding']
 const stage=['in_progress','done','open','done','open']
 function table(name,fields,n,make){
  const cols=['id',...fields.split(' ')]
  const rows=Array.from({length:env==='production'?n:Math.ceil(n/3)},(_,i)=>[1001+i,...make(i)])
  const bytes=Math.ceil(JSON.stringify(rows).length/1024)
  tables.push({name,cols,rows,size:(Math.max(1,Math.ceil(bytes/8))*8+8)+' KB'})
 }
 if(p.engine10||!p.managed)return []
 if(a.id==='teme'&&p.id==='pg2'||a.id==='countlytics'){
  table('page_views','path referrer device viewed_on',48,i=>['/articles/'+(i%6+1),['Direct','Search','Social'][i%3],i%2?'Mobile':'Desktop',date(i%12)])
  table('daily_totals','day views',12,i=>[date(i),4])
  return tables
 }
 if(a.id==='telema'){
  const verbs=['Review','Publish','Check','Update','Schedule','Prepare']
  const items=['landing page copy','keyword report','editorial calendar','weekly digest','project brief','release notes']
  table('tasks','title status assignee project_id due_date',36,i=>[verbs[i%6]+' '+items[Math.floor(i/6)],stage[i%5],i%7===6?null:members[(i*5)%6],1001+i%6,date(i-5)])
  table('keywords','phrase project_id position checked_on',18,i=>[['search intent','editorial tools','topic clusters','article ideas','writing tips','site audit'][i%6],1001+i%6,(i*7)%31+1,date(i)])
  table('projects','name owner created_on',6,i=>[teams[i],members[i],date(70+i*2)])
  table('labels','name colour',5,i=>[['Editorial','Research','Design','Urgent','Review'][i],['violet','indigo','green','red','amber'][i]])
 }else if(a.id==='bingegy'){
  table('watch_history','title episode member watched_on',32,i=>[['The Crossing','North Point','Harbour Road','The Last Train'][i%4],i%8+1,members[i%6],date(i)])
  table('watchlists','name owner created_on',4,i=>[['Weekend','Documentaries','Family','Rewatch'][i],members[i],date(i+29)])
 }else{
  table('posts','title status author published_on',18,i=>[articles[i%6]+(i>5?' · Part '+(1+Math.floor(i/6)):''),i%4?'published':'draft',members[i%6],i%4?date(i):null])
  table('categories','name created_on',4,i=>[['Nature','Science','Travel','Guides'][i],date(60+i)])
 }
 table('members','name role joined_on',6,i=>[members[i],i===0?'Owner':i<3?'Editor':'Writer',date(95+i)])
 table('invitations','member_id invited_on accepted_on',4,i=>[1001+i,date(12+i),i%2?null:date(i+10)])
 table('imports','name status created_on',0,()=>[])
 return tables.sort((x,y)=>parseInt(y.size)-parseInt(x.size)||y.rows.length-x.rows.length)
}
let db10
const dbType10=c=>c==='id'||c.endsWith('_id')||['position','episode','views','count'].includes(c)?'integer':/(_on|_date|^day)$/.test(c)?'date':'text'
const dbDefaultSql10=t=>'SELECT * FROM '+t.name+' LIMIT 10;'
function chooseTable10(t){
 Object.assign(db10,{t,mode:'rows',page:0,q:'',by:'',sort:'',dir:1,sql:dbDefaultSql10(t),result:null,error:''})
}
const dbSelect10=(id,action,label,items,value)=>`<select class="input" id="${id}" aria-label="${label}" data-ch="${action}">${items.map(([k,v])=>`<option value="${esc(k)}" ${value===k?'selected':''}>${esc(v)}</option>`).join('')}</select>`
const dbFind10=(id,ph,value)=>`<label class="dbSearch10">${ic('search','sm')}<input id="${id}" type="search" data-in="${id}" value="${esc(value)}" placeholder="${ph}" aria-label="${ph}" class="input" autocomplete="off"></label>`
function databaseView10(a,r){
 const options=a.parts.filter(canBrowse10)
 const p=r.sub?options.find(x=>x.id===r.sub):options[0]
 if(!p)return `<div class="surface10 dbEmpty10"><h2>Choose a PostgreSQL database</h2><p>${options.length?'This part has no table browser. Open another database.':'Add PostgreSQL to browse tables in this app.'}</p><a class="btn" href="#/app/${a.id}/${options.length?'database':'settings/parts'}">${options.length?'Open database':'Manage parts'}</a></div>`
 const env=curEnv(a)
 if(db10?.p!==p||db10.env!==env||db10.a!==a){
  db10={p,env,a,tables:dbFixtures10(a,p,env),filter:'',limit:10}
  if(db10.tables.length)chooseTable10(db10.tables[0])
 }
 const d=db10
 const source=x=>x.name+(options.length>1?' · '+(x.tech.split(', ')[1]||x.id):'')
 return `<div class="db10">
 <div class="dbHeader10"><div>${partMark82(p,a)}${options.length>1?dbSelect10('dbSource10','dbSource10','Database',options.map(x=>[x.id,source(x)]),p.id):`<strong>${esc(p.name)}</strong>`}
 <span class="dbSchema10">${esc(a.id)} / public</span></div>
 <div><span class="dbRead10">${ic('lock','sm')}Read only</span><span>Sample data</span>${p.managed?`<a class="btn sm" href="#/app/${a.id}/settings/${p.id}:engine">${ic('gear','sm')}Database settings</a>`:''}</div></div>
 ${!d.t?`<div class="dbEmpty10 surface10">${ic('database','lg')}<h2>No sample tables</h2><p>This preview has no rows for ${esc(p.name)}. Open Telema to explore a populated database.</p><a class="btn" href="#/app/telema/database/pg">Open Telema</a></div>`:
 `<div class="dbSurface10">
 <aside class="dbSide10"><h2>Tables ${amount8(d.tables.length)}</h2>${dbFind10('dbTables10','Find a table',d.filter)}
 <div id="dbList10">${dbList10()}</div></aside>
 ${dbSelect10('dbMobile10','dbMobile10','Table',d.tables.map(x=>[x.name,x.name+' · '+plural(x.rows.length,'row')]),d.t.name)}
 <section class="dbBody10">${dbBody10()}</section></div>`}</div>`
}
function dbList10(){
 const d=db10
 return d.tables.filter(x=>x.name.includes(d.filter.trim().toLowerCase())).map(x=>`<button data-act="dbTable10" data-a="${x.name}" aria-pressed="${d.t===x}" title="${x.size}">${ic('gridDb10','sm')}${x.name}<small>${x.rows.length}</small></button>`).join('')||`<p>No matching tables.</p>${button10('dbAll10','Clear search','','sm')}`
}
function dbBody10(){
 const {t,mode,q,by,sql,error}=db10
 return `<div class="dbTop10"><div><h2>${esc(t.name)}</h2><small>${plural(t.rows.length,'row')} · ${t.cols.length} columns · ${t.size}</small></div>
 <div class="switch8">${[['rows','Rows','gridDb10'],['structure','Structure','colsDb10'],['sql','SQL','terminal']].map(([k,v,i])=>`<button data-act="dbMode10" data-a="${k}" aria-pressed="${mode===k}">${ic(i,'sm')}${v}</button>`).join('')}</div></div>
 ${mode==='structure'?dbStructure10(t):mode==='sql'?`<div class="dbQuery10">
 <label for="dbSql10">Ask in SQL</label><textarea id="dbSql10" data-in="dbSql10" spellcheck="false" class="input mono">${esc(sql)}</textarea>
 <div>${button10('dbExample10','Example query','','sm')}${primary10('dbRun10','Run query','','play')}</div>
 <small>Sample rows only. Use SELECT, WHERE with =, LIMIT or COUNT(*) with GROUP BY.</small>
 ${error?`<p role="alert">${esc(error)}</p>`:''}</div>`:
 `<div class="dbBar10">${dbFind10('dbFind10','Search rows',q)}${dbSelect10('dbBy10','dbBy10','Search column',[['','All columns'],...t.cols.map(c=>[c,c])],by)}</div>`}
 <div id="dbResults10">${dbResults10()}</div>`
}
function dbStructure10(t){
 return `<div class="dbScroll10"><table class="dbGrid10"><thead><tr><th>Column</th><th>Type</th><th>Key</th><th>Nulls in sample</th></tr></thead><tbody>${t.cols.map((c,i)=>`<tr><td><code>${c}</code></td><td>${dbType10(c)}</td><td>${!i?'Primary key':c.endsWith('_id')?'Foreign key':'None'}</td><td>${t.rows.filter(row=>row[i]===null).length}</td></tr>`).join('')}</tbody></table></div>`
}
function dbValue10(c,v){
 if(v===null)return '<em class="dbNull10">NULL</em>'
 if(c==='status')return badge8(['done','published'].includes(v)?'ok':v==='in_progress'?'live':'mute',v)
 if(c==='id'||c.endsWith('_id'))return `<code>${esc(v)}</code>`
 return esc(v)
}
function dbResults10(){
 const d=db10,t=d.mode==='sql'?d.result:d.t
 if(!t||d.mode==='structure')return ''
 const query=d.mode==='rows'?d.q.toLowerCase().trim():''
 const list=t.rows.filter(row=>!query||row.some((v,i)=>(!d.by||t.cols[i]===d.by)&&String(v).toLowerCase().includes(query)))
 const col=t.cols.indexOf(d.sort)
 if(col>=0)list.sort((x,y)=>d.dir*String(x[col]).localeCompare(String(y[col]),'en',{numeric:true}))
 const offset=d.page*d.limit
 d.visible=list.slice(offset,offset+d.limit)
 if(!list.length)return `<div class="dbEmpty10">${ic('gridDb10','lg')}<h2>${query?'No matching rows':t.rows.length?'No results':'No rows'}</h2>
 <p>${query?'Clear the search or try another column.':d.mode==='sql'?'Try a different value in the query.':'This table is empty. You can still inspect its columns.'}</p>${query?button10('dbReset10','Clear search','','sm'):''}</div>`
 return `<div class="dbScroll10" tabindex="0" role="region" aria-label="${esc(t.name)} rows">
 <table class="dbGrid10"><thead><tr>${t.cols.map((c,i)=>`<th scope="col" aria-sort="${col!==i?'none':d.dir===1?'ascending':'descending'}"><button data-act="dbSort10" data-a="${c}">${c==='id'?ic('key','sm'):''}${esc(c)} ${col===i?(d.dir===1?'↑':'↓'):ic('sortDb10','sm')}</button></th>`).join('')}</tr></thead>
 <tbody>${d.visible.map((row,i)=>`<tr>${row.map((v,j)=>`<td>${j?dbValue10(t.cols[j],v):`<button data-act="dbRow10" data-a="${i}" aria-label="Inspect row ${i+offset+1}">${ic('right','sm')}${dbValue10(t.cols[j],v)}</button>`}</td>`).join('')}</tr>`).join('')}</tbody></table></div>
 <div class="dbFoot10"><span role="status">${offset+1}–${offset+d.visible.length} of ${plural(list.length,'row')}</span>
 <div>${dbSelect10('dbLimit10','dbLimit10','Page size',[10,25,50].map(n=>[n,n+' rows']),d.limit)}
 ${[['prev','Previous','left',!offset],['next','Next','right',offset+d.limit>=list.length]].map(([key,label,icon,off])=>`<button class="btn icon sm" aria-label="${label} page" data-act="dbPage10" data-a="${key}" ${off?'disabled':''}>${ic(icon,'sm')}</button>`).join('')}</div></div>`
}
function dbPaint10(reset=true){
 if(reset)db10.page=0
 $('#dbResults10').innerHTML=dbResults10()
}
INPUT.dbTables10=v=>{db10.filter=v;$('#dbList10').innerHTML=dbList10()}
ACT.dbAll10=()=>{$('#dbTables10').value='';INPUT.dbTables10('');$('#dbTables10').focus()}
INPUT.dbSource10=v=>go('app/'+db10.a.id+'/database/'+v)
INPUT.dbMobile10=ACT.dbTable10=v=>{
 chooseTable10(db10.tables.find(x=>x.name===v))
 db10.filter='';render()
 $('.dbSide10 [aria-pressed=true]')?.focus({preventScroll:true})
}
INPUT.dbFind10=v=>{db10.q=v;dbPaint10()}
INPUT.dbBy10=v=>{db10.by=v;dbPaint10()}
INPUT.dbLimit10=v=>{db10.limit=+v;dbPaint10();$('#dbLimit10')?.focus({preventScroll:true})}
ACT.dbReset10=()=>{$('#dbFind10').value='';INPUT.dbFind10('');$('#dbFind10').focus()}
ACT.dbMode10=v=>{
 Object.assign(db10,{mode:v,sort:'',page:0})
 $('.dbBody10').innerHTML=dbBody10()
 $('.dbTop10 [aria-pressed=true]').focus({preventScroll:true})
}
ACT.dbPage10=v=>{
 db10.page+=v==='next'?1:-1
 dbPaint10(false)
 const next=$('.dbFoot10 [data-a="'+v+'"]:enabled')||$('.dbFoot10 button:enabled')
 next?.focus({preventScroll:true})
}
ACT.dbSort10=(c,b)=>{
 const left=b.closest('.dbScroll10').scrollLeft
 db10.dir=db10.sort===c?-db10.dir:1;db10.sort=c
 dbPaint10()
 $('.dbScroll10').scrollLeft=left
 $('.dbGrid10 [data-a="'+c+'"]')?.focus({preventScroll:true})
}
ACT.dbRow10=k=>{
 const d=db10,t=d.mode==='sql'?d.result:d.t,row=d.visible[+k]
 if(!row)return
 const detail=t.cols.map((c,i)=>`<div><dt><strong>${esc(c)}</strong><small>${dbType10(c)}</small></dt><dd>${dbValue10(c,row[i])}</dd></div>`).join('')
 openWork10('gridDb10',t.name+' · '+(t.cols[0]==='id'?'#'+row[0]:'Row '+(+k+1+d.page*d.limit)),esc(d.a.name)+' / '+esc(d.env)+' · Read only',
 `<dl class="dbDetails10">${detail}</dl>`+snippet10('Row as JSON',JSON.stringify(Object.fromEntries(t.cols.map((c,i)=>[c,row[i]])),null,2)),close10('Close'))
}
document.addEventListener('click',e=>{
 const row=e.target.closest('#dbResults10 tbody tr')
 if(row&&!e.target.closest('button')&&!getSelection().toString())row.querySelector('[data-act=dbRow10]')?.click()
})
// Evaluate a small grammar directly over sample arrays. Never execute a supplied statement.
function dbAsk10(sql){
 const m=sql.trim().match(/^select\s+(\*|(?:\w+\s*,\s*)*(?:\w+|count\(\*\)))\s+from\s+(?:public\.)?(\w+)(?:\s+where\s+(\w+)\s*=\s*('[^']*'|\d+))?(?:\s+group\s+by\s+(\w+))?(?:\s+limit\s+(\d+))?\s*;?$/i)
 if(!m)throw Error('Only sample SELECT queries are supported. Try the example query. No data changed.')
 const t=db10.tables.find(x=>x.name===m[2].toLowerCase())
 if(!t)throw Error('Unknown table. Choose a table from the list.')
 let rows=t.rows
 const index=c=>{
  const i=t.cols.indexOf(c.toLowerCase())
  if(i<0)throw Error('Unknown column. Check the names under Structure.')
  return i
 }
 if(m[3]){
  const i=index(m[3]),value=m[4].replace(/^'|'$/g,'')
  rows=rows.filter(r=>r[i]!==null&&String(r[i])===value)
 }
 const cols=m[1]==='*'?[...t.cols]:m[1].toLowerCase().split(/\s*,\s*/)
 if(cols.includes('count(*)')){
  if(cols.length===1&&!m[5])rows=[[rows.length]]
  else{
   if(cols.length!==2||cols[0]!==m[5]?.toLowerCase())throw Error('Group by the selected column to count each value.')
   const counts=new Map(),i=index(cols[0])
   for(const row of rows)counts.set(row[i],(counts.get(row[i])||0)+1)
   rows=[...counts]
  }
  cols[cols.length-1]='count'
 }else{
  if(m[5]||new Set(cols).size!==cols.length)throw Error('Choose distinct columns, or use COUNT(*) with GROUP BY.')
  const positions=cols.map(index)
  rows=rows.map(row=>positions.map(i=>row[i]))
 }
 return {name:t.name,cols,rows:rows.slice(0,Math.min(1000,Number(m[6]??1000)))}
}
INPUT.dbSql10=v=>{
 db10.sql=v;db10.result=null;db10.error=''
 $('#dbResults10').replaceChildren()
 $('.dbQuery10 [role=alert]')?.remove()
}
ACT.dbExample10=()=>{
 const t=db10.t
 const c=t.cols.includes('status')?'status':t.cols[1]
 INPUT.dbSql10('SELECT '+c+', count(*) FROM '+t.name+' GROUP BY '+c+';')
 $('#dbSql10').value=db10.sql;$('#dbSql10').focus()
}
ACT.dbRun10=()=>{
 const d=db10
 d.error='';d.result=null;d.sort='';d.page=0
 try{d.result=dbAsk10(d.sql)}catch(e){d.error=e.message}
 $('.dbBody10').innerHTML=dbBody10()
 $('[data-act=dbRun10]').focus({preventScroll:true})
}
window.addEventListener('hashchange',()=>{if(route().tab!=='database')db10=null})
