// V8.2 tool pages use the selected app's real simulation records and a single navigation hierarchy.
VIEWS.settings=preferences82
const appView82=VIEWS.app,serverView82=VIEWS.server
VIEWS.server=r=>{
  if(!srvOf(r.id))return VIEWS.notfound()
  if(r.tab==='settings')return preferences82()
  afterRender.push(()=>{
    const icon=$('.app-id>.mono-tile,.app-id>.logo')
    if(icon)icon.outerHTML=serverMark82(srvOf(r.id))
  })
  const html=serverView82(r)
  if(r.tab!=='terminal')return html
  afterRender.push(()=>{
    const rail=$('.t7 .l7-rail'),panel=$('.t7-panel')
    if(!rail||!panel)return
    const commands=rail.querySelector('.l7-fs')
    commands.className='commands82'
    commands.querySelector('p').textContent='Quick commands'
    rail.before(rail.querySelector('.sv7-warn'))
    panel.after(commands)
    commands.after(rail.querySelector('.l7-note'))
    rail.remove()
  })
  return html.replace('class="tab-body"','class="tab-body toolbody82"')
}
VIEWS.app=r=>{
  const a=appOf(r.id)
  if(!a)return VIEWS.notfound()
  if(r.tab==='settings')return preferences82()
  const title=APP_TABS.find(([id])=>id===r.tab)?.[1]
  const view=appView82(r)
  if(!title||r.tab==='overview')return view
  const header=`<header class="toolhead82">
    <div><h1>${esc(title)}</h1>${envSwitch(a)}</div>
    <div class="toolacts82"><a href="#/app/${a.id}" class="backtool82">${mark8(a)}${esc(a.name)}</a>
      ${r.tab==='deployments'?`<button class="btn primary" data-act="deploy" data-a="${a.id}" ${running().some(d=>d.app===a.id)?'disabled':''}>${ic('rocket')}Deploy</button>`:`<a class="btn" href="#/app/${a.id}/settings">${ic('gear','sm')}Settings</a>`}</div></header>`
  return view.replace(/<header class="app-head">[\s\S]*?<\/header>/,()=>header).replace('class="tab-body"','class="tab-body toolbody82"')
}

// Counts, history and links refer to the same deployment objects as the overview.
function switch82(action,current,options){
  return `<div class="switch8">${options.map(([key,text])=>`<button data-act="${action}" data-a="${key}" aria-pressed="${current===key}">${text}</button>`).join('')}</div>`
}
const toolState82={history:'all',variables:'all',network:'public',restore:'all'}
for(const [action,key] of Object.entries({history82:'history',varScope82:'variables',network82:'network',restoreScope82:'restore'})){
  ACT[action]=(value,button)=>{
    toolState82[key]=value
    render()
    document.querySelector(`[data-act="${action}"][data-a="${value}"]`)?.focus({preventScroll:true})
  }
}
window.addEventListener('hashchange',()=>{
  Object.assign(toolState82,{history:'all',variables:'all',network:'public',restore:'all'})
  S.ui.v7q=''
},true)

function releaseList82(records,scope,app){
  const shown=records.filter(d=>scope==='all'||d.status===scope)
  const options=[['all','All'],['running','Deploying'],['live','Live'],['failed','Failed']].map(([key,name])=>[key,name+' · '+(key==='all'?records:records.filter(d=>d.status===key)).length])
  return `<section class="panel8 history82"><header><h2>${app?'Release history':'All deployments'}</h2>
    ${switch82(app?'history82':'deployFilter8',scope,options)}</header>
    ${shown.map(d=>{
      const a=appOf(d.app)
      if(!a)return ''
      const [tone,status]=({live:['ok','Live'],running:['live','Deploying'],failed:['bad','Failed'],done:['mute','Replaced'],cancelled:['mute','Cancelled']})[d.status]||['mute',d.status]
      return `<a href="#/deploy/${d.id}">${app?`<i class="symbol8 ${tone}">${ic(d.status==='failed'?'badc':d.status==='running'?'spin':'rocket','sm')}</i>`:mark8(a)}
      <div><b>${app?esc(d.msg):esc(a.name)}</b><small>${app?'':esc(d.msg)+' · '}${esc(d.by==='push'?'GitHub':d.by==='you'?'You':d.by)}</small></div>
      <code>${esc(d.commit)}</code>${badge8(tone,status)}
      <time>${d.status==='running'?live('elapsed',d.id):rel8(d.at)}</time>${ic('right','sm')}</a>`
    }).join('')||'<p class="empty8">No deployments match this filter.</p>'}</section>`
}
VIEWS.deployments=()=>title8('Deployments',new8())+releaseList82(S.deployments,W.deployFilter||'all')
tabDeploys7=a=>{
  const d=liveDep(a.id),records=depsOf(a.id)
  return `<div class="dash8">
    <section class="panel8 livebuild82"><div>${ic('rocket')}<span><small>Live version</small><b>${d?esc(d.commit):'No live version'}</b></span></div>
      <div>${ic(a.repo?'branch':'box')}<span><small>${a.repo?'Branch':'Image'}</small><b>${esc(a.repo?a.branch||'main':a.image||a.name)}</b></span></div>
      <div>${ic('server')}<span><small>Server</small><b>${esc(envServer(a))}</b></span></div>
      ${jump8('app/'+a.id+'/settings/deploys','Deployment settings')}</section>
    ${releaseList82(records,toolState82.history,a)}</div>`
}

// Add filters without copying secret values into the DOM or changing the bulk editor.
const originalRow82=v7Row,originalVars82=tabVars7b
v7Row=(a,x,view)=>originalRow82(a,x,view)
  .replace('<div class="v7-row',`<div data-secret="${!!x.secret}" class="v7-row`)
  .replace('>Change</button>',` aria-label="Edit ${esc(x.k)}">${ic('pencil82','sm')}</button>`)
  .replace('id="v2edit"',x.secret?'id="v2edit" type="password"':'id="v2edit"')
tabVars7b=a=>{
  const html=originalVars82(a)
  afterRender.push(()=>{
    const table=$('.v7-table')
    if(!table)return
    const groups=[...table.querySelectorAll('.v7-group')]
    const rows=[...table.querySelectorAll('.v7-row')]
    const mode=toolState82.variables
    const isSecret=row=>row.dataset.secret==='true'
    const staged=row=>row.classList.contains('is-staged')
    rows.forEach(row=>{row.hidden=mode==='secrets'?!isSecret(row):mode==='staged'?!staged(row):false})
    for(const group of groups){
      let count=0
      for(let row=group.nextElementSibling;row?.matches('.v7-row');row=row.nextElementSibling)if(!row.hidden)count++
      group.hidden=!count
      group.querySelector('.num').textContent=count
    }
    table.insertAdjacentHTML('afterbegin',`<header class="bar82"><b>Variables</b>${switch82('varScope82',mode,[['all','All · '+rows.length],['secrets','Secrets · '+rows.filter(isSecret).length],['staged','Pending · '+rows.filter(staged).length]])}</header>`)
    if(rows.length&&rows.every(row=>row.hidden))table.insertAdjacentHTML('beforeend','<p class="empty8">Nothing matches. Choose All to see every variable.</p>')
    const note=$('.v7-say')
    if(note)note.innerHTML=`${ic('lock','sm')} Secrets stay hidden from the assistant. Changes take effect on the next deployment.`
    for(const el of $$('.v7-fill input.is-secret'))el.type='password'
  })
  return html
}

const originalDomains82=tabDomains7b
tabDomains7b=a=>{
  const view=toolState82.network
  const html=originalDomains82(a)
  const internet=a.parts.some(p=>p.public)
  const main=internet&&dom7List(a).find(d=>d.main)
  const sections=switch82('network82',view,[['public','Public addresses'],['internal','Private network']])
  return `<div class="network82" data-network="${view}"><div class="bar82">${sections}
    ${main?`<button class="link" data-act="openSite" data-a="${esc(main.name)}">${ic('lock','sm')}${esc(main.name)} ${ic('external','sm')}</button>`:''}</div>
    ${html}</div>`
}

// Keep the simulated shell, folder permissions and editor, with a horizontal target switcher.
const originalTerminal82=tabTerminal7, originalFiles82=tabFiles7
tabTerminal7=a=>{
  if(!a.parts.some(p=>!p.external&&p.status!=='stopped'))return '<p class="panel8 empty8">No part is running. Start a part to open its terminal.</p>'
  afterRender.push(()=>{
    const rail=$('.t7 .l7-rail'),panel=$('.t7-panel')
    if(!rail||!panel)return
    const [places,commands]=rail.querySelectorAll('.l7-fs')
    places.className='places82'
    places.querySelector('p').textContent='Connect to'
    rail.before(places)
    commands.className='commands82'
    commands.querySelector('p').textContent='Quick commands'
    panel.after(commands)
    commands.after(rail.querySelector('.l7-note'))
    rail.remove()
  })
  return originalTerminal82(a)
}
tabFiles7=a=>{
  afterRender.push(()=>{
    const rail=$('.f7 .l7-rail'),places=rail?.querySelector('.l7-fs')
    if(!places)return
    if(places.querySelector('button')){
      places.className='places82'
      rail.before(places)
    }else places.remove()
    rail.parentNode.append(rail)
    rail.className='fileinfo82'
    if(!$('.f7-main'))rail.querySelector('.l7-note')?.remove()
  })
  return originalFiles82(a)
}

// Give the confirmation a clear subject and a safe initial focus.
const drawLayer82=drawLayer
drawLayer=function(){
  drawLayer82()
  const dlg=$('#layer .dlg')
  if(!dlg||!S.ui.confirm||dlg.querySelector('.decision82'))return
  const danger=S.ui.confirm.tone==='bad'
  dlg.classList.toggle('riskdlg82',danger)
  dlg.insertAdjacentHTML('afterbegin',`<span class="decision82">${ic(danger?'alert':'info')}</span>`)
}
confirmBox=c=>{
  S.ui.confirm=c
  drawLayer()
  $('#layer .dlg [data-act=closeConfirm]')?.focus()
}

// Keep restore progress in sync with the simulated test copy and its original controls.
const originalRestore82=VIEWS.restore
VIEWS.restore=r=>{
  const html=originalRestore82(r)
  if(!appOf(r.id))return html
  const state=restoreOf(r.id).state
  const step={preparing:1,checking:2,ready:3,applying:3,applied:4,undone:4}[state]
  afterRender.push(()=>{
    const bar=$('#page .steps')
    if(!bar)return
    const track=bar.parentElement
    const note=track.querySelector('p')
    track.className='restore82 panel8'
    track.removeAttribute('style')
    track.innerHTML=`<ol>${['Backup selected','Prepare copy','Verify data',state==='undone'?'Undone':'Apply'].map((s,i)=>`<li class="${i<step?'complete82':i===step?'now82':''}"><b>${i<step?ic('check','sm'):i+1}</b>${s}</li>`).join('')}</ol>`
    if(note)track.append(note)
  })
  return html
}

