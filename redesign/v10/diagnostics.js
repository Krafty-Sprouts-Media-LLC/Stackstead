// Correlate the sample timeline, response metrics and log stream in one app view.
const searches81=read81('filters',{})
const filters81={}
const filter81=id=>filters81[id]??={query:'',level:'all',part:'all',time:null,paused:null}
const historical81=a=>{
  const entries=depsOf(a.id).map(d=>({t:d.at,part:'deploy',lvl:d.status==='failed'?'error':'info',text:d.commit+' · '+d.msg,deploy:d.id}))
  if(a.id==='telema'){
    for(const minutes of [41,29,18]){
      const t=T0-minutes*MIN
      entries.push({t:t-4000,part:'worker',lvl:'warn',text:'Memory pressure · 506 MB of 512 MB while clustering keywords'},
        {t,part:'worker',lvl:'error',text:'Worker stopped · memory limit reached (512 MB)',issue:'p-oom'},
        {t:t+4000,part:'worker',lvl:'info',text:'Worker restarted · resuming queued jobs'})
    }
  }
  return entries
}
function all81(a){
  const state=filter81(a.id)
  return [...historical81(a),...(state.paused||S.logs[a.id]||[])].filter(l=>l.t>=T0-periods8[W.range]).sort((x,y)=>y.t-x.t)
}
function filtered81(a){
  const f=filter81(a.id)
  return all81(a).filter(l=>(!f.time||Math.abs(l.t-f.time)<=5*MIN)&&(f.part==='all'||f.part===l.part)&&(f.level==='all'||f.level===l.lvl)&&l.text.toLowerCase().includes(f.query.trim().toLowerCase()))
}
function time81(t){
  return (T0-t>=DAY?new Date(t).toLocaleDateString('en-GB',{day:'numeric',month:'short'})+' ':'')+clock(t)+':'+String(new Date(t).getSeconds()).padStart(2,'0')
}
function events81(a){
  const events=historical81(a).filter(l=>(l.issue||l.deploy)&&l.t>=T0-periods8[W.range]).sort((x,y)=>y.t-x.t)
  return `<section class="panel8 incident81"><header><h2>Timeline</h2><span class="small muted">Last ${W.range}</span></header>
    <div>${events.slice(0,6).map(e=>`<button class="${filter81(a.id).time===e.t?'chosen81':''}" data-act="focus81" data-a="${e.t}">
      <span class="symbol8 ${e.lvl==='error'?'bad':'ok'}">${ic(e.issue?'cpu':'rocket','sm')}</span>
      <span><b>${e.issue?'Worker stopped':esc(e.text)}</b><small>${when(e.t)} · ${e.issue?'Memory limit':'Deployment'}</small></span>${ic('right','sm')}</button>`).join('')||'<p class="empty8">No deployments or incidents in this period.</p>'}</div>
    <footer>${jump8('app/'+a.id+'/deployments','Deployment history')}</footer></section>`
}
ACT.partLogs81=pid=>{filters81[R.id]={query:'',part:pid,level:'all',time:null,paused:null}}
ACT.logPartGo=ACT.partLogs81
ACT.investigate81=id=>{
  const p=S.problems.find(p=>p.id===id)
  if(p.kind==='disk')return go('server/'+p.server)
  if(p.kind==='build'){
    const d=depsOf(p.app).find(d=>d.status==='failed')
    stages81[d.id]=Math.max(0,STEP_NAMES.indexOf(d.failedAt||'Build'))
    return go('deploy/'+d.id)
  }
  W.range='1h'
  filters81[p.app]={query:'',level:'all',part:p.part,time:p.at,paused:null}
  if(R.name==='app'&&R.id===p.app&&R.tab==='metrics'){render();$('.logs81').scrollIntoView({block:'nearest'})}
  else go('app/'+p.app+'/metrics')
}
ACT.focus81=v=>{
  const f=filter81(R.id)
  if(Number(v))Object.assign(f,{time:Number(v),level:'all',query:'',part:'all'})
  else f.time=null
  render()
  $('.logs81')?.scrollIntoView({block:'nearest'})
}
ACT.save81=()=>{
  const f=filter81(R.id)
  const record={query:f.query,level:f.level,part:f.part}
  const list=searches81[R.id]||[]
  searches81[R.id]=[record,...list.filter(r=>JSON.stringify(r)!==JSON.stringify(record))].slice(0,5)
  save81('filters',searches81)
  render()
}
ACT.recall81=i=>{Object.assign(filter81(R.id),searches81[R.id][i],{time:null});render()}
ACT.forget81=i=>{searches81[R.id].splice(+i,1);save81('filters',searches81);render()}
ACT.pause81=()=>{const f=filter81(R.id);f.paused=f.paused?null:[...S.logs[R.id]];render()}
ACT.clear81=()=>{delete filters81[R.id];render()}
for(const key of ['query','level','part'])INPUT[key+'81']=v=>{filter81(R.id)[key]=v;render()}
ACT.inspect81=v=>{
  const a=appOf(R.id)
  const lines=all81(a).filter(l=>l.part===v.split('|')[1])
  const index=lines.findIndex(l=>l.t===Number(v.split('|')[0]))
  const l=lines[index]
  if(!l)return
  show8('Log context',`<section class="context81"><h3>${esc(partOf(a,l.part)?.name||'Deployment')}</h3>
    ${lines.slice(Math.max(0,index-2),index+3).reverse().map(x=>`<p class="${x===l?'chosen81':''}"><time>${time81(x.t)}</time>${esc(x.text)}</p>`).join('')}
    <footer>${l.deploy?jump8('deploy/'+l.deploy,'View deployment'):''}
    ${l.issue&&!S.fixed[l.issue]?`<button class="btn primary sm" data-act="incident8" data-a="${l.issue}">Review fix</button>`:''}
    <button class="btn sm ai" data-act="ask" data-a="${esc(l.issue?'Why does the Telema worker keep running out of memory?':'Explain this log entry for '+a.name+': '+l.text)}">${ic('sparkle','sm')}Ask why</button></footer></section>`)
}
BIND.lines81=id=>{
  const a=appOf(id)
  return filtered81(a).map(l=>`<button class="log81 ${l.lvl}81" data-act="inspect81" data-a="${l.t}|${esc(l.part)}"><time>${time81(l.t)}</time><b>${esc(partOf(a,l.part)?.name||'Deployment')}</b><em>${esc(l.lvl)}</em><code>${esc(l.text)}</code>${ic('right','sm')}</button>`).join('')||'<p>No matching lines. Clear the filters or choose another time.</p>'
}
BIND.lineCount81=id=>String(filtered81(appOf(id)).length)
function logs81(a){
  const f=filter81(a.id)
  const choices=(key,label,options)=>`<select class="input" data-ch="${key}81" aria-label="${label}">${options.map(([value,name])=>`<option value="${esc(value)}" ${f[key]===value?'selected':''}>${esc(name)}</option>`).join('')}</select>`
  return `<section class="panel8 logs81"><header><h2>Logs ${amount8(live('lineCount81',a.id))}</h2><div class="actions81">
   <button class="btn sm" data-act="pause81">${ic(f.paused?'play':'pause','sm')}${f.paused?'Resume':'Pause'}</button>
   <button class="tool8" data-act="export81" aria-label="Download filtered log">${ic('download')}</button></div></header>
   <div class="filters81"><input class="input" type="search" id="find81" data-in="query81" value="${esc(f.query)}" placeholder="Search logs" aria-label="Search logs">
    ${choices('part','Part',[['all','All parts'],['deploy','Deployments'],...a.parts.filter(p=>!p.external).map(p=>[p.id,p.name])])}
    ${choices('level','Log level',[['all','All levels'],['error','Errors'],['warn','Warnings'],['info','Info']])}
    <button class="btn sm" data-act="save81">${ic('star','sm')}Save search</button><button data-act="clear81" class="link">Clear</button>
    </div>
   ${f.time?`<div class="window81">${when(f.time)} · 5 minutes either side <button class="link" data-act="focus81" data-a="0">Full range</button></div>`:''}
   ${(searches81[a.id]||[]).length?`<div class="saved81">${searches81[a.id].map((s,i)=>`<span><button data-act="recall81" data-a="${i}">${ic('star','sm')} ${esc([s.query,s.part==='all'?'':s.part,s.level==='all'?'':s.level].filter(Boolean).join(' · ')||'All lines')}</button><button aria-label="Remove saved search" data-act="forget81" data-a="${i}">${ic('x','sm')}</button></span>`).join('')}</div>`:''}
   <div class="stream81" data-b="lines81:${a.id}">${BIND.lines81(a.id)}</div></section>`
}
function chartEvents81(a){
  const series=historical81(a).filter(x=>x.deploy||x.issue)
  const events=series.filter(x=>x.t>=T0-periods8[W.range])
  return events.map(x=>`<i class="markTime81 ${x.lvl==='error'?'bad81':''}" style="left:${clamp(100*(1-(T0-x.t)/periods8[W.range]),0,100)}%" data-tip="${esc(when(x.t)+' · '+x.text)}"></i>`).join('')
}
function diagnostics81(a,logsFirst){
  const chart=performance8(a).replace('<div class="cursor8"',chartEvents81(a)+'<div class="cursor8"')
    .replace(/<a href="[^"]+">All metrics.*?<\/a>/,`<button class="help8" data-act="ask" data-a="How is ${esc(a.name)} performing over ${W.range}?">${ic('sparkle','sm')} Ask AI</button>`)
  const top=`<div class="pair8">${chart}${events81(a)}</div>`
  return `<div class="dash8 diagnostics81">${logsFirst?logs81(a)+top:top+logs81(a)}
   <section class="panel8 usage81"><header><h2>Resource use by part</h2>${jump8('app/'+a.id,'Architecture')}</header>
    ${a.parts.filter(p=>!p.external).map(p=>`<article><b>${partMark82(p,a)} ${esc(p.name)}</b><div><small>CPU</small>${live('pcpu',a.id+'|'+p.id)}</div><div><small>Memory</small>${live('pmem',a.id+'|'+p.id)}</div><div><small>Restarts</small>${p.restarts}</div><button class="link" data-act="partFilter81" data-a="${p.id}">Logs</button></article>`).join('')}</section></div>`
}
ACT.partFilter81=id=>{ACT.partLogs81(id);render();$('.logs81').scrollIntoView({block:'start'})}
tabMetrics7=a=>diagnostics81(a,false)
tabLogs7=a=>diagnostics81(a,true)
const changeRange81=ACT.range8
ACT.range8=(v,b)=>{if(R.name==='app')filter81(R.id).time=null;changeRange81(v,b)}
function selectPoint81(e){
  const plot=e.target.closest('.diagnostics81 .plot8')
  if(!plot)return
  const time=plots8.get('current').time(Number(plot.ariaValueNow))
  ACT.focus81(time)
}
document.addEventListener('click',selectPoint81)
document.addEventListener('keydown',e=>{if(e.key==='Enter')selectPoint81(e)})
