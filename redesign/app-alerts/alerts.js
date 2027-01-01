// An app's own alerts: open now, ended in the last 90 days, and what keeps coming back (#2530).
// Sits on the app settings drawing. Sample data only.
const KIND60={memory:['cpu','Out of memory'],slow:['clock','Answered slowly'],crash:['refresh','Kept restarting'],down:['globe','Did not answer'],build:['badc','Deploy failed'],backup:['database','Backup failed'],cert:['lock','Certificate renewed late'],server:['server','Its server was out of reach']}
const WHO60='Krafty Ops on Telegram, and email'
/** One that ended: days and hours ago it began, how long it lasted, and its story. */
const was60=(app,part,kind,d,h,mins,tone,title,why,how,more={})=>({app,part,kind,at:Date.now()-d*DAY-h*HOUR,mins,tone,title,why,how,...more})
const PAST60=[
 was60('teme','web','down',0,6.2,12,'bad','temecms.com did not answer','The web part used all its memory and was started again. The worker was making 340 photo sizes at the same moment.','It answered again after the restart.',{told:true}),
 was60('teme','web','memory',0,6.3,14,'bad','Web ran out of memory','It reached its 768 MB limit while 340 photos were added.','The new copy has stayed under 400 MB since.',{told:true}),
 was60('teme','web','slow',0,7.1,46,'warn','Pages answered slowly','Half of the pages took over 2 seconds. It began as the photos were added.','Pages are back to 180 ms.'),
 was60('teme','web','memory',6,3,9,'bad','Web ran out of memory','It reached its 768 MB limit in the nightly import.','It started again by itself.',{told:true}),
 was60('teme','web','memory',13,3.1,11,'bad','Web ran out of memory','It reached its 768 MB limit in the nightly import.','It started again by itself.',{told:true}),
 was60('teme','','server',19,5,7,'bad','apps-01 was out of reach','The server’s network was down at the host. Every app on it was hit.','The server came back by itself.',{told:true}),
 was60('teme','web','memory',20,3,8,'bad','Web ran out of memory','It reached its 768 MB limit in the nightly import.','It started again by itself.',{told:true}),
 was60('teme','web','build',31,8,24,'warn','Deploy stopped at the release step','A database change took longer than 10 minutes.','The next deploy went live.'),
 was60('teme','','cert',44,2,60,'warn','Certificate for temecms.com renewed late','Let’s Encrypt asked to wait. The second try worked.','Renewed, valid for 90 days.'),
 was60('teme','web','slow',58,6,31,'warn','Pages answered slowly','No cause was found.','Pages went back to normal by themselves.'),
 was60('teme','','backup',71,10,1440,'warn','The night’s backup failed','The storage refused the upload: its key had ended.','The next night’s backup was fine.'),
 was60('telema','worker','memory',3,2,16,'bad','Worker ran out of memory','It reached its 512 MB limit while sorting keywords.','It started again by itself.',{told:true}),
 was60('telema','worker','memory',8,5,12,'bad','Worker ran out of memory','It reached its 512 MB limit while sorting keywords.','It started again by itself.',{told:true}),
 was60('telema','worker','memory',15,1,21,'bad','Worker ran out of memory','It reached its 512 MB limit while sorting keywords.','It started again by itself.',{told:true}),
 was60('telema','web','slow',17,4,35,'warn','Pages answered slowly','PostgreSQL was busy with a long report.','The report ended.'),
 was60('telema','worker','memory',24,3,10,'bad','Worker ran out of memory','It reached its 512 MB limit while sorting keywords.','It started again by itself.',{told:true}),
 was60('telema','web','build',39,7,18,'warn','Deploy stopped at Build','A package could not be downloaded.','The next deploy went live.'),
 was60('bingegy','search','slow',3,2,18,'warn','Search answered slowly','Meilisearch was making its index again.','The index was ready.'),
 was60('bingegy','web','crash',26,9,15,'bad','Web kept restarting','A wrong value in a variable stopped it at the start.','The value was put right.',{told:true})
].map((x,i)=>({...x,id:'a'+(101+i),end:x.at+x.mins*MIN})).filter(x=>appOf(x.app))
const f60={part:'all',kind:'all',day:'',more:false}
const long60=m=>m<60?m+' min':m<1440?Math.floor(m/60)+' h'+(m%60?' '+m%60+' min':''):plural(Math.round(m/1440),'day')
const day60=t=>dayKey82(t)
const at60=t=>Date.now()-t<6*DAY?when(t):date60(t)+', '+clock(t)
const date60=t=>new Date(t).toLocaleDateString('en-GB',{day:'numeric',month:'short'})
const partName60=(a,id)=>partOf(a,id)?.name||id
const open60=a=>curEnv(a)==='production'?openProblems().filter(p=>p.app===a.id):[]
const past60=a=>curEnv(a)==='production'?[...PAST60.filter(x=>x.app===a.id),...S.problems.filter(p=>p.app===a.id&&S.fixed[p.id]).map(p=>({id:p.id,app:a.id,part:p.part||'web',kind:p.kind,tone:p.tone,title:p.title,at:p.at,end:Date.now(),mins:Math.round((Date.now()-p.at)/MIN),why:p.cause.replace('{t}',clock(p.at)),how:'You applied the fix.',told:true}))].sort((x,y)=>y.at-x.at):[]
/** How often this part had this trouble in the 30 days up to then, this one counted. */
const nth60=x=>PAST60.filter(y=>y.app===x.app&&y.part===x.part&&y.kind===x.kind&&y.at<=x.at&&x.at-y.at<30*DAY).length+(x.open?1:0)
const ord60=n=>n+(n===1?'st':n===2?'nd':n===3?'rd':'th')
const times60=x=>{const n=nth60(x);return n>1?`<span class="again60">${ic('refresh','sm')}${ord60(n)} time in 30 days</span>`:''}

/** 1 when the same trouble is open now, else 0. */
const live60=(now,x)=>now.some(p=>(p.part||'web')===x.part&&p.kind===x.kind)?1:0

/* ---------- the page ---------- */
function strip60(a,list){
 const by={};for(const x of [...list,...open60(a)])(by[day60(x.at)]??=[]).push(x)
 return `<div class="strip60" role="group" aria-label="Alerts by day, last 90 days">${Array.from({length:90},(_,i)=>{
  const t=Date.now()-(89-i)*DAY,k=day60(t),l=by[k]||[],bad=l.some(x=>x.tone==='bad')
  return l.length?`<button class="${bad?'bad':'warn'}" style="--n:${Math.min(l.length,4)}" data-act="day60" data-a="${k}" aria-pressed="${f60.day===k}" aria-label="${date60(t)}, ${plural(l.length,'alert')}" data-tip="${date60(t)} · ${plural(l.length,'alert')}"></button>`:'<i></i>'}).join('')}</div>
  <div class="ends60"><span>${date60(Date.now()-89*DAY)}</span><span>Today</span></div>`
}
const row60=(a,x,who)=>`<button class="row60" data-act="see60" data-a="${x.id}"><span class="symbol8 ${x.tone}">${ic(KIND60[x.kind]?.[0]||'alert','sm')}</span>
 <span><b>${who?esc(a.name)+': ':''}${esc(x.title)}</b><small>${[x.part&&!x.title.startsWith(x.part)?esc(partName60(a,x.part)):'',`${at60(x.at)} to ${day60(x.at)===day60(x.end)?clock(x.end):at60(x.end)}`].filter(Boolean).join(' · ')}</small>${times60(x)}</span>
 <em>${long60(x.mins)}</em>${ic('right','sm')}</button>`
function page60(a){
 const now=open60(a),all=past60(a),list=all.filter(x=>(f60.part==='all'||x.part===f60.part)&&(f60.kind==='all'||x.kind===f60.kind)&&(!f60.day||day60(x.at)===f60.day))
 const parts=[...new Set(all.map(x=>x.part).filter(Boolean))],kinds=[...new Set(all.map(x=>x.kind))],month=all.filter(x=>Date.now()-x.at<30*DAY)
 const groups=Object.values(month.reduce((o,x)=>{(o[x.part+'|'+x.kind]??=[]).push(x);return o},{})).filter(g=>g.length>1).sort((p,q)=>q.length-p.length)
 const shown=f60.more?list:list.slice(0,7),on=f60.part!=='all'||f60.kind!=='all'||f60.day
 return `<header class="toolhead82"><div><h1>Alerts</h1>${envSwitch(a)}</div><div class="toolacts82"><a href="#/app/${a.id}" class="backtool82">${mark8(a)}${esc(a.name)}</a><a class="btn" href="#/app/${a.id}/settings">${ic('sliders','sm')}Who is told</a></div></header>
 <div class="tab-body toolbody82"><div class="pair8"><div class="dash8">
  <section class="panel8 cases8" aria-label="Open now"><header><h2>Open now ${amount8(now.length)}</h2></header>
   ${now.map(p=>`<article><div class="severity8">${alertLevelTag(p.id)}<time>${rel8(p.at)}</time></div>${alert8(p)}<p>${esc(p.cause.replace('{t}',clock(p.at)))}</p>${times60({...p,part:p.part||'web',open:true})}
    <footer>${button10('incident8','Review fix',p.id,'sm')}<button class="btn ghost ai sm" data-act="ask" data-a="${esc(p.ask)}">${ic('sparkle','sm')}Ask why</button></footer></article>`).join('')||
    `<div class="clear60">${ic('okc','ok-t')}<div><b>Nothing is wrong now.</b><p>${all.length?`The last one ended ${rel8(all[0].end)}: ${esc(all[0].title)}.`:`${esc(a.name)} has had no alerts in 90 days.`}</p></div></div>`}</section>
  <section class="panel8 past60" aria-label="What ended"><header><h2>Ended ${amount8(all.length)}</h2><span class="small muted">Last 90 days</span></header>
   ${all.length?`${strip60(a,all)}<div class="pick60">
    <select class="btn" aria-label="Part" data-ch="part60"><option value="all">Every part</option>${parts.map(p=>`<option value="${esc(p)}" ${f60.part===p?'selected':''}>${esc(partName60(a,p))}</option>`).join('')}</select>
    <select class="btn" aria-label="Kind" data-ch="kind60"><option value="all">Every kind</option>${kinds.map(k=>`<option value="${k}" ${f60.kind===k?'selected':''}>${KIND60[k][1]}</option>`).join('')}</select>
    ${f60.day?`<span class="chip60">${date60(Date.parse(f60.day+'T12:00'))}<button data-act="day60" data-a="${f60.day}" aria-label="Show every day">${ic('x','sm')}</button></span>`:''}${on?button10('all60','Show all','','ghost sm'):''}</div>
    <div class="list60">${shown.map(x=>row60(a,x)).join('')||'<p class="empty8">None like that in 90 days.</p>'}</div>
    ${list.length>shown.length?`<footer>${button10('more60',`Show ${list.length-shown.length} older`,'','sm')}</footer>`:''}`:`<p class="empty8">Nothing ended in the last 90 days.</p>`}</section>
 </div><aside class="dash8">
  <section class="panel8 again8"><header><h2>Keeps coming back</h2></header>${groups.map(g=>`<button class="row60" data-act="group60" data-a="${esc(g[0].part)}|${g[0].kind}"><span class="symbol8 ${g[0].tone}">${ic(KIND60[g[0].kind][0],'sm')}</span><span><b>${KIND60[g[0].kind][1]}</b><small>${esc(partName60(a,g[0].part))} · ${live60(now,g[0])?'open now':'last '+rel8(g[0].at)}</small></span><em>${g.length+live60(now,g[0])} times</em></button>`).join('')||'<p class="empty8">Nothing came back in 30 days.</p>'}
   ${groups.length?`<footer><button class="btn ghost ai sm" data-act="ask" data-a="Why does ${esc(a.name)} keep having this: ${KIND60[groups[0][0].kind][1]}, ${groups[0].length+live60(now,groups[0][0])} times in 30 days?">${ic('sparkle','sm')}Ask why it comes back</button></footer>`:''}</section>
  <section class="panel8 sum60"><header><h2>Last 30 days</h2></header><dl><div><dt>Alerts</dt><dd>${month.length+now.length}</dd></div><div><dt>Longest</dt><dd>${month.length?long60(Math.max(...month.map(x=>x.mins))):'None'}</dd></div><div><dt>Sent to you</dt><dd>${month.filter(x=>x.told).length+now.filter(p=>p.tone==='bad').length}</dd></div></dl></section>
 </aside></div></div>`
}
APP_TABS.splice(2,0,['alerts','Alerts']);tabIcons82.alerts='bell'
const view60=VIEWS.app
/** The link already opened, so drawing the page again does not open its panel again. */
let linked60=''
VIEWS.app=r=>{
 const a=appOf(r.id)
 if(!a||r.tab!=='alerts'){const h=view60(r);if(a&&(!r.tab||r.tab==='overview'))afterRender.push(()=>night60(a));return h}
 const box=makeBox10('div','',view60({...r,tab:'files',sub:''})),tabs=box.querySelector('.tabs')
 tabs?.querySelectorAll('a').forEach(x=>{const on=x.hash.split('/')[3]==='alerts';x.classList.toggle('on',on);on?x.setAttribute('aria-current','page'):x.removeAttribute('aria-current')})
 afterRender.length=0
 if(r.sub&&linked60!==location.hash)afterRender.push(()=>setTimeout(()=>{linked60=location.hash;see60(r.sub)},0))
 return (tabs?tabs.outerHTML:'')+page60(a)
}
const menu60=resource82
resource82=(item,isApp)=>{const h=menu60(item,isApp),n=isApp?open60(item).length:0;return n?h.replace(/(<a class="item82" href="#\/app\/[^"]*\/alerts"[^>]*>)([\s\S]*?)<\/a>/,(_,o,t)=>`${o}${t}<em class="count60">${n}</em></a>`):h}
addEventListener('hashchange',()=>{linked60='';if(!/\/alerts/.test(location.hash))Object.assign(f60,{part:'all',kind:'all',day:'',more:false})})
INPUT.part60=v=>{f60.part=v;f60.more=false;render()}
INPUT.kind60=v=>{f60.kind=v;f60.more=false;render()}
ACT.day60=k=>{f60.day=f60.day===k?'':k;f60.more=false;render()}
ACT.all60=()=>{Object.assign(f60,{part:'all',kind:'all',day:''});render()}
ACT.more60=()=>{f60.more=true;render()}
ACT.group60=k=>{[f60.part,f60.kind]=k.split('|');f60.day='';f60.more=true;render();$('.past60')?.scrollIntoView({block:'start',behavior:'smooth'})}

/* ---------- the story of one ---------- */
function see60(id){
 const open=openProblems().find(p=>p.id===id)
 if(open)return ACT.incident8(id)
 const a=S.apps.find(a=>past60(a).some(x=>x.id===id)),x=a&&past60(a).find(x=>x.id===id)
 if(!x)return
 const before=past60(a).filter(y=>y.id!==x.id&&y.part===x.part&&y.kind===x.kind),n=nth60(x)
 const steps=[[x.at,'It began',x.title+'.'],...(x.told?[[x.at+MIN,'You were told',WHO60+'.']]:[]),[x.end,'It ended',x.how]]
 openWork10(KIND60[x.kind]?.[0]||'alert',x.title,esc(a.name)+(x.part?' · '+esc(partName60(a,x.part)):''),`
  <div class="top60">${badge8('ok','Ended')}<b>Lasted ${long60(x.mins)}</b>${n>1?times60(x):''}</div>
  <h3>Why</h3><p>${esc(x.why)}</p>
  <h3>What happened</h3><ol class="steps60">${steps.map(([t,b,s])=>`<li><time>${clock(t)}</time><div><b>${b}</b><p>${esc(s)}</p></div></li>`).join('')}</ol><p class="small muted">${new Date(x.at).toLocaleDateString('en-GB',{weekday:'long',day:'numeric',month:'long',year:'numeric'})}</p>
  ${before.length?`<h3>The same before</h3><div class="list60 in60">${before.slice(0,5).map(y=>`<button class="row60" data-act="see60" data-a="${y.id}"><span><b>${at60(y.at)}</b></span><em>${long60(y.mins)}</em>${ic('right','sm')}</button>`).join('')}</div>`:''}`,
  `${x.part?button10('log60','Log from then',a.id+'|'+x.part,'primary','logs'):`<a class="btn primary" href="#/server/${envServer(a)}">${ic('server','sm')}Open the server</a>`}<button class="btn ai" data-act="ask60" data-a="${esc(`What caused this in ${a.name}: ${x.title}, ${at60(x.at)}?`)}">${ic('sparkle','sm')}Ask AI</button>${close10('Close')}`)
}
ACT.see60=see60
ACT.log60=k=>{const [id,part]=k.split('|');work10.close();if(typeof s47!=='undefined')s47.part[id]=part;go('app/'+id+'/logs')}
ACT.ask60=q=>{work10.close();ACT.ask(q)}

/* ---------- Overview: what ended stays in What happened, and last night is said once ---------- */
function night60(a){
 if(open60(a).length)return
 const l=past60(a).filter(x=>Date.now()-x.end<DAY),at=$('#page .tab-body')||$('#page')
 if(!l.length||$('.night60'))return
 const e=document.createElement('a');e.className='night60';e.href='#/app/'+a.id+'/alerts'
 e.innerHTML=`${ic('okc','ok-t')}<span><b>All is well now.</b> ${plural(l.length,'alert')} ended in the last 24 hours.</span><span class="jump8">See them ${ic('arrow','sm')}</span>`
 const head=$('#page .app-head, #page .apphead8, #page header');head?head.after(e):at.prepend(e)
}
const activity60=activity8
activity8=app=>{
 if(!app)return activity60(app)
 const rows=[...depsOf(app.id).slice(0,5).map(d=>({at:d.at,href:'#/deploy/'+d.id,tone:d.status==='failed'?'bad':d.status==='running'?'live':'ok',icon:d.status==='failed'?'badc':'rocket',t:d.msg,m:(d.by==='you'?'You':'GitHub')+' · '+d.commit})),
  ...open60(app).map(p=>({at:p.at,act:p.id,tone:p.tone,icon:'alert',t:p.title,m:'Still open'})),
  ...past60(app).slice(0,4).map(x=>({at:x.at,act:x.id,tone:x.tone,icon:KIND60[x.kind]?.[0]||'alert',t:x.title,m:'Ended after '+long60(x.mins)}))].sort((p,q)=>q.at-p.at).slice(0,7)
 return `<section class="panel8 timeline8"><header><h2>What happened</h2><span class="links60">${jump8('app/'+app.id+'/alerts','Alerts')}${jump8('app/'+app.id+'/deployments','Deploys')}</span></header>
  <ol>${rows.map(e=>{const i=`<span class="symbol8 ${e.tone}">${ic(e.icon,'sm')}</span><span><b>${esc(e.act?e.t:e.t[0].toUpperCase()+e.t.slice(1))}</b><small>${esc(e.m)}</small></span><time>${rel8(e.at)}</time>`;return `<li>${e.act?`<a href="#/app/${app.id}/alerts/${e.act}">${i}</a>`:`<a href="${e.href}">${i}</a>`}</li>`}).join('')||'<li class="empty8">Nothing yet.</li>'}</ol></section>`
}

/* ---------- the workspace's Alerts: one app, and 90 days ---------- */
const all60={app:'all',more:false},alerts60=VIEWS.alerts
INPUT.app60=v=>{all60.app=v;all60.more=false;render()}
ACT.moreAll60=()=>{all60.more=true;render()}
VIEWS.alerts=()=>{
 const box=makeBox10('div','',alerts60()),mine=all60.app,ended=W.alertFilter==='resolved'
 const opens=openProblems().filter(p=>mine==='all'||p.app===mine),past=S.apps.flatMap(a=>past60(a).map(x=>({a,x}))).filter(e=>mine==='all'||e.a.id===mine).sort((p,q)=>q.x.at-p.x.at)
 const panel=box.querySelector('.cases8'),head=panel.querySelector('header')
 const b=head.querySelectorAll('.switch8 button');b[0].textContent='Open · '+opens.length;b[1].textContent='Resolved · '+past.length
 const pick=document.createElement('select');pick.className='btn app60';pick.dataset.ch='app60';pick.setAttribute('aria-label','App')
 pick.innerHTML=`<option value="all">Every app</option>${S.apps.map(a=>`<option value="${a.id}" ${a.id===mine?'selected':''}>${esc(a.name)}</option>`).join('')}`
 head.querySelector('.switch8').after(pick)
 if(ended){
  const shown=all60.more?past:past.slice(0,9)
  ;[...panel.children].slice(1).forEach(e=>e.remove())
  panel.insertAdjacentHTML('beforeend',`<p class="note60">What ended in the last 90 days.</p><div class="list60">${shown.map(({a,x})=>row60(a,x,mine==='all')).join('')||'<p class="empty8">Nothing ended in the last 90 days.</p>'}</div>${past.length>shown.length?`<footer>${button10('moreAll60',`Show ${past.length-shown.length} older`,'','sm')}</footer>`:''}`)
 }else{
  ;[...panel.querySelectorAll('article')].forEach(e=>{const id=e.querySelector('[data-act=incident8]')?.dataset.a;if(!opens.some(p=>p.id===id))e.remove()})
  if(!opens.length&&!panel.querySelector('.empty8'))panel.insertAdjacentHTML('beforeend',`<p class="empty8">${ic('okc','ok-t')} All clear.</p>`)
 }
 return box.innerHTML
}

/* ---------- ways to try it ---------- */
const try60=document.createElement('aside');try60.className='try60'
try60.innerHTML=`<b>Try the drawing</b><a href="#/app/teme/alerts">It recovered by itself</a><a href="#/app/teme">Its Overview</a><a href="#/app/telema/alerts">One is open</a><a href="#/app/kuma/alerts">No alerts</a><a href="#/app/teme/alerts/a102">From an email</a><button data-act="ws60">All apps</button>`
document.body.append(try60)
ACT.ws60=()=>{go('alerts');setTimeout(()=>{W.alertFilter='resolved';render()},60)}
