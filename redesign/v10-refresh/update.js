// Standalone control-server update study. Every stage and result is local to this preview.
const upRoute10='server/control-01/settings/updates'
const up10={
 version:control().version,target:control().latest,mode:'running',elapsed:24,paused:false,restore:false,
 policy:'tell',channel:'pre',hour:3,zone:'Africa/Lagos',bucket:'stackstead-releases',source:'r2',history:[]
}
const upSteps10=[
 ['Download release','Fetch the package for Linux on Arm.',7],
 ['Verify signature','Check that the release came from Stackstead.',11],
 ['Back up Stackstead','Save the control database and settings.',22],
 ['Install the update','Restart the control server and reconnect.',43],
 ['Check server helpers','Check each connection before finishing.',58]
]
const upScenarios10=[['ready','Update available'],['running','Updating'],['success','Up to date'],['failed','Automatic recovery'],['unprotected','No backup'],['blocked','Signature rejected']]
const upActive10=()=>up10.mode==='running'
const upBackup10=()=>control().set?.on!==false
const upStep10=()=>upSteps10.findIndex(x=>up10.elapsed<x[2])
const upTime10=n=>Math.floor(n/60)+':'+String(n%60).padStart(2,'0')
const upPct10=()=>Math.min(100,Math.floor(100*up10.elapsed/58))
const upDate10=()=>new Date().toLocaleTimeString('en-GB',{hour:'2-digit',minute:'2-digit',timeZone:up10.zone})
const upRouteActive10=()=>R.name==='server'&&R.id===control().id&&R.tab==='settings'&&(!R.sub||R.sub==='updates')
const upOriginal10=VIEWS.server
VIEWS.server=r=>upRouteActive10()?upScreen10():upOriginal10(r)
ACT.updateNow=()=>go(upRoute10)
// Keep the control server overview in sync with the independent preview.
const ctlOverview10=ctl7Overview
ctl7Overview=s=>ctlOverview10(s).replace(/<section class="sv7-upd">[\s\S]*?<\/section>|<p class="v7c-fine">[\s\S]*?<\/p>/,()=>`<a class="upLink10" href="#/${upRoute10}">${ic('refresh')}<strong>Stackstead updates</strong>${upActive10()?'Updating · '+upPct10()+'%':up10.mode==='success'?'Up to date':up10.mode==='failed'?'Previous version restored':'Review release'} ${ic('right')}</a>`)
function upArtwork10(){
 const traces=['M179 157 118 125H51L7 100','M182 175 109 214H65L8 245','M268 155 332 121H398L453 91','M268 176 353 222H418L465 248','M222 189V226L195 242V268','M239 182V214L286 241H308L345 265']
 const plate=(y,top,front,edge,active=false)=>`<g transform="translate(224 ${y})">
 <path d="M-82 0V12 Q-82 16 -76 19L-8 55Q0 59 8 55L76 19Q82 16 82 12V0Z" fill="${front}"/>
 <path d="M0 45V57L8 55L76 19Q82 16 82 12V0Z" fill="${edge}"/>
 <path d="M-77 -5 -8 -42Q0 -46 8 -42L77 -5Q87 0 77 5L8 42Q0 46 -8 42L-77 5Q-87 0 -77 -5Z" fill="${top}" stroke="${active?'#beb5ff':'#c7cbf0'}" stroke-width="1.2"/>
 ${active?`<g transform="matrix(1 .52 -1 .52 0 0)" fill="none" stroke="#fff" stroke-width="5.6" stroke-linecap="round" stroke-linejoin="round"><path d="M-20 2a20 20 0 0 1 35-15l4 5m0-12v12H7M20-2a20 20 0 0 1-35 15l-4-5m0 12V8h12"/></g>`:
 `<path d="M21 39 58 19" stroke="#929be1" stroke-linecap="round" stroke-width="3"/><circle cx="68" cy="14" r="2.6" fill="#09b784"/><path d="m-67 16 5 3m5 3 5 3" stroke="#fff" stroke-width="3" stroke-linecap="round"/>`}</g>`
 return `<svg class="upArt10" aria-hidden="true" viewBox="0 0 456 266" fill="none">
 <defs><linearGradient id="upTop" x1="0" y1="0" x2=".92" y2="1"><stop stop-color="#a79aff"/><stop offset="1" stop-color="#5840ef"/></linearGradient>
 <linearGradient id="upBeam" x2="0" y2="1"><stop stop-color="#9987ff" stop-opacity=".55"/><stop offset="1" stop-color="#958aff" stop-opacity=".03"/></linearGradient>
 <linearGradient id="upPlate"><stop stop-color="#fdfdff"/><stop offset="1" stop-color="#dadffd"/></linearGradient>
 <radialGradient id="upShadow"><stop stop-color="#6454c4" stop-opacity=".32"/><stop offset="1" stop-color="#7962ff" stop-opacity="0"/></radialGradient></defs>
 <ellipse cx="224" cy="188" rx="144" ry="66" fill="url(#upShadow)"/>
 ${traces.map((d,i)=>`<path d="${d}" stroke="currentColor" opacity=".33" stroke-width="1.5"/><path class="upCurrent10" d="${d}" stroke="currentColor" stroke-width="3" stroke-dasharray="5 200" stroke-linecap="round" style="animation-delay:-${i*.43}s"/>`).join('')}
 ${[[118,125],[109,214],[332,121],[353,222],[195,242],[286,241]].map(([x,y])=>`<circle cx="${x}" cy="${y}" r="4" stroke="currentColor" stroke-width="2" fill="var(--bg)"/>`).join('')}
 <path d="m224 111 109 58-109 58-109-58Z" stroke="currentColor" stroke-dasharray="4 5" opacity=".6"/>
 ${plate(159,'url(#upPlate)','#bbc4ed','#9aa8e3')}
 ${plate(137,'url(#upPlate)','#c9cff3','#a8b5e8')}
 <path d="M145 70v68l79 43 79-43V70Z" fill="url(#upBeam)"/>
 <path d="M145 72v65m158-65v65m-79-22v65" stroke="currentColor" opacity=".6" stroke-dasharray="3 4"/>
 <g class="upFloat10">${plate(69,'url(#upTop)','#654bf2','#4834ce',true)}</g>
 <path d="M118 55v16m-8-8h16m212-15v22m-11-11h22m-40 10v9m-5-4h10" stroke="currentColor" stroke-width="2.5" stroke-linecap="round"/>
 </svg>`
}
function upHero10(){
 const u=up10
 const [state,title,copy]={
  running:['In progress','Updating Stackstead','Your apps keep running. This dashboard reconnects automatically when the control server restarts.'],
  ready:['Update available','A new version is ready','This release fixes deployments that wait on GitHub checks and keeps request IDs in proxy logs.'],
  unprotected:['Backup disabled','Review before updating','Stackstead has no recovery copy. Turn on its own backup before updating, or review the risk first.'],
  success:['Up to date','Stackstead is up to date','The dashboard reconnected and all server helpers responded. Your apps kept running throughout the update.'],
  failed:['Recovered','Previous version restored','The new version did not start. Your apps and data are unchanged. Check the details before trying again.'],
  blocked:['Stopped','Release check failed','The signature could not be verified. Nothing changed. Check the release source and try again.'],
  stable:['Up to date','No newer stable release','This installation is set to receive stable releases only. You can include pre-releases in update settings.']
 }[u.mode]
 const warn=['unprotected','failed','blocked'].includes(u.mode)
 const done=['stable','success'].includes(u.mode)
 return `<section class="upHero10 ${u.paused||!upActive10()?'upStill10':''}">
 <div class="upText10"><div class="upState10">${badge8(warn?'warn':done?'ok':'live',state)}<span>${esc(control().name)}</span></div>
 <h2>${title}</h2>
 <div class="upVersions10"><code>${esc(done?control().version:u.version)}</code>${done?'':`${ic('arrow','sm')}<code>${u.target}</code>`}</div>
 <p>${copy}</p>
 ${upActive10()?`<div class="upPlay10"><div class="upProgressLine10"><strong id="upAction10">${upSteps10[upStep10()][0]}</strong><b id="upPct10">${upPct10()}%</b></div>
 <div id="upProgress10" role="progressbar" aria-label="Installation progress" aria-valuenow="${upPct10()}" aria-valuemin="0" aria-valuemax="100"><i style="width:${upPct10()}%"></i></div></div>`:
 `<div class="upButtons10">${done?primary10('upCheck10','Check for updates','','refresh'):primary10('upStart10',warn?'Review update':'Update now','','refresh')}${button10('upNotes10','Release notes','','','logs')}</div>`}
 </div>${upArtwork10()}</section>`
}
function upStepsView10(){
 const u=up10
 return upSteps10.map(([label,note,end],i)=>{
  const start=upSteps10[i-1]?.[2]||0
  const skipped=i===2&&!u.protected
  const failed=u.mode==='failed'&&i===3||u.mode==='blocked'&&i===1
  const active=upActive10()&&i===upStep10()
  const done=u.elapsed>=end
  const icon=failed?'warn':skipped?'minus':done?'check':active?'spin':'clock'
  const detail=failed?(i===3?'Startup check failed. The previous version is running.':'Signature mismatch. The package was discarded.'):skipped?'No backup configured.':note
  return `<li class="upStep10 ${failed?'stop':skipped?'skip':done?'past':active?'current':''}">
   <span>${ic(icon,'sm'+(active&&!u.paused?' spin':''))}</span><div><strong>${label}</strong><small>${detail}</small></div>
   <time>${failed?'Stopped':skipped?'Skipped':done?upTime10(end-start):active?upTime10(u.elapsed-start):'Waiting'}</time></li>`
 }).join('')
}
function upSide10(){
 const u=up10
 const title=u.mode==='success'?'Updated':upActive10()&&upStep10()===4?'Checking':'Connected'
 return `<aside class="upSide10">
 <section class="upPanel10"><header><h2>App servers</h2>${amount8(hosts().length)}</header>
 ${hosts().map((s,i)=>{
  const label=title==='Checking'&&u.elapsed>=48+i*4?'Updated':title
  return `<a href="#/server/${s.id}" class="upHost10">${serverMark82(s)}<div><strong>${esc(s.name)}</strong><small>${esc(s.region)} · ${plural(appsOn(s.id).length,'app')}</small></div>${badge8(label==='Checking'?'live':'ok',label)}</a>`
 }).join('')}
 </section>
 <section class="upPanel10 upSummary10"><header><h2>Update settings</h2>${button10('upSettings10','Edit','','sm ghost','sliders')}</header>
 <dl><div><dt>Installation</dt><dd>${u.policy==='night'?'Automatic':'Manual'}</dd></div>
 ${u.policy==='night'?`<div><dt>Daily at</dt><dd>${String(u.hour).padStart(2,'0')}:00 · ${esc(u.zone)}</dd></div>`:''}
 <div><dt>Channel</dt><dd>${u.channel==='pre'?'Includes pre-releases':'Stable releases'}</dd></div>
 <div><dt>Backup</dt><dd>${upBackup10()?'Before updating':'Off'}</dd></div></dl>
 </section></aside>`
}
function upScreen10(){
 const u=up10
 if(u.mode==='ready'||u.mode==='unprotected'){u.protected=upBackup10();u.mode=u.protected?'ready':'unprotected'}
 const modes=u.mode==='stable'?[...upScenarios10,['stable','Stable only']]:upScenarios10
 const done=['success','stable'].includes(u.mode)
 return `<div class="pref82" id="upScreen10">
 <div class="upToolbar10"><h1>Updates</h1>
 <div><label for="upPreview10">Preview</label><select class="input" aria-label="Preview state" data-ch="upPreview10" id="upPreview10">${modes.map(([k,t])=>`<option value="${k}" ${k===u.mode?'selected':''}>${t}</option>`).join('')}</select>
 ${upActive10()?`<button class="btn icon" data-act="upPause10" aria-label="${u.paused?'Resume':'Pause'} preview" data-tip="${u.paused?'Resume':'Pause'} preview">${ic(u.paused?'play':'pause')}</button>`:''}</div></div>
 ${upHero10()}
 <div class="upColumns10"><section class="upPanel10 upProgressPanel10"><header><h2>${upActive10()?'Update progress':done||['failed','blocked'].includes(u.mode)?'Update result':'Installation plan'}</h2>
 <span class="upTime10">${ic('stopwatch','sm')}<span id="upDuration10">${u.elapsed?upTime10(u.elapsed):'About 1 min'}</span></span></header>
 ${u.mode==='stable'?`<div class="upStable10">${ic('shield','lg')}<h3>Release channel checked</h3><p>The preview release is available only on the pre-release channel.</p>${button10('upSettings10','Change channel','','sm')}</div>`:`<ol id="upTimeline10">${upStepsView10()}</ol>`}
 <footer>${upActive10()?button10('upNotes10','Release notes','','ghost sm','logs'):''}${button10('upHistory10','Update history','','ghost sm','clock')}</footer>
 </section>${upSide10()}</div>
 <p class="upDemo10">Offline preview · No servers or apps are changed.</p></div>`
}
function upRefresh10(){
 if(!upRouteActive10())return
 const id=document.activeElement?.dataset.act
 render()
 if(id)document.querySelector('#upScreen10 [data-act="'+id+'"]')?.focus({preventScroll:true})
}
function upMode10(mode,elapsed=0){
 const u=up10
 u.mode=mode;u.paused=false
 u.elapsed=({success:58,blocked:9,failed:39})[mode]??elapsed
 control().version=mode==='success'?u.target:u.version
 const select=document.getElementById('upPreview10')
 if(select&&select.querySelector('option[value="'+mode+'"]'))select.value=mode
 if(!['running','success','failed'].includes(mode))u.protected=upBackup10()
 upRefresh10()
}
up10.protected=true
INPUT.upPreview10=v=>{
 if(v!=='stable')up10.channel='pre'
 control().set={...control().set,on:v!=='unprotected',chan:up10.channel==='pre'?'pre':'stable'}
 up10.protected=v!=='unprotected'&&control().set?.on!==false
 if(v==='unprotected')up10.policy='tell'
 upMode10(v,v==='running'?24:0)
}
ACT.upPause10=()=>{up10.paused=!up10.paused;upRefresh10()}
function advanceUpdate10(delta){
 const u=up10
 if(!upActive10()||u.paused)return
 const was=upStep10()
 u.elapsed=Math.min(58,u.elapsed+delta)
 if(u.elapsed===58){
  u.history.unshift([u.target,'Installed',upDate10()+' · '+u.zone])
  upMode10('success')
  log(S.me.name,'updated Stackstead to',u.target)
  return
 }
 if(!upRouteActive10()||!$('#upProgress10'))return
 if(was!==upStep10()||[48,52,56].includes(u.elapsed)){upRefresh10();return}
 $('#upProgress10').setAttribute('aria-valuenow',upPct10())
 $('#upProgress10 i').style.width=upPct10()+'%'
 $('#upPct10').textContent=upPct10()+'%'
 $('#upDuration10').textContent=upTime10(u.elapsed)
 const time=$('.upStep10.current time')
 if(time)time.textContent=upTime10(u.elapsed-(upSteps10[was-1]?.[2]||0))
}
setInterval(()=>advanceUpdate10(1),1000)
ACT.upStart10=()=>{
 const backed=upBackup10()
 openWork10('refresh',backed?'Update Stackstead?':'Update without a backup?',control().name,
 facts10([['Running',up10.version],['New version',up10.target],['Dashboard interruption','About one minute'],['Apps','Keep running']])+
 noteFlow10(backed?'shield':'warn',backed?'Stackstead saves a backup first. If startup fails, the previous version returns automatically.':'There is no recovery copy of the control database. You can set up a backup now. The previous version still returns if startup fails.')+
 (backed?'':button10('upBackup10','Set up backup','','','shield'))+
 '<small>This preview never downloads or installs software.</small>',
 close10()+primary10('upConfirm10',backed?'Start update':'Update anyway','','refresh'))
}
ACT.upConfirm10=()=>{
 work10.close()
 up10.protected=upBackup10()
 upMode10('running')
}
ACT.upBackup10=()=>{
 work10.close()
 if(up10.mode==='unprotected')upMode10('ready')
 go('server/control-01/settings/own')
}
ACT.upCheck10=(_,btn)=>{
 btn.disabled=true;btn.textContent='Checking…'
 setTimeout(()=>{
  if(!btn.isConnected)return
  if(up10.mode==='stable'&&up10.channel==='pre')upMode10('ready')
  else{btn.innerHTML=ic('check')+'Checked just now';btn.disabled=false}
 },650)
}
ACT.upNotes10=()=>openWork10('logs','Release notes','Stackstead · '+up10.target,
 `<h3>GitHub checks</h3><p>Deployments can continue when checks finish. A check that stops reporting no longer leaves a deployment waiting indefinitely.</p>
 <h3>Request IDs</h3><p>The proxy keeps the request ID in its logs so you can follow one request through your app.</p>
 ${noteFlow10('info','Sample release notes for this offline preview. This is a pre-release version.') }`,close10('Close'))
ACT.upHistory10=()=>{
 const u=up10
 const rows=[...(['failed','blocked'].includes(u.mode)?[[u.target,u.mode==='failed'?'Restored '+u.version:'Signature rejected','This preview']]:[]),...u.history,[u.version,'Installed','19 days ago']]
 openWork10('clock','Update history',control().name,
 rows.map(([v,result,at])=>`<div class="upEntry10"><span>${ic(result==='Installed'?'okc':'warn')}</span><div><strong>${esc(v)}</strong><small>${esc(at)}</small></div>${badge8(result==='Installed'?'ok':'warn',esc(result))}</div>`).join('')+
 (u.mode==='failed'?noteFlow10('shield','The new version did not pass its startup check. Stackstead switched back automatically. This version will only be retried manually.'):''),
 close10('Close'))
}
ACT.upSettings10=()=>{
 const u=up10
 const zones=[...new Set(['Africa/Lagos','UTC',Intl.DateTimeFormat().resolvedOptions().timeZone,...(Intl.supportedValuesOf?.('timeZone')||[])])]
 openWork10('sliders','Update settings',control().name,
 pickFlow10('upPolicy10','Installation',[['tell','Notify me, I’ll install'],['night','Install automatically']],u.policy,'upPolicy10')+
 `<div id="upWindow10" ${u.policy==='night'?'':'hidden'}>
 ${pickFlow10('upHour10','Daily start time',Array.from({length:24},(_,h)=>[h,String(h).padStart(2,'0')+':00']),u.hour)}
 ${pickFlow10('upZone10','Time zone',zones,u.zone)}</div>`+
 pickFlow10('upChannel10','Release channel',[['final','Stable releases only'],['pre','Stable releases and pre-releases']],u.channel)+
 noteFlow10('shield',upBackup10()?'Automatic updates require a backup of Stackstead. Changes apply to future checks.':'Automatic updates are unavailable until you configure a backup.')+
 `<details class="upSource10"><summary>Release source</summary><p>Use a sample release bucket. The preview does not request credentials or connect to storage.</p>
 ${pickFlow10('upSource10','Storage',[['r2','Cloudflare R2'],['s3','S3-compatible storage']],u.source)}
 ${entry10('upBucket10','Bucket name',u.bucket)}
 <small>Read-only access · Sample connection</small></details>`,
 close10()+primary10('upSave10','Save settings','','check'))
}
INPUT.upPolicy10=v=>{$('#upWindow10').hidden=v!=='night'}
ACT.upSave10=()=>{
 const u=up10,policy=$('#upPolicy10').value,bucket=$('#upBucket10').value.trim()
 if(policy==='night'&&!upBackup10())return problem10('Turn on Stackstead backups first or choose manual installation.')
 if(!/^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$/.test(bucket)){
  $('.upSource10').open=true
  return problem10('Enter a bucket name with 3 to 63 lowercase letters, numbers, dots or hyphens.')
 }
 Object.assign(u,{policy,channel:$('#upChannel10').value,hour:+$('#upHour10').value,zone:$('#upZone10').value,bucket,source:$('#upSource10').value})
 control().set={...control().set,auto:policy,chan:u.channel==='pre'?'pre':'stable'}
 work10.close()
 if(u.mode==='ready'&&u.channel==='final')upMode10('stable')
 else if(u.mode==='stable'&&u.channel==='pre')upMode10('ready')
 else upRefresh10()
 toast('Update settings saved','Changes apply to this preview only.')
}
