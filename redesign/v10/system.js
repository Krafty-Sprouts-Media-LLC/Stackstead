// Live examples use the same typography, controls and application records as V8.2.
ICONS.design82='<rect x="3" y="3" width="8" height="8" rx="2"/><circle cx="17" cy="7" r="4"/><path d="M3 16h8m-8 4h6m8-7 4 4-4 4-4-4z"/>'
const sectionsDS=[
 ['actions','Buttons & switches','sliders'],['forms','Form fields','pencil82'],['menus','Menus & help','list'],
 ['feedback','Feedback','bell'],['records','Data tables','dashboard'],['type','Typography','letters82'],
 ['palette','Colours','layers'],['icons','Icons','star']
]
function systemMenu82(){
 return `<a class="back82" href="#/">${ic('left')}Workspace overview</a>
 <div class="switch82">${ic('design82')}<b>Design System</b></div>
 <div class="sections82"><h3>Components</h3>${sectionsDS.map(([id,name,i])=>`<button class="item82" data-jump="${id}" ${id==='actions'?'aria-current="page"':''}>${ic(i)}<span>${name}</span></button>`).join('')}</div>
 <a href="#/app/bingegy" class="host82">${mark8(appOf('bingegy'))}Bingegy ${ic('right','sm')}</a>`
}
function dsCard(id,body,aside=''){
 const [,title,icon]=sectionsDS.find(v=>v[0]===id)
 return `<section class="panel8 ds-card" id="ds-${id}"><header><h2>${ic(icon)}${title}</h2>${aside}</header>${body}</section>`
}
const dsField=(label,body)=>`<div class="ds-field"><div class="ds-label">${label}</div>${body}</div>`
const dsGroup=(group,list)=>`<div class="switch8" role="group" aria-label="${group}">${list.map(([name,icon],i)=>`<button data-${group}="${name}" aria-pressed="${i===0}">${icon?ic(icon,'sm'):''}${name}</button>`).join('')}</div>`
function dsButtons(){
 const buttons=`<div class="ds-line"><button class="btn primary" data-demo="Deploy">${ic('rocket','sm')}Deploy</button>
 <button class="btn" data-demo="Preview">Preview</button><button class="btn ghost" data-demo="Cancel">Cancel</button>
 <button class="btn danger" data-demo="Remove">Remove</button><button class="btn" disabled>Disabled</button></div>`
 const toggle=`<div class="ds-line"><button role="switch" aria-checked="true" class="sw on" aria-label="Auto deploy" id="ds-switch"></button>Auto deploy
 <label><input type="checkbox" checked> Backups</label><label><input type="radio" checked name="ds-access"> Private</label><label><input type="radio" name="ds-access"> Public</label></div>`
 const view=`<div class="ds-line">${dsGroup('layout',[['List','list'],['Grid','dashboard'],['Map','map']])}
 <button class="btn icon" data-demo="Refresh" data-tip="Refresh" aria-label="Refresh">${ic('refresh','sm')}</button>
 <button class="btn icon" id="ds-pin" aria-pressed="false" aria-label="Pin" data-tip="Pin">${ic('pin','sm')}</button></div>`
 return dsCard('actions',`<div class="ds-grid">${dsField('Button styles',buttons)}${dsField('Selection controls',toggle)}
 ${dsField('Segmented & icon buttons',view)}
 ${dsField('Copies',`<div class="ds-line"><span class="stepper"><button class="btn ghost icon sm" data-step="-1" aria-label="Fewer copies">${ic('minus')}</button><b class="num" id="ds-count">2</b><button class="btn ghost icon sm" data-step="1" aria-label="More copies">${ic('plus')}</button></span><small id="ds-replicas">2 of 8 copies</small></div>`)}</div>`)
}
function dsForms(){
 return dsCard('forms',`<div class="ds-grid">
 ${dsField('<label for="ds-app">App name</label>',`<input class="input" id="ds-app" value="Bingegy" maxlength="48"><small>Shown in navigation and activity.</small>`)}
 ${dsField('<label for="ds-env">Environment</label>',`<select id="ds-env" class="input"><option>Production</option><option>Staging</option><option>Preview</option></select>`)}
 ${dsField('<label for="ds-email">Notification email</label>',`<div class="ds-line nowrap"><input class="input" id="ds-email" type="email" required aria-describedby="ds-validation" placeholder="name@example.com"><button class="btn" id="ds-validate">Check</button></div><small id="ds-validation" aria-live="polite">Enter an email to try validation.</small>`)}
 ${dsField('<label for="ds-search">Select parts</label>',`<div class="ds-chooser"><div class="ds-searchbar">${ic('search','sm')}<input type="search" autocomplete="off" role="combobox" aria-autocomplete="list" aria-expanded="false" aria-controls="ds-options" id="ds-search" placeholder="Search for a part"><button aria-label="Show parts" id="ds-expand">${ic('down','sm')}</button></div><div class="menu" role="listbox" aria-label="Available parts" aria-multiselectable="true" id="ds-options" hidden></div></div><div id="ds-tags" class="ds-line"></div>`)}
 ${dsField('<label for="ds-notes">Description</label>',`<textarea class="input" id="ds-notes" placeholder="Describe your app" rows="2"></textarea>`)}
 ${dsField('Schedule',`<div class="ds-line"><input type="date" aria-label="Start date" value="${dayKey82(Date.now())}"><input type="time" aria-label="Start time" value="02:00"></div>`)}
 </div>`)
}
function dsMenus(){
 return dsCard('menus',`<div class="ds-grid">
 ${dsField('Action & context menus',`<div class="ds-line"><div class="ds-chooser">
 <button class="btn" id="ds-menu" aria-haspopup="menu" aria-expanded="false">${ic('more')}Actions ${ic('down','sm')}</button>
 <div class="menu" id="ds-dropdown" role="menu" hidden>
 <button role="menuitem" data-choice="logs">${ic('logs')}View logs</button>
 <button role="menuitem" id="ds-more" aria-haspopup="menu" aria-expanded="false">${ic('copy')}Copy to ${ic('down','sm')}</button>
 <div id="ds-sub" role="menu" hidden><button role="menuitem" data-choice="staging">Staging</button><button role="menuitem" data-choice="preview">Preview</button></div>
 <div class="sep"></div><button role="menuitem" data-choice="archive">${ic('box')}Archive</button></div></div>
 <button class="ds-context" id="ds-context">${mark8(appOf('bingegy'))}Bingegy</button></div><small id="ds-action-result" role="status">Right-click Bingegy or open Actions.</small>`)}
 ${dsField('Tooltips & popovers',`<div class="ds-line"><button class="btn icon" data-tip="Copy address" aria-label="Copy address" id="ds-copy">${ic('copy')}</button>
 <div class="ds-chooser"><button id="ds-help" class="btn" aria-expanded="false">${ic('info','sm')}How backups work</button>
 <div class="ds-explain" id="ds-detail" hidden><b>Nightly backups</b><p>Stackstead saves a copy off the server. Restore it into a test copy to check the data before replacing anything.</p></div></div></div><small>Hover, focus or tap for details.</small>`)}
 </div>`)
}
function dsRecords(){
 return dsCard('records',`<div class="ds-example ds-data">
 <div class="ds-line"><label class="ds-searchbar">${ic('search','sm')}<input type="search" id="ds-filter" aria-label="Filter apps" placeholder="Filter apps"></label>
 <select id="ds-host" aria-label="Filter by server"><option value="">All servers</option>${[...new Set(S.apps.map(a=>a.server))].map(s=>`<option>${esc(s)}</option>`).join('')}</select></div>
 <table><thead><tr><th aria-sort="ascending"><button id="ds-sort">App ${ic('down','sm')}</button></th><th>Status</th><th>Server</th><th>Parts</th></tr></thead><tbody id="ds-rows"></tbody></table>
 <div class="ds-line"><small id="ds-summary" aria-live="polite"></small><button class="btn sm" id="ds-prev">${ic('left','sm')}Previous</button><button class="btn sm" id="ds-next">Next ${ic('right','sm')}</button></div></div>`)
}
function foundationsDS(){
 const samples=[['Page title','28 / 35','Bingegy'],['Section','16 / 22','Deployment history'],['Body','14 / 21','The latest deployment is live.'],['Label','13 / 18','Environment'],['Caption','12 / 18','Updated 2 minutes ago'],['Technical','13 / 20','main  ·  a41c9e2']]
 const colors=['brand','ink','ink-2','ink-3','ok','warn','bad','canvas','line','fill']
 return dsCard('type',`<div class="ds-example">${samples.map(([label,size,sample],i)=>`<div class="ds-spec"><div>${label}<small>${size} px</small></div><span class="ds-text-${i}">${sample}</span></div>`).join('')}
 <div class="ds-spec"><span>Link</span><a class="link" href="#/app/bingegy">Open Bingegy ${ic('arrow','sm')}</a></div></div>`)+
 dsCard('palette',`<div class="ds-colors">${colors.map(c=>`<button data-token="--${c}" data-tip="Copy CSS variable"><i style="background:var(--${c})"></i>${c}<small></small></button>`).join('')}</div>`)+
 dsCard('icons',`<div class="ds-example"><input type="search" class="input" id="ds-icon-query" placeholder="Find an icon" aria-label="Find an icon"><div id="ds-icons"></div></div>`,`<small>Choose an icon to copy its name</small>`)
}
VIEWS.design=()=>{
 afterRender.push(initSystem82)
 const feedback=dsCard('feedback',`<div class="ds-example">
 <div class="ds-line">${dsGroup('state',[['Success'],['Loading'],['Empty'],['Error']])}
 <button class="btn" id="ds-toast">${ic('bell','sm')}Show notification</button><button class="btn" id="ds-confirm">Try confirmation</button></div>
 <div class="ds-response" role="status"></div></div>`)
 return `<div id="ds82"><div class="ds-bar"><div><h1>Design System</h1><span>V8.2</span></div><button class="btn" data-act="theme" aria-label="Switch colour theme"></button></div>
 ${dsButtons()}${dsForms()}${dsMenus()}${feedback}${dsRecords()}${foundationsDS()}</div>`
}

// All inputs and actions on this page are examples. No service data is edited.
function initSystem82(){
 const root=$('#ds82')
 const chosen=new Set(['web']),parts=appOf('bingegy').parts
 const search=$('#ds-search'),options=$('#ds-options'),tags=$('#ds-tags')
 const more=$('#ds-more'),menu=$('#ds-dropdown'),help=$('#ds-detail'),sub=$('#ds-sub')
 let page=0,ascending=true,count=2
 const press=(b,on)=>b.setAttribute('aria-pressed',String(on))
 const sync=()=>{
   const dark=S.ui.theme==='dark'
   $('[data-act=theme]',root).innerHTML=ic(dark?'sun':'moon','sm')+(dark?'Light mode':'Dark mode')
   $$('[data-token]',root).forEach(b=>$('small',b).textContent=getComputedStyle(root).getPropertyValue(b.dataset.token).trim())
 }
 sync();root.refreshTheme=sync
 const drawTags=()=>tags.innerHTML=parts.filter(p=>chosen.has(p.id)).map(p=>`<button data-remove="${p.id}" aria-label="Remove ${esc(p.name)}">${esc(p.name)}${ic('x','sm')}</button>`).join('')
 function expand(popup,show){
   popup.hidden=!show
   const trigger=popup===menu?$('#ds-menu'):popup===options?search:popup===sub?more:$('#ds-help')
   trigger.setAttribute('aria-expanded',String(show))
   if(show){
     const rect=popup.getBoundingClientRect()
     popup.classList.toggle('ds-above',popup!==sub&&rect.bottom>innerHeight-16&&trigger.getBoundingClientRect().top>rect.height+65)
   }else popup.classList.remove('ds-above')
 }
 function close(){
   for(const popup of [menu,sub,help,options])expand(popup,false)
 }
 function choices(){
   close()
   options.innerHTML=parts.filter(p=>p.name.toLowerCase().includes(search.value.toLowerCase().trim())).map(p=>`<button data-value="${p.id}" role="option" aria-selected="${chosen.has(p.id)}">${partMark82(p,appOf('bingegy'),'sm')}${esc(p.name)}${chosen.has(p.id)?ic('check','sm'):''}</button>`).join('')||'<p>No parts match. Try another name.</p>'
   expand(options,true)
 }
 drawTags();search.oninput=choices;search.onfocus=choices;search.onclick=choices
 $('#ds-expand').onclick=()=>{if(options.hidden){search.focus();choices()}else close()}
 function validate(){
   const field=$('#ds-email'),valid=field.validity.valid
   field.setAttribute('aria-invalid',String(!valid))
   $('#ds-validation').textContent=valid?'Email format looks good.':'Enter an email like name@example.com.'
   $('#ds-validation').className=valid?'ok-t':'bad-t'
 }
 $('#ds-validate').onclick=validate
 $('#ds-email').onkeydown=e=>{if(e.key==='Enter')validate()}
 $('#ds-email').oninput=e=>{if(e.target.hasAttribute('aria-invalid'))validate()}
 function state(name){
   $$('[data-state]',root).forEach(b=>press(b,b.dataset.state===name))
   $('.ds-response',root).innerHTML={
    Success:`${ic('okc','ok-t')}<div><b>Deployment complete</b><p>Bingegy is running the latest version.</p></div>`,
    Loading:`${ic('spin','spin')}<div class="ds-skeleton" aria-label="Loading deployments"><i></i><i></i></div>`,
    Empty:`${ic('rocket')}<div><b>No deployments yet</b><p>Deploy the first version to start its history.</p></div><button class="btn sm" data-state="Success">Deploy</button>`,
    Error:`${ic('alert','bad-t')}<div><b>The build failed</b><p>The current version is still live. Try the build again.</p></div><button class="btn sm" data-state="Success">Retry</button>`
   }[name]
 }
 state('Success')
 function records(){
  const filter=$('#ds-filter').value.trim().toLowerCase(),host=$('#ds-host').value
  const rows=S.apps.filter(a=>a.name.toLowerCase().includes(filter)&&(!host||host===a.server)).sort((a,b)=>a.name.localeCompare(b.name)*(ascending?1:-1))
  const start=page*4,end=Math.min(rows.length,start+4)
  $('#ds-rows').innerHTML=rows.slice(start,end).map(a=>`<tr><td><a href="#/app/${a.id}">${mark8(a)}${esc(a.name)}</a></td><td>${appBadge8(a)}</td><td>${esc(a.server)}</td><td>${a.parts.length}</td></tr>`).join('')||'<tr><td colspan="4">No matching apps. Clear the filters to see all apps.</td></tr>'
  $('#ds-summary').textContent=rows.length?`${start+1}–${end} of ${rows.length}`:'0 results'
  $('#ds-prev').disabled=!page;$('#ds-next').disabled=end>=rows.length
  $('#ds-sort').parentElement.setAttribute('aria-sort',ascending?'ascending':'descending')
 }
 $('#ds-filter').oninput=$('#ds-host').onchange=()=>{page=0;records()}
 $('#ds-sort').onclick=()=>{ascending=!ascending;page=0;records()}
 $('#ds-prev').onclick=()=>{page--;records()}
 $('#ds-next').onclick=()=>{page++;records()}
 records()
 function drawIcons(){
   const q=$('#ds-icon-query').value.toLowerCase()
   $('#ds-icons').innerHTML=Object.keys(ICONS).sort().filter(n=>n.toLowerCase().includes(q)).map(n=>`<button data-symbol="${esc(n)}" data-tip="Copy icon name">${ic(n)}<small>${esc(n)}</small></button>`).join('')||'<p>No matching icons.</p>'
 }
 $('#ds-icon-query').oninput=drawIcons;drawIcons()
 function openActions(){
   const open=menu.hidden;close()
   if(open){expand(menu,true);$('button',menu).focus({preventScroll:true})}
 }
 $('#ds-menu').onclick=$('#ds-context').onclick=openActions
 $('#ds-context').oncontextmenu=e=>{e.preventDefault();openActions()}
 more.onclick=()=>expand(sub,sub.hidden)
 $('#ds-help').onclick=()=>{const open=help.hidden;close();expand(help,open)}
 $('#ds-confirm').onclick=()=>confirmBox({title:'Discard this example?',body:'Only the sample description will be cleared. Your apps stay unchanged.',cta:'Discard',tone:'bad',run:()=>{$('#ds-notes').value='';toast('Example cleared')}})
 $('#ds-toast').onclick=()=>toast('Deployment complete','Bingegy is running the latest version.')
 $('#ds-switch').onclick=e=>{
   const b=e.currentTarget
   b.setAttribute('aria-checked',String(b.classList.toggle('on')))
 }
 $('#ds-pin').onclick=e=>press(e.currentTarget,e.currentTarget.getAttribute('aria-pressed')!=='true')
 root.onclick=e=>{
   const b=e.target.closest('button')
   if(!b)return
   const d=b.dataset
   if(d.demo)toast(d.demo+' preview','This example leaves your apps unchanged.','brand')
   if(d.layout)$$('[data-layout]',root).forEach(x=>press(x,x===b))
   if(d.step){
     count=clamp(count+Number(d.step),1,8)
     $('#ds-count').textContent=count;$('#ds-replicas').textContent=count+' of 8 copies'
     $$('[data-step]',root).forEach(c=>c.disabled=count+Number(c.dataset.step)<1||count+Number(c.dataset.step)>8)
   }
   if(d.value){
     if(chosen.has(d.value))chosen.delete(d.value);else chosen.add(d.value)
     drawTags();search.value='';search.focus();choices()
   }
   if(d.remove){chosen.delete(d.remove);drawTags();close()}
   if(d.choice){
     $('#ds-action-result').textContent=['staging','preview'].includes(d.choice)?'Copy destination set to '+d.choice+'.':'Selected '+d.choice+'.'
     close();$('#ds-menu').focus({preventScroll:true})
   }
   if(d.state)state(d.state)
   if(b.id==='ds-copy'||d.symbol||d.token)copy(d.token||d.symbol||'bingegy.com',d.token?'CSS variable':d.symbol?'Icon name':'Address')
 }
 root.onkeydown=e=>{
   if(e.key==='Escape'){
    if(!sub.hidden){expand(sub,false);more.focus();return}
    if(!menu.hidden)$('#ds-menu').focus({preventScroll:true})
    if(!options.hidden)search.focus({preventScroll:true})
    close()
   }
   if(e.target===more&&e.key==='ArrowRight'){expand(sub,true);$('button',sub).focus()}
   if(sub.contains(e.target)&&e.key==='ArrowLeft'){expand(sub,false);more.focus()}
   if(!['ArrowDown','ArrowUp'].includes(e.key))return
   if(e.target===search&&options.hidden)choices()
   const current=e.target.closest('.menu')||(e.target===search?options:null)
   if(!current)return
   e.preventDefault()
   const buttons=$$('button',current).filter(b=>b.offsetWidth)
   const index=buttons.indexOf(e.target)
   buttons[(index+(e.key==='ArrowDown'?1:-1)+buttons.length)%buttons.length]?.focus()
 }
 root.onfocusout=e=>{if(!e.relatedTarget?.closest('.ds-chooser,#ds-context'))close()}
 root.closeExamples=close
}
const galleryTheme82=ACT.theme
ACT.theme=()=>{galleryTheme82();$('#ds82')?.refreshTheme?.()}
document.addEventListener('click',e=>{
 if(!e.target.closest('.ds-chooser,#ds-context'))$('#ds82')?.closeExamples?.()
 const jump=e.target.closest('[data-jump]')
 if(jump){
   const id=jump.dataset.jump
   S.ui.navOpen=false;chrome()
   $$('[data-jump]').forEach(x=>x.dataset.jump===id?x.setAttribute('aria-current','page'):x.removeAttribute('aria-current'))
   $('#ds-'+id)?.scrollIntoView({block:'start'})
 }
})

