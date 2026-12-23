// Offline settings. Credentials are deliberately unusable examples and never enter state or storage.
const controlPath10='server/control-01/settings/'
const access10={
 enabled:false, platform:true, assistant:true, sequence:20, calls:[], history:[],
 keys:[
  {id:1,name:'Release pipeline',kind:'deploy',target:'Telema / production / Web',owner:S.me.name,days:90,used:'2 h ago'},
  {id:2,name:'Local CLI',kind:'personal',target:'Member permissions',owner:S.people[1].name,days:30,used:'Yesterday'}
 ],
 spaces:[{name:S.workspace.name,owner:S.people[0].email,members:S.people.length},{name:'Studio sandbox',owner:'studio@example.com',members:1}],
 accounts:S.people.map((p,i)=>({...p,admin:!i,count:i?1:2,seen:i?'Yesterday':'Now'}))
}
const accountAdmin10=()=>['Admin','Owner'].includes(S.me.role)
const installAdmin10=()=>access10.accounts[0].admin
const mcpOn10=()=>access10.platform&&access10.enabled
const accessDate10=days=>days?new Date(Date.now()+days*86400000).toLocaleDateString('en-GB',{day:'numeric',month:'short',year:'numeric'}):'Never'
const adminLink10=(url,text,icon)=>`<a class="btn sm" href="#/${url}">${ic(icon,'sm')}${esc(text)}${ic('right','sm')}</a>`
const adminButton10=(act,title,key='',icon='')=>button10(act,title,key,'sm',icon)
const adminEmpty10=(title,copy)=>`<div class="adminEmpty10">${ic('layers')}<strong>${esc(title)}</strong><p>${esc(copy)}</p></div>`
const adminIntro10=(text,buttons='')=>`<div class="adminIntro10"><p>${text}</p><div>${buttons}</div></div>`
const adminLine10=(icon,title,detail,meta,actions='')=>`<div class="adminRow10"><span class="adminGlyph10">${ic(icon)}</span><div><b>${esc(title)}</b><small>${esc(detail)}</small></div><div class="adminMeta10">${meta}</div><div class="adminActions10">${actions}</div></div>`
const adminSwitch10=(act,key,label,on)=>`<button class="sw ${on?'on':''}" role="switch" aria-checked="${on}" aria-label="${label}" data-act="${act}" data-a="${key}"></button>`
const adminTitle10=(name,count='')=>`<h3>${esc(name)} ${count===''?'':amount8(count)}</h3>`
function auditAccess10(action,subject){
 log(S.me.name,action,subject)
 access10.history.unshift({action,subject})
}
function finishAccess10(action,subject,message){
 auditAccess10(action,subject);work10.close();render()
 toast(message||subject, message?subject:action)
}
let acceptAction10
function confirmAccess10(title,scope,copy,label,fn,back='',danger=false){
 acceptAction10=fn
 openWork10(danger?'alert':'shield',title,esc(scope),`<p>${esc(copy)}</p>`,
 (back||close10())+button10('accept10',label,'',danger?'danger':'primary',danger?'alert':'check'))
}
ACT.accept10=()=>{if(!work10.open)return;const action=acceptAction10;acceptAction10=null;action?.()}
work10.addEventListener('close',()=>{if(!work10.open)acceptAction10=null})
function revealSample10(title,scope,type,copy,extra=''){
 const sample='preview-only-'+(++access10.sequence)
 const value=type==='invite'||type==='reset'?'https://preview.invalid/'+type+'/'+sample:type+'_'+sample
 render()
 openWork10('key',title,esc(scope),`${noteFlow10('info',esc(copy))}<div id="single10">${snippet10('Sample only · Shown once',value)}</div>${extra}
 <small>This preview value cannot be used to sign in or connect to a server.</small>`,close10('Done'))
}
const keyKinds10={personal:'Personal',deploy:'Deploy',mcp:'MCP'}
function keyList10(mcp){
 const list=access10.keys.filter(k=>(k.kind==='mcp')===mcp&&(accountAdmin10()||k.owner===S.me.name))
 return adminTitle10(mcp?'Read-only keys':'Tokens',list.length)+(list.length?list.map(k=>{
  const own=k.owner===S.me.name
  const action=mode=>adminButton10('manageKey10',mode==='rotate'?'Rotate':'Revoke',mode+'|'+k.id,mode==='rotate'?'refresh':'ban')
  return adminLine10(k.kind==='deploy'?'rocket':'key',k.name,keyKinds10[k.kind]+' · '+k.owner+' · '+k.target,`<span>Expires ${k.days?esc(k.expiry||(k.expiry=accessDate10(k.days))):'when revoked'}</span><small>Last used · ${esc(k.used)}</small>`,
    (own&&!mcp?action('rotate'):'')+action('revoke'))
 }).join(''):adminEmpty10(mcp?'No active keys':'No active tokens',mcp?'Create a key to preview an external client.':'Create a personal token for the CLI or a deploy token for automation.'))
}
function tokensAdmin10(){
 return adminIntro10('Personal tokens use your workspace permissions. Deploy tokens can only start deployments for a selected service or group.',primary10('issue10','New token','personal','plus')+adminButton10('issue10','Deploy token','deploy','rocket'))+keyList10(false)
}
function clientsAdmin10(platform=false){
 const on=platform?access10.platform:access10.enabled
 const scope=platform?'platform':'workspace'
 const status=platform?'Allow MCP connections':access10.platform?'Allow AI clients':'Blocked on this installation'
 const toggle=platform||access10.platform?adminSwitch10('clientGate10',scope,status,on):''
 let html=adminIntro10(platform?'Set the policy for all workspaces on this control server. Workspace owners still choose whether to enable clients.':'Connect tools such as Claude Code and Cursor through MCP. Access is read-only and limited to the key owner’s permissions.')+
 adminLine10('link',status,platform?'Applies to all workspaces':S.workspace.name,badge8(on&&(platform||access10.platform)?'ok':'mute',on&&(platform||access10.platform)?'On':'Off'),accountAdmin10()||platform?toggle:'')
 if(platform)return html+adminLine10('sparkle','Built-in assistant','Allow workspace owners to configure Ask AI.',badge8(access10.assistant?'ok':'mute',access10.assistant?'On':'Off'),adminSwitch10('clientGate10','assistant','Allow the built-in assistant',access10.assistant))+adminIntro10('Review the workspace access policy and inspect example calls.',adminLink10('settings/clients','Workspace AI clients','key'))
 if(!access10.platform)html+=adminIntro10('An instance admin must allow MCP before this workspace can connect.',installAdmin10()?adminLink10(controlPath10+'clients','Installation policy','gear'):'')
 else if(!on)html+=adminIntro10('Connections are paused. Turning on access allows existing keys to work again.')
 else html+=adminIntro10('Give each client its own key. Choose which apps it can inspect and whether it can read logs.',primary10('issue10','New MCP key','mcp','plus'))
 html+=keyList10(true)
 const calls=access10.calls.filter(c=>accountAdmin10()||c.owner===S.me.name)
 return html+adminTitle10('Recent calls',calls.length)+adminIntro10('History shows the operation and client. Returned data stays private.',mcpOn10()&&access10.keys.some(k=>k.kind==='mcp'&&k.owner===S.me.name)?adminButton10('sampleCall10','Simulate a call','','play'):'')+
 (calls.length?calls.map(c=>adminLine10('terminal',c.method,c.name+' · '+c.owner,badge8('ok','Read only'),esc(c.at))).join(''):adminEmpty10('No calls yet','Requests will appear here when a client uses a key.'))
}
ACT.clientGate10=k=>{
 if(k==='workspace'?!accountAdmin10()||!access10.platform:!installAdmin10())return
 const key=k==='workspace'?'enabled':k
 const title=k==='workspace'?'Workspace AI clients':k==='assistant'?'Built-in assistant':'Installation AI clients'
 const change=()=>{access10[key]=!access10[key];if(!access10.assistant)S.ai.open=false;finishAccess10(access10[key]?'enabled':'paused',title)}
 if(access10[key])confirmAccess10('Turn off '+title.toLowerCase()+'?',k==='workspace'?S.workspace.name:control().name,k==='assistant'?'Ask AI will be unavailable in all workspaces. Existing app settings stay intact.':'Existing keys will stop working until access is restored. Keys and call history are kept.','Turn off',change)
 else change()
}
const baseOpenAI10=openAI
openAI=q=>access10.assistant?baseOpenAI10(q):toast('Ask AI is off','An instance admin can enable it in control server settings.')
ACT.sampleCall10=()=>{
 const k=access10.keys.find(x=>x.kind==='mcp'&&x.owner===S.me.name)
 if(!mcpOn10()||!k)return
 k.used='Just now'
 access10.calls.unshift({owner:k.owner,name:k.name,method:'list_services',at:clock(Date.now())})
 render()
}
ACT.issue10=kind=>{
 if(kind==='mcp'&&!mcpOn10())return
 const mcp=kind==='mcp'
 const targets=S.apps.flatMap(a=>{
  const parts=a.parts.filter(p=>!p.external&&['web','worker','job','code'].includes(p.kind))
  return [...(parts.length>1?[a.name+' / '+curEnv(a)+' / group · '+parts.map(p=>p.name).join(', ')]:[]),...parts.map(p=>a.name+' / '+curEnv(a)+' / '+p.name)]
 })
 openWork10('key',mcp?'New MCP key':'New API token',esc(S.workspace.name),
 (mcp?'':pickFlow10('keyType10','Token type',[['personal','Personal'],['deploy','Deploy']],kind,'keyType10'))+
 entry10('keyName10','Name','',mcp?'Cursor on my laptop':'Release pipeline')+
 (mcp?pickFlow10('sees10','Project access',[['all','All projects I can access'],['selected','Selected projects']],'all','sees10')+
 `<div id="projectChecks10" hidden>${S.apps.map(a=>`<label><input type="checkbox" value="${esc(a.id)}">${mark8(a)}${esc(a.name)}</label>`).join('')}</div>
 <label class="aclCheck10"><input id="allowLogs10" type="checkbox">Include logs and deployment output</label>`+
 noteFlow10('shield','Known secrets are masked. Review what your apps print before sharing logs.')+
 pickFlow10('duration10','Expires',[['30','In 30 days'],['90','In 90 days'],['365','In a year'],['0','When revoked']],'90'):
 `<div id="targetGroup10" ${kind==='deploy'?'':'hidden'}>${pickFlow10('keyTarget10','Service or deploy group',targets,targets[0])}</div>`+
 pickFlow10('until10','Expires',[['days','After a number of days'],['never','When revoked']],'days','until10')+
 entry10('duration10','Days until expiry','90','','number'))+
 noteFlow10('key','Use sample details only. The preview value is displayed once.'),close10()+primary10('mint10',mcp?'Create key':'Create token','','plus'))
}
INPUT.sees10=v=>{$('#projectChecks10').hidden=v!=='selected'}
INPUT.keyType10=v=>{$('#targetGroup10').hidden=v!=='deploy'}
INPUT.until10=v=>{$('#duration10').closest('label').hidden=v==='never'}
ACT.mint10=()=>{
 const kind=$('#keyType10')?.value||'mcp',name=$('#keyName10').value.trim()
 const days=$('#until10')?.value==='never'?0:Number($('#duration10').value)
 if(!name||name.length>80)return problem10('Enter a name of up to 80 characters.')
 if(access10.keys.some(k=>k.name.toLowerCase()===name.toLowerCase()&&k.kind===kind))return problem10('That name is already in use. Choose another name.')
 if(!Number.isInteger(days)||days>3650||days<0||(!days&&$('#until10')?.value==='days'))return problem10('Enter 1 to 3650 days, or choose When revoked.')
 let target=kind==='personal'?'Your workspace permissions':$('#keyTarget10')?.value
 if(kind==='mcp'){
  if(!mcpOn10())return problem10('MCP is off. Reopen AI clients to review access.')
  const projects=Array.from($$('#projectChecks10 input:checked'),c=>appOf(c.value).name)
  if($('#sees10').value==='selected'&&!projects.length)return problem10('Choose at least one project.')
  target=($('#sees10').value==='all'?'All accessible projects':projects.join(', '))+($('#allowLogs10').checked?' · Includes logs':' · No logs')
 }
 if(!target)return problem10('Choose a service or group first.')
 const key={id:++access10.sequence,name,kind,owner:S.me.name,days,target,used:'Never'}
 access10.keys.unshift(key)
 auditAccess10('created '+keyKinds10[kind]+' access',name)
 revealSample10(mcpLabel10(key),name,kind,'Copy this example before closing. The list keeps the name and permissions only.',kind==='mcp'?snippet10('Example MCP endpoint','https://preview.invalid/mcp')+`<p>For Claude Code or Cursor, choose HTTP, use this example endpoint and set the bearer token to the sample above.</p>`:'')
}
const mcpLabel10=k=>k.kind==='mcp'?'MCP key created':'API token created'
ACT.manageKey10=pair=>{
 const [op,id]=pair.split('|'),k=access10.keys.find(x=>x.id===+id)
 if(!k)return
 const rotate=op==='rotate'
 if(rotate?(k.owner!==S.me.name||k.kind==='mcp'):(!accountAdmin10()&&k.owner!==S.me.name))return
 confirmAccess10(rotate?'Rotate token?':'Revoke access?',k.name,rotate?'The previous value will stop working. Replace it wherever it is used. Permissions stay the same.':'Clients using this credential will lose access immediately. Running apps stay online.',rotate?'Rotate token':'Revoke',()=>{
  if(rotate){
   k.used='Never';auditAccess10('rotated a token',k.name)
   revealSample10('Token rotated',k.name,k.kind,'Replace the previous example value now. This replacement is shown once.')
  }else{
   access10.keys=access10.keys.filter(v=>v!==k)
   finishAccess10('revoked access',k.name)
  }
 },'',!rotate)
}

// Installation admins see membership counts, never the list of another person's workspaces.
function spacesAdmin10(){
 const spaces=access10.spaces
 spaces[0].name=S.workspace.name;spaces[0].members=S.people.length
 return adminIntro10('Each workspace has its own members, apps, servers and backups. A new workspace starts with an invitation for its first owner.',primary10('newSpace10','New workspace','','plus'))+
 adminTitle10('Workspaces',spaces.length)+spaces.map((s,i)=>adminLine10('layers',s.name,s.pending?'Invited '+s.owner:plural(s.members,'member'),badge8(s.pending?'warn':'ok',s.pending?'Owner invited':i?'Active':'Current workspace'),i?'':adminLink10('settings/people','Members','users'))).join('')
}
const validPreviewEmail10=email=>/^[^\s@<>]+@[^\s@<>]+\.[^\s@<>]+$/.test(email)
ACT.newSpace10=()=>{
 if(!installAdmin10())return
 openWork10('layers','New workspace',esc(control().name),entry10('spaceName10','Workspace name','','Orchid')+entry10('ownerEmail10','First owner’s email','','owner@example.com','email')+noteFlow10('mail','The owner will have seven days to accept. This preview shows a sample invitation link and sends no email.'),close10()+primary10('createSpace10','Create and get link','','plus'))
}
ACT.createSpace10=()=>{
 const name=$('#spaceName10').value.trim(),owner=$('#ownerEmail10').value.trim()
 if(!name||name.length>60)return problem10('Enter a workspace name of up to 60 characters.')
 if(access10.spaces.some(x=>x.name.toLowerCase()===name.toLowerCase()))return problem10('This workspace already exists. Choose another name.')
 if(!validPreviewEmail10(owner))return problem10('Enter a valid owner email address.')
 access10.spaces.push({name,owner,members:0,pending:true})
 auditAccess10('created a workspace',name)
 revealSample10('Owner invitation ready',name,'invite','This example invitation for '+owner+' is shown once. In a live installation it works once for seven days.')
}
function accountsAdmin10(){
 return adminIntro10('Manage sign-in and installation access. Workspace membership stays private.','<label class="lookupAdmin10">'+ic('search','sm')+'<input type="search" id="lookupAdmin10" aria-label="Search accounts" data-in="lookupAdmin10" placeholder="Search accounts"></label>')+
 adminTitle10('Accounts',access10.accounts.length)+access10.accounts.map((x,i)=>adminLine10(x.admin?'shield':'users',x.name,x.email+' · '+plural(x.count,'workspace'),badge8(x.admin?'live':'mute',x.admin?'Instance admin':'Member')+'<small>Last sign-in · '+x.seen+'</small>',adminButton10('accountOps10','Manage',i,'sliders'))).join('')+
 '<p id="accountNone10" hidden>No accounts found. Try a name or email address.</p>'
}
INPUT.lookupAdmin10=q=>{
 const rows=$$('#s7-accounts .adminRow10')
 rows.forEach(r=>r.hidden=!r.textContent.toLowerCase().includes(q.trim().toLowerCase()))
 $('#accountNone10').hidden=rows.some(r=>!r.hidden)
}
let accountIndex10
ACT.accountOps10=i=>{
 if(!installAdmin10())return
 accountIndex10=Number(i)
 const x=access10.accounts[i]
 const option=(id,icon,title,copy)=>`<button data-act="accountStep10" data-a="${id}"><span class="workIcon10">${ic(icon)}</span><span><b>${title}</b><small>${copy}</small></span>${ic('right','sm')}</button>`
 const canAdmin=!!accountIndex10
 openWork10('users',x.name,esc(x.email),facts10([['Last sign-in',x.seen],['Workspaces',x.count],['Two-step verification',x.twoStep?'On':'Off'],['Instance admin',x.admin?'Yes':'No']])+
 `<div class="choices10">${option('link','key','Create a password link','One use within an hour.') }${x.twoStep?option('reset','refresh','Reset two-step sign-in','Disconnect the current authenticator.'):''}${canAdmin?option('admin','shield',x.admin?'Remove instance admin':'Make instance admin','Changes installation access only.'):''}</div>`+
 (!canAdmin?noteFlow10('shield','For this preview, a second admin must manage your own installation role.'):''),
 close10('Done'))
}
ACT.accountStep10=kind=>{
 const i=accountIndex10,x=access10.accounts[i]
 const [title,copy,ok]={
  link:['Create a password link?','This sample link is shown once. No email is sent and the current password stays valid until a live link is used.','Create link'],
  reset:['Reset two-step sign-in?','This removes the current authenticator. The account and apps stay intact. Set up another authenticator at the next sign-in.','Reset sign-in'],
  admin:[x.admin?'Remove instance admin?':'Make instance admin?',x.admin?'Installation controls will no longer be available to this person. Workspace roles stay the same.':'This person will be able to manage the control server and all accounts. Workspace roles stay the same.',x.admin?'Remove access':'Grant access']
 }[kind]
 confirmAccess10(title,x.email,copy,ok,()=>{
  if(kind==='link'){
   auditAccess10('prepared a sample password link',x.name)
   return revealSample10('Password link',x.email,'reset','This one-use example expires in one hour. It is shown only here.')
  }
  if(kind==='admin'&&i)x.admin=!x.admin
  if(kind==='reset'){
   x.twoStep=false
   const member=S.people.find(p=>p.email===x.email)
   if(member)member.twoStep=false
  }
  finishAccess10(kind==='reset'?'reset two-step sign-in':x.admin?'granted instance admin':'removed instance admin',x.name)
 },adminButton10('accountOps10','Back',i,'left'),kind==='reset'||kind==='admin'&&x.admin)
}
ACT.enroll10=()=>{
 openWork10('shield','Set up two-step sign-in',esc(S.me.name),
 noteFlow10('info','Use the six-digit preview code 482916. No authenticator will be linked to this simulation.')+entry10('verifyCode10','Verification code','','Six digits'),close10()+primary10('verifyCode10','Verify and enable','','check'))
}
ACT.verifyCode10=()=>{
 if($('#verifyCode10').value.trim()!=='482916')return problem10('The code did not match. Try the sample code 482916.')
 access10.accounts[0].twoStep=S.people[0].twoStep=true
 finishAccess10('enabled two-step sign-in',S.me.name)
}
const initialPeople10=people7
people7=()=>{
 const box=makeBox10('div','',initialPeople10())
 box.querySelectorAll('.memberLine10').forEach((row,i)=>{
  if(i>0&&i<S.people.length&&accountAdmin10())row.insertAdjacentHTML('beforeend',adminButton10('memberEdit10','Manage',i,'sliders'))
 })
 return box.innerHTML
}
ACT.memberEdit10=i=>{
 const p=S.people[i]
 if(!accountAdmin10()||!p||!+i)return
 const options=['Viewer','Developer','Admin',...(S.me.role==='Owner'?['Owner']:[])]
 openWork10('users',p.name,esc(p.email),pickFlow10('memberLevel10','Workspace role',options,p.role,'memberLevel10')+`<p id="memberHint10">${esc(accessLevels10[p.role])}</p>`+noteFlow10('shield','This changes access only in '+esc(S.workspace.name)+'. Other workspaces keep their current settings.'),adminButton10('dropMember10','Remove member',i)+primary10('setMember10','Save role',i,'check'))
}
INPUT.memberLevel10=v=>{$('#memberHint10').textContent=accessLevels10[v]}
ACT.setMember10=i=>{
 const p=S.people[i],role=$('#memberLevel10').value
 const apply=()=>{p.role=role;finishAccess10('set workspace role to '+role,p.name)}
 if(role==='Owner')confirmAccess10('Grant owner access?',p.name,'An owner can change or delete this workspace. Other members keep their roles.','Grant access',apply)
 else apply()
}
ACT.dropMember10=i=>{
 const p=S.people[i]
 if(!+i||!p)return
 confirmAccess10('Remove workspace access?',p.name,'They will lose access to this workspace. Their account, apps and other workspaces stay intact.','Remove member',()=>{
  S.people.splice(i,1)
  const person=access10.accounts.find(x=>x.email===p.email)
  if(person)person.count--
  finishAccess10('removed a workspace member',p.name)
 },adminButton10('memberEdit10','Back',i,'left'),true)
}
