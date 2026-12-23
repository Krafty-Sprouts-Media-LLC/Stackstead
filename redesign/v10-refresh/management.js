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
  const first=a.nightly10!==undefined&&!a.lastBackup10
  return `<article class="backup81"><a href="#/app/${a.id}">${mark8(a)}<span><b>${esc(a.name)}</b><small>${parts.map(p=>esc(p.name)).join(', ')}</small></span></a>
    <span>${progress?`<progress value="${progress}" max="100"></progress> ${Math.round(progress)}%`:
      first?(a.nightly10?'Scheduled':'Off')+'<small>No backups yet</small>':
      `${ic('check','sm ok-t')} ${clock(a.lastBackup10||S.backups.lastAt+(a.name.length%9)*MIN)}<small>${fmtMb(sum(parts,p=>p.diskGb||0)*180)} saved</small>`}</span>
    <div class="actions81"><button class="btn sm" data-act="bkNow" data-a="${a.id}" ${progress?'disabled':''}>Back up now</button>
    <button class="btn sm" data-act="bkRestore" data-a="${a.id}" ${first?'disabled':''}>Restore</button>
    ${!first&&parts.some(p=>p.kind==='db'&&p.managed)?`<button class="tool8" data-act="bkDownload" data-a="${a.id}" aria-label="Download ${esc(a.name)} database backup">${ic('download','sm')}</button>`:''}</div></article>`
}
VIEWS.backups=()=>{
  const apps=S.apps.filter(a=>a.parts.some(protected81)), other=S.apps.filter(a=>!apps.includes(a))
  const rows=apps.filter(a=>(toolState82.restore==='all'||a.parts.some(p=>protected81(p)&&(toolState82.restore==='database'?p.managed:!p.managed)))&&matches81('copiesSearch81',[a.name,...a.parts.filter(protected81).map(p=>p.name)].join(' ')))
  const b=S.backups
  return title8('Backups',`<a class="btn" href="#/settings/backups">${ic('gear','sm')}Schedule and storage</a>`)+`<div class="dash8">
    <div class="pair8">
    <section class="panel8 nightly81"><header><h2>Nightly backups</h2>${badge8('ok','All completed')}</header>
      <div>${Array.from({length:14},(_,i)=>`<i data-tip="${when(b.lastAt-(13-i)*DAY)} · ${apps.length} apps"></i>`).join('')}</div>
      <p>14 successful nights · Every night at ${sVal('workspace',S.workspace,backupLine82)} · Kept for ${S.workspace.set?.keep??b.keep} nights</p>
      <p>${fmtGb(b.usedGb)} in ${esc(b.store)} · ${fmtGb(sum(apps,a=>sum(a.parts,p=>p.diskGb||0)))} of app data</p>
    </section>
    <section class="panel8 nightly81"><header><h2>${ic('okc','ok-t')}Restore test passed</h2></header>
    <p>3 days ago, Stackstead restored Telema’s PostgreSQL backup into a test copy and verified all 4 tables.</p><p>Next test in 4 days</p><button class="btn sm" data-act="bkRestore" data-a="telema">${ic('undo','sm')}Test a Telema restore</button></section></div>
    <section class="panel8 backups81"><header><h2>Protected apps ${amount8(rows.length)}</h2>${search81('copiesSearch81','Find an app or database')}</header>
      <div class="bar82">${switch82("restoreScope82",toolState82.restore,[["all","All apps"],["database","Databases"],["volume","File storage"]])}<small>${ic("shield","sm")} Restores start in a test copy</small></div>
      ${rows.map(backup81).join('')||'<p class="empty8">No matching backups. Try All apps or clear the search.</p>'}
    </section>
    <p class="small muted">Managed PostgreSQL also records each change. ${other.length?other.map(a=>esc(a.name)).join(', ')+' have no data stored on these servers.':''}</p></div>`
}

// Clear transient list searches when leaving a collection.
window.addEventListener('hashchange',()=>{
  if(R.name!=='addresses')W.hosts81=''
  if(R.name!=='backups')W.copiesSearch81=''
})
