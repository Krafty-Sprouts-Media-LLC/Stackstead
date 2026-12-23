// Sample-only account screens. No credentials leave the page or enter browser storage.
const gateNames10=['signin','forgot','reset','setup','invite']
const gate10={returnPath:'',sample:'preview@example.com'}
function gatePoster10(){
 const points=[[102,107],[474,108],[96,324],[480,325],[288,44],[288,385]]
 return `<svg class="gateArt10" viewBox="0 0 576 430" aria-hidden="true">
 <defs><linearGradient id="gateLayer10" x2=".8" y2="1"><stop stop-color="#dad3ff"/><stop offset=".55" stop-color="#9684ff"/><stop offset="1" stop-color="#6240ed"/></linearGradient>
 <radialGradient id="gateGlow10"><stop stop-color="#9b8bff" stop-opacity=".66"/><stop offset="1" stop-color="#6448f0" stop-opacity="0"/></radialGradient></defs>
 <ellipse cx="288" cy="226" rx="268" ry="192" fill="url(#gateGlow10)"/>
 ${points.map(([x,y],i)=>`<path d="M288 218 L${x} ${y}" stroke="#9e91ef" stroke-opacity=".6" stroke-width="1.5" />
 <path class="gatePulse10" d="M288 218 L${x} ${y}" stroke="#ded7ff" stroke-width="4" stroke-linecap="round" stroke-dasharray="2 225" style="animation-delay:-${i*.64}s"/>
 <g transform="translate(${x} ${y})"><path d="M-35 0 0 -19 35 0v8L0 27-35 8Z" fill="#5b4cca" stroke="#aea4ff"/><path d="M-35 0 0 -19 35 0 0 19Z" fill="#9586ff"/><circle r="6" fill="#eeeaff"/></g>`).join('')}
 ${[255,216,177].map((y,i)=>`<g transform="translate(288 ${y})"><path d="M-106 0 0 -56 106 0V12L0 68-106 12Z" fill="#5535b7" stroke="#a18aff"/><path d="M-106 0 0 -56 106 0 0 56Z" fill="url(#gateLayer10)" stroke="#ddd5ff" stroke-width="1.8"/><path d="M0 56 106 0V12L0 68Z" fill="#4224be"/>${i===2?'<path d="M-38 0 0 -20 38 0 0 20Z" fill="#f8f6ff"/>':''}</g>`).join('')}
 </svg>`
}
function gateField10(id,label,type,value='',hint=''){
 return `<label class="gateLabel10">${label}<span><input id="${id}" type="${type}" aria-label="${label}" class="input" autocomplete="off" value="${esc(value)}" ${id==='otp10'?'inputmode="numeric" maxlength="6" placeholder="000000"':''} ${id==='email10'&&R.name==='invite'?'readonly':''}>${type==='password'?`<button type="button" data-act="showGate10" aria-label="Show sample password">${ic('eye','sm')}</button>`:''}</span>${hint?`<small>${esc(hint)}</small>`:''}</label>`
}
function accessPage10(r){
 const path=r.name+(r.id?'/'+r.id:'')
 const kind=path.startsWith('reset/')?'reset':path.startsWith('invite/')?'invite':path
 const email=gateField10('email10','Email','email',kind==='invite'?'ada@example.com':gate10.sample)
 const secret=gateField10('samplePass10',kind==='signin'||kind.startsWith('signin/')?'Password':'New password','password','sample-only-1234')
 const link=(route,text)=>`<a class="link" href="#/${route}">${text}</a>`
 const back=link('signin','Back to sign in')
 const basic=email+secret
 const reset=link('forgot','Forgot your password?')
 const screens={
 signin:['Sign in','Continue to your Stackstead workspace.',basic,'Sign in',reset],
 'signin/wrong':['Try signing in again','The email or password did not match. Two attempts remain before a 15-minute pause.',basic,'Try again',reset],
 'signin/code':['Two-step verification','Enter the six-digit code from your authenticator app.',gateField10('otp10','Verification code','text','','Use 482916 for this preview.')+'<p>Lost your device? Ask an instance admin to reset two-step sign-in.</p>','Verify and continue',back],
 'signin/ended':['Session expired','Sign in again to return to Teme’s variables. Your saved changes are intact.',basic,'Sign in and return',reset],
 'signin/stopped':['Access paused','Your account is paused. Your apps are still running. Ask your instance admin to restore access.',facts10([['Instance admin','Kingsley Felix'],['Workspace',S.workspace.name]]),'',link('signin','Use another account')],
 forgot:['Reset your password','We’ll show how a one-time recovery link works.',email,'Send recovery link',back],
 'forgot/sent':['Check your inbox','If this address has an account, a reset link would arrive by email. No email is sent in this preview.',noteFlow10('mail','Preview the link below to continue.'),'Open sample link',back],
 'forgot/nomail':['Email is unavailable','Your account is intact. Ask the instance admin for a one-time password reset link.',noteFlow10('key','An admin can issue a link from People and access.'),'',back],
 reset:['Choose a new password','Use at least 12 characters for this account.',secret,'Save password',back],
 setup:['Set up Stackstead','Create the first workspace and its owner account. The setup link can only be used once.',gateField10('workspace10','Workspace name','text',S.workspace.name)+basic,'Create workspace',back],
 invite:['Join '+S.workspace.name,'Kingsley Felix invited you to join as a developer.',facts10([['Apps','Teme and Telema'],['Access','Deploy, change apps, read logs and open app terminals'],['Restricted','People, servers and integrations']])+basic,'Accept invitation',link('signin','Already a member? Sign in')]
 }
 const [title,desc,fields,submit,extra]=screens[kind]||screens.signin
 return `<div class="gate10"><aside><a href="#/" class="gateLogo10">${brand8}Stackstead</a>
 <div class="gateCenter10">${gatePoster10()}<h2>${kind==='invite'?'One workspace for your team.':'Your apps, on your servers.'}</h2><p>Deploy, monitor and recover your services from one place.</p></div>
 <div class="gateBase10">${ic('shield','sm')} control.kraftysprouts.app</div></aside>
 <div class="gateRight10"><header><a class="gateLogo10" href="#/">${brand8}Stackstead</a>${galleryButton10()}<button class="tool8" aria-label="Switch theme" data-act="gateTheme10">${ic(S.ui.theme==='dark'?'sun':'moon')}</button></header>
 <div class="gateForm10" data-screen="${esc(kind)}">
 <div class="gateMark10">${ic(kind==='invite'?'users':kind==='setup'?'layers':kind==='forgot/sent'?'mail':'lock','lg')}</div>
 <h1>${esc(title)}</h1><p>${esc(desc)}</p>
 ${fields}<p id="gateProblem10" tabindex="-1" role="alert" hidden></p>
 ${submit?primary10('submitGate10',submit,'','arrow'):''}${extra}
 </div>
 <footer>Offline preview · Use sample details only. <a class="link" href="#/">Open dashboard</a></footer></div></div>`
}
for(const key of gateNames10)VIEWS[key]=accessPage10
ACT.gateTheme10=()=>{ACT.theme();const b=$('[data-act=gateTheme10]');b.innerHTML=ic(S.ui.theme==='dark'?'sun':'moon')}
ACT.showGate10=(_,b)=>{
 const field=$('#samplePass10'),show=field.type==='password'
 field.type=show?'text':'password';b.innerHTML=ic(show?'eyeoff':'eye','sm')
 b.setAttribute('aria-label',(show?'Hide':'Show')+' sample password')
}
ACT.submitGate10=()=>{
 const k=$('.gateForm10').dataset.screen
 const problem=t=>{const el=$('#gateProblem10');el.textContent=t;el.hidden=false;el.focus()}
 if($('#workspace10')&&!$('#workspace10').value.trim())return problem('Give the workspace a name to continue.')
 if($('#email10')&&(!$('#email10').value||!$('#email10').checkValidity()))return problem('Enter an email address for the preview.')
 if($('#samplePass10')&&$('#samplePass10').value.length<12)return problem('Use at least 12 characters for the sample password.')
 if(k==='signin/code'){
  if($('#otp10').value!=='482916')return problem('That code did not match. Use the six-digit sample above.')
  const path=gate10.returnPath;gate10.returnPath='';go(path);return
 }
 if(k==='forgot')return go('forgot/sent')
 if(k==='forgot/sent')return go('reset/k7q')
 if(k==='reset'){go('signin');return}
 if(k==='invite')return go('apps')
 if(k==='setup'){S.workspace.name=$('#workspace10').value.trim().slice(0,50);return go('new/server')}
 gate10.returnPath=k==='signin/ended'?'app/teme/variables':''
 go('signin/code')
}
document.addEventListener('keydown',e=>{if(e.key==='Enter'&&e.target.matches('.gateForm10 input')){e.preventDefault();ACT.submitGate10()}})
const defaultChrome10=chrome
chrome=function(){
 defaultChrome10()
 const gate=gateNames10.includes(R.name)
 for(const id of ['side','top'])document.getElementById(id).inert=gate||(id==='side'&&phone82.matches&&!S.ui.navOpen)
 if(gate)document.title=($('.gateForm10 h1')?.textContent||'Sign in')+' · Stackstead'
}
const gh10={picked:new Set(S.repos.slice(0,4).map(x=>x.id))}
VIEWS.github=r=>{
 const status=GH_ENDS.some(([id])=>id===r.id)?r.id:'added'
 const [title,desc]={
 made:['GitHub app created','Stackstead can now request access to selected repositories. Choose the account that owns your code.'],
 added:['GitHub connected','iamkingsleyf has granted access to the repositories below.'],
 waiting:['Approval pending','An organisation owner needs to approve the request. Existing connections and deployments are unchanged.'],
 failed:['Connection incomplete','No repository access was added. Check the callback address and try again.']
 }[status]
 const selected=S.repos.filter(x=>gh10.picked.has(x.id))
 return `<div class="reviewShell10 gitScreen10"><a class="link" href="#/settings/git">${ic('left','sm')} Git connections</a>
 <div class="gitLink10">${brand8}<span></span>${ic('github','lg')}</div>
 <h1>${title}</h1><p>${desc}</p>
 <section class="panel8"><header><h2>${status==='added'?'Repository access':'Connection details'}</h2>${status==='added'?button10('repoAccess10','Change access','','sm','sliders'):''}</header>
 ${status==='added'?selected.map(x=>`<div class="gitRepo10">${ic('github','sm')}<strong>${esc(x.full)}</strong>${badge8('ok','Connected')}</div>`).join(''):facts10(status==='failed'?[['Control server','control.kraftysprouts.app'],['Check','HTTPS and GitHub callback URL']]:status==='waiting'?[['Organisation','Krafty Sprouts Media'],['Requested access','Selected repositories']]:[['GitHub app','stackstead-kraftysprouts'],['Read','Code and commit checks'],['Write','Checks and deployments'],['Excluded','Issues and organisation settings']])}
 </section><div class="gitActions10"><a class="btn" href="#/settings/git">Git settings</a>
 ${status==='added'?'<a class="btn primary" href="#/new/app">Add an app</a>':primary10('repoAccess10',status==='made'?'Add an account':status==='waiting'?'Review request':'Try again','','github')}</div>
 <small>Simulated GitHub permissions · No external access</small></div>`
}
ACT.repoAccess10=()=>openWork10('github','Select repositories','GitHub preview',S.repos.map(x=>`<label class="repoLine10"><input type="checkbox" value="${x.id}" ${gh10.picked.has(x.id)?'checked':''}>${esc(x.full)}</label>`).join(''),close10()+primary10('saveRepo10','Preview access','','check'))
ACT.saveRepo10=()=>{
 const selected=$$('.repoLine10 input:checked')
 if(!selected.length)return problem10('Choose at least one repository to continue.')
 gh10.picked=new Set(Array.from(selected,e=>e.value));work10.close()
 if(R.id==='added')render();else go('github/added')
}
ACT.ghAdd=ACT.ghChange=ACT.repoAccess10

// Invitations are local to this preview. A pending invitation never grants membership.
const pendingPeople10=[]
const accessLevels10={
 Viewer:'Can view apps and their status.',
 Developer:'Can deploy apps and read logs.',
 Admin:'Can manage the workspace, except for deleting it.',
 Owner:'Has full access, including deleting the workspace.'
}
people7=()=>{
 const list=S.people.concat(pendingPeople10)
 return `<div class="members10">
 <section class="memberInvite10">
 <h3>Invite a teammate</h3>
 <div class="memberForm10"><label>Email address<input class="input" type="email" placeholder="name@example.com" autocomplete="off" id="ws7-invite" data-enter="invitePerson10"></label>
 <label>Role<select class="input" id="ws7-role" data-ch="inviteRole10">${['Developer','Viewer','Admin'].map(r=>`<option>${r}</option>`).join('')}</select></label>
 ${primary10('previewInvite10','Invite','','plus')}</div>
 <p id="memberRole10">${accessLevels10.Developer}</p><p id="inviteError10" hidden role="alert"></p>
 <small>Offline preview · Invitations stay in this tab. No email is sent.</small></section>
 <section class="memberList10">
 <header><h3>Members ${amount8(S.people.length)}${pendingPeople10.length?' · '+pendingPeople10.length+' pending':''}</h3>
 <label>${ic('search','sm')}<input type="search" id="personFind10" data-in="filterPeople10" class="input" placeholder="Find a person or role" aria-label="Find a person or role"></label></header>
 ${list.map((p,i)=>`<div class="memberLine10" data-person10="${esc([p.name,p.email,p.role].join(' ').toLowerCase())}" ${p.pending?'data-pending10':''}>
 <span class="avatar">${p.pending?ic('mail','sm'):esc(p.name.split(' ').map(n=>n[0]).join('').slice(0,2))}</span>
 <div><b>${esc(p.name)}</b><small>${esc(p.email)}</small></div>
 <span data-tip="${esc(accessLevels10[p.role]||'')}">${esc(p.role)}</span>
 ${p.pending?button10('withdraw10','Withdraw',i-S.people.length,'sm'):badge8(p.twoStep?'ok':'warn',p.twoStep?'Two-step on':'Two-step off')}</div>`).join('')}
 <p id="noMember10" hidden>No matches. Try another name, email address or role.</p>
 <details><summary>Compare roles</summary>${Object.entries(accessLevels10).map(([k,v])=>`<p><b>${k}</b> · ${v}</p>`).join('')}</details></section></div>`
}
INPUT.inviteRole10=v=>{$('#memberRole10').textContent=accessLevels10[v]}
ACT.previewInvite10=()=>{
 const field=$('#ws7-invite'),email=field.value.trim().toLowerCase(),role=$('#ws7-role').value
 const problem=!email||!field.validity.valid?'Enter a valid sample email address.':
 S.people.concat(pendingPeople10).some(p=>p.email.toLowerCase()===email)?'This person is already listed. Check members and pending invitations.':''
 if(problem){
  const msg=$('#inviteError10');msg.textContent=problem;msg.hidden=false;field.focus();return
 }
 pendingPeople10.unshift({name:'Invitation pending',email,role,pending:true});render()
}
ENTER.invitePerson10=ACT.previewInvite10
ACT.withdraw10=index=>{pendingPeople10.splice(Number(index),1);render()}
INPUT.filterPeople10=q=>{
 for(const el of $$('[data-person10]'))el.hidden=!el.dataset.person10.includes(q.trim().toLowerCase())
 $('#noMember10').hidden=!!$('[data-person10]:not([hidden])')
}
