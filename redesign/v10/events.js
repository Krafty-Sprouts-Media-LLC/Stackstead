// Incident triage and a searchable history share the same demo activity records.
ACT.alertFilter8=(filter,button)=>redraw8('alertFilter',filter,button)
window.addEventListener('hashchange',()=>{
  if(R.name!=='alerts') W.alertFilter='open'
  if(R.name!=='activity'){W.search='';W.actor='';W.date82=''}
})
VIEWS.alerts=()=>{
  const open=openProblems(),resolved=[
    ...S.problems.filter(p=>S.fixed[p.id]).map(p=>({id:p.id,title:p.title,how:S.fixed[p.id].text||(p.kind==='build'?'A later deployment passed its checks.':'The alert cleared.')})),
    ...S.alertsDone
  ]
  const filter=W.alertFilter||'open'
  const rules=[
    ['App unavailable','After three failed checks, one minute apart'],
    ['Deployment failed','Immediately'],
    ['Part keeps restarting','Twice in an hour'],
    ['Disk filling up','Above 80% used'],
    ['Backup or job missed','At the first missed run or failure'],
    ['Certificate renewal failed','14 days before expiry']
  ]
  const incidents=filter==='open'?open.map(p=>`<article>
    <div class="severity8">${alertLevelTag(p.id)}<time>${rel8(p.at)}</time></div>
    ${alert8(p)}
    <p>${esc(p.cause.replace('{t}',clock(p.at)))}</p>
    <footer><button class="btn sm" data-act="incident8" data-a="${p.id}">Review fix ${ic('arrow','sm')}</button>
    <button class="btn ghost ai sm" data-act="ask" data-a="${esc(p.ask)}">${ic('sparkle','sm')}Ask why</button></footer>
  </article>`).join(''):resolved.map(p=>`<article>
    <div class="severity8">${badge8('ok','Resolved')}<time>${p.at?when(p.at):'Today'}</time></div>
    <h3>${esc(p.title)}</h3><p>${esc(p.how)} ${p.took?'Lasted '+esc(p.took)+'.':''}</p></article>`).join('')
  return title8('Alerts',`<a class="btn" href="#/settings/notify">${ic('sliders','sm')}Notifications</a>`)+`<div class="pair8">
    <section class="panel8 cases8"><header><div class="switch8">
      ${[['open','Open',open.length],['resolved','Resolved',resolved.length]].map(([k,label,n])=>`<button data-act="alertFilter8" data-a="${k}" aria-pressed="${filter===k}">${label} · ${n}</button>`).join('')}
    </div>${jump8('activity','Activity')}</header>
    ${incidents||`<p class="empty8">${ic('okc','ok-t')} All clear. Stackstead is still checking your apps.</p>`}</section>
    <div class="dash8">
      ${S.suggestions.length?`<section class="panel8 ideas8"><header><h2>${ic('sparkle','brand-t')}Suggestions ${amount8(S.suggestions.length)}</h2></header>
      ${S.suggestions.map(s=>`<article><h3>${esc(s.title)}</h3><p>${esc(s.why)}</p><footer>
      <button class="btn primary sm" data-act="approve" data-a="${s.id}">Approve</button>
      <button class="btn ghost sm" data-act="decline" data-a="${s.id}">Not now</button></footer></article>`).join('')}</section>`:''}
      <section class="panel8 rules8"><header><h2>When alerts fire</h2></header>
      ${rules.map(([event,trigger])=>`<div><b>${event}</b><p>${trigger}</p></div>`).join('')}
      <footer>${ic('moon','sm')} Quiet hours from 23:00 to 07:00, except for outages.</footer></section>
    </div>
  </div>`
}
INPUT.eventDay82=v=>{W.date82=v;render()}
ACT.clearDate82=()=>{W.date82='';render()}
function dayKey82(at){
  const d=new Date(at)
  return new Date(at-d.getTimezoneOffset()*60000).toISOString().slice(0,10)
}
INPUT.eventSearch8=query=>{W.search=query;render()}
INPUT.actor8=actor=>{W.actor=actor;render()}
VIEWS.activity=()=>{
  const query=(W.search||'').trim().toLowerCase()
  const all=S.activity.filter(e=>e.at<=Date.now()&&(!W.date82||dayKey82(e.at)===W.date82))
  const actors=[...new Set(all.map(e=>e.who))]
  const filtered=all.filter(e=>(!W.actor||e.who===W.actor)&&[e.who,e.what,e.thing,e.note].join(' ').toLowerCase().includes(query))
  let day=''
  const events=filtered.map(e=>{
    const date=new Date(e.at).toLocaleDateString('en-GB',{weekday:'long',day:'numeric',month:'long'})
    const heading=day===date?'':`<h3>${date}</h3>`
    day=date
    const icon=({'GitHub':'github','Assistant':'sparkle','Stackstead':'layers'})[e.who]||'users'
    const app=S.apps.find(a=>e.thing.startsWith(a.name)||e.thing.startsWith(a.id))
    const path=app?'app/'+app.id+(/deploy/.test(e.what)?'/deployments':''):srvOf(e.thing)?'server/'+e.thing:/backed/.test(e.what)?'backups':/certificate/.test(e.what)?'addresses':''
    return `${heading}<article><time>${clock(e.at)}</time>${app?mark8(app):srvOf(e.thing)?serverMark82(srvOf(e.thing)):`<span class="symbol8">${ic(icon)}</span>`}
      <div><b>${esc(e.who===S.me.name?'You':e.who)}</b> ${esc(e.what)} <b>${esc(e.thing)}</b>
      ${e.note?`<p>${esc(e.note)}</p>`:''}</div>${path?jump8(path,'Inspect'):''}</article>`
  }).join('')
  return title8('Activity','',amount8(filtered.length))+`<section class="panel8 journal8"><header>
    <div class="tools8"><label>${ic('search','sm')}<input type="search" id="eventSearch8" data-in="eventSearch8" placeholder="Search activity" value="${esc(W.search||'')}"></label>
    <select class="btn" aria-label="Filter by person or system" data-ch="actor8"><option value="">Everyone</option>
    ${actors.map(actor=>`<option value="${esc(actor)}" ${actor===W.actor?'selected':''}>${esc(actor===S.me.name?'You':actor)}</option>`).join('')}</select>
    <div class="calendar82"><input type="date" data-ch="eventDay82" aria-label="Activity date" value="${esc(W.date82||'')}">${W.date82?'<button class="tool8" data-act="clearDate82" aria-label="Clear date">'+ic('x','sm')+'</button>':''}</div></div>
    <span class="small muted">Kept for 90 days · ${tzOffset()}</span></header>
    ${events||'<p class="empty8">No matching activity. Try another date or clear your filters.</p>'}</section>`
}
