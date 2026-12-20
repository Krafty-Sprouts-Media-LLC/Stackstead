// Workspace management. Use the same sample data, confirmations and editors as the app views.
function search81(id,label){
  return `<div class="tools8"><label>${ic('search','sm')}<input type="search" id="${id}" data-in="${id}" value="${esc(W[id]||'')}" placeholder="${label}" aria-label="${label}"></label></div>`
}
for(const name of ['hosts81','copiesSearch81','setting81'])INPUT[name]=q=>{W[name]=q;render()}
const matches81=(key,text)=>text.toLowerCase().includes((W[key]||'').trim().toLowerCase())
function host81(x){
  const a=addrApp(x),open=S.ui.addrOpen===x.host,st=ADDR_ST[x.state]
  const status=certWarn(x)?'Renew in '+x.cert+' days':x.state==='dns'?'Check DNS':st.word
  const days=x.days.map(v=>`<i class="${v==null?'n':v>=99.95?'':v>=99?'w':'b'}"></i>`).join('')
  return `<article><button class="host81" data-act="addrOpen" data-a="${esc(x.host)}" aria-expanded="${open}">
    ${mark8(a)}<span><b>${esc(x.host)}</b><small>${esc(a.name)}${kindWord(x)?' · '+esc(kindWord(x)):''}</small></span>
    ${badge8(certWarn(x)?'warn':st.tone,status)}
    <span class="uptime81"><span class="ad7-bars">${days}</span><small>${x.days.some(d=>d!=null)?fmtUp(upShare(x.days))+' over 90 days':'Waiting for DNS'}</small></span>
    <span>${x.ms?live('addrMs',x.host):'No checks'}</span>${ic(open?'down':'right','sm')}
    </button>${open?addrDetail(x)+jump8('app/'+a.id+'/domains','Manage app addresses'):''}</article>`
}
VIEWS.addresses=()=>{
  const needs=S.addresses.filter(addrNeeds)
  const rows=(S.ui.addrFilter==='needs'?needs:[...needs,...S.addresses.filter(x=>!addrNeeds(x))])
    .filter(x=>matches81('hosts81',x.host+' '+addrApp(x).name))
  const missed=S.checkins.filter(c=>!['ok','waiting'].includes(c.state)).length
  return title8('Addresses',search81('hosts81','Find an address or app'),amount8(S.addresses.length))+`<div class="dash8">
    <section class="panel8 hosts81"><header><div class="switch8">
      ${[['all','All addresses'],['needs','Needs attention · '+needs.length]].map(([v,name])=>`<button data-act="addrFilter" data-a="${v}" aria-pressed="${S.ui.addrFilter===v}">${name}</button>`).join('')}</div>
      <small>Checked every minute from ${esc(control().name)} ${hint('Two failed checks 30 seconds apart count as downtime. Grey days have no checks.','Checks pause when the control server stops.')}</small></header>
      ${rows.map(host81).join('')||`<p class="empty8">${W.hosts81?'No matches. Try a different app or address.':'All addresses are clear.'}</p>`}
    </section>${checkinsSection(missed)}</div>`
}

const protected81=p=>p.managed||p.diskGb
function backup81(a){
  const parts=a.parts.filter(protected81)
  const progress=S.bk[a.id]
  return `<article class="backup81"><a href="#/app/${a.id}">${mark8(a)}<span><b>${esc(a.name)}</b><small>${parts.map(p=>esc(p.name)).join(', ')}</small></span></a>
    <span>${progress?`<progress value="${progress}" max="100"></progress> ${Math.round(progress)}%`:
      `${ic('check','sm ok-t')} ${clock(S.backups.lastAt+(a.name.length%9)*MIN)}<small>${fmtMb(sum(parts,p=>p.diskGb||0)*180)} saved</small>`}</span>
    <div class="actions81"><button class="btn sm" data-act="bkNow" data-a="${a.id}" ${progress?'disabled':''}>Back up now</button>
    <button class="btn sm" data-act="bkRestore" data-a="${a.id}">Restore</button>
    ${parts.some(p=>p.kind==='db'&&p.managed)?`<button class="tool8" data-act="bkDownload" data-a="${a.id}" aria-label="Download ${esc(a.name)} database backup">${ic('download','sm')}</button>`:''}</div></article>`
}
VIEWS.backups=()=>{
  const apps=S.apps.filter(a=>a.parts.some(protected81)), other=S.apps.filter(a=>!apps.includes(a))
  const rows=apps.filter(a=>matches81('copiesSearch81',[a.name,...a.parts.filter(protected81).map(p=>p.name)].join(' ')))
  const b=S.backups
  return title8('Backups',`<a class="btn" href="#/settings/backups">${ic('gear','sm')}Schedule and storage</a>`)+`<div class="dash8">
    <div class="pair8">
    <section class="panel8 nightly81"><header><h2>Nightly backups</h2>${badge8('ok','All completed')}</header>
      <div>${Array.from({length:14},(_,i)=>`<i data-tip="${when(b.lastAt-(13-i)*DAY)} · ${apps.length} apps"></i>`).join('')}</div>
      <p>14 successful nights · Every night at ${b.at} · Kept for ${b.keep} nights</p>
      <p>${fmtGb(b.usedGb)} in ${esc(b.store)} · ${fmtGb(sum(apps,a=>sum(a.parts,p=>p.diskGb||0)))} of app data</p>
    </section>
    <section class="panel8 nightly81"><header><h2>${ic('okc','ok-t')}Restore test passed</h2></header>
    <p>3 days ago, Stackstead restored Telema’s PostgreSQL backup into a test copy and verified all 4 tables.</p><p>Next test in 4 days</p></section></div>
    <section class="panel8 backups81"><header><h2>Protected apps ${amount8(rows.length)}</h2>${search81('copiesSearch81','Find an app or database')}</header>
      ${rows.map(backup81).join('')||'<p class="empty8">No matches. Check the app or database name.</p>'}
    </section>
    <p class="small muted">Managed PostgreSQL also records each change. ${other.length?other.map(a=>esc(a.name)).join(', ')+' have no data stored on these servers.':''}</p></div>`
}

// Deep links select a group. Search runs across groups, including people's names.
ACT.changed81=()=>{W.changed81=!W.changed81;render()}
ACT.group81=()=>{W.setting81='';W.changed81=false;render()}
VIEWS.settings=r=>{
  const groups=SETTINGS.workspace
  const selected=groups.find(s=>s.id===r.id)||groups[0]
  const wide=!!W.setting81?.trim()||W.changed81
  const body=(wide?groups:[selected]).map(s=>{
    let rows
    if(s.custom){
      if(W.changed81||!matches81('setting81',[s.name,...S.people.flatMap(p=>[p.name,p.email])].join(' ')))return ''
      rows=people7()
    }else{
      rows=sLines('workspace',S.workspace,s).filter(l=>matches81('setting81',[s.name,l.label,l.tip].join(' '))&&(!W.changed81||sChanged('workspace',S.workspace,l)))
        .map(l=>sLine('workspace',S.workspace,s,l)).join('')
    }
    return rows?`<section class="panel8 preferences81" id="s7-${s.id}"><header><h2>${ic(s.icon)}${esc(s.name)}</h2></header>
      <p>${esc(s.tip||'')}</p><div class="s7-card">${rows}</div></section>`:''
  }).join('')
  return title8('Settings',`<div class="actions81">${search81('setting81','Find a workspace setting')}<button class="btn sm" data-act="changed81" aria-pressed="${!!W.changed81}">${ic('sliders','sm')}Changed only</button></div>`)+
    `<div class="settings81"><nav aria-label="Workspace settings">${groups.map(s=>`<a data-act="group81" href="#/settings/${s.id}" ${!wide&&s===selected?'aria-current="page"':''}>${ic(s.icon,'sm')}${esc(s.name)}</a>`).join('')}</nav>
    <div class="dash8">${body||'<button class="panel8 empty8" data-act="group81">No matching settings. Clear filters</button>'}</div></div>`
}
window.addEventListener('hashchange',()=>{
  if(R.name!=='settings'){W.changed81=false;W.setting81=''}
  if(R.name!=='addresses')W.hosts81=''
  if(R.name!=='backups')W.copiesSearch81=''
})
