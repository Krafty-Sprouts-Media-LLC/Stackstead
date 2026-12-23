// Local migration planner. Keep every source decision in the move and its report.
const move10=id=>movesData().find(m=>m.id===id)
const pendingMove10=repo=>movesData().find(m=>m.draft?.repo===repo&&m.step!==5)
const services10=m=>m.services||[]
const moved10=m=>services10(m).filter(s=>s.state==='switched').length
const left10=m=>services10(m).filter(s=>s.state==='skipped').length
const resolved10=m=>services10(m).length>0&&moved10(m)+left10(m)===services10(m).length
const moveTitle10=m=>m.step===5?'Finished':m.step===1?'Review source':m.step===2?'Check copies':resolved10(m)?'Ready to finish':'Switch services'
const targets10=()=>hosts().map(h=>[h.id,h.name+' · '+fmtMb(freeMb(h))+' free'])
VIEWS.moves=()=>{
 const ms=movesData()
 return `<div class="start10">
 <header class="head10"><div><h1>Dokploy migrations</h1><p>Review a project, check its data and move one service at a time.</p></div>
 ${primary10('moveConnect','Start a move','','plus')}</header>
 <div class="moveGrid10"><div class="surface10 moveList10"><div class="mvTop10"><h2>Projects</h2>${amount8(ms.length)}</div>
 ${ms.map(m=>`<a class="mvRow10" href="#/move/${m.id}"><span class="workIcon10">${ic('dok10')}</span><span><b>${esc(m.name)}</b><small>${esc(m.from)} · ${esc(m.to)}</small></span>
 ${badge8(m.step===5?'ok':'live',moveTitle10(m))}${ic('right','sm')}</a>`).join('')}</div>
 <aside class="surface10 mvInfo10"><h2>How a move works</h2>
 ${[['search','Review','Inspect services and match databases.'],['copy','Verify','Compare row and file counts before switching.'],['route','Switch','Review the DNS records and keep the source available.']].map(([i,n,d])=>`<div class="mvUnit10">${ic(i)}<span><b>${n}</b><small>${d}</small></span></div>`).join('')}
 ${noteFlow10('lock','Offline preview. No Dokploy access or real API key is required.')}</aside></div></div>`
}
ACT.moveConnect=()=>{
 task10={move:true}
 openWork10('dok10','Start a move','Dokploy · Read-only preview',
 pickFlow10('project10','Sample project',[['newsroom','Newsroom'],['store','Storefront']],'newsroom')+
 entry10('sourceHost10','Dokploy address','https://dokploy.example.com')+
 entry10('destination10','Name here','','Use project name')+
 pickFlow10('hostMove10','Destination server',targets10(),hosts()[0].id)+
 noteFlow10('shield','Use an example address. This drawing reads sample data and never requests credentials.'),
 close10()+primary10('moveStart10','Review project','','arrow'))
}
ACT.moveStart10=()=>{
 let from
 try{const u=new URL($('#sourceHost10').value);if(u.protocol!=='https:'||u.username||u.password)throw Error();from=u.host}catch{return problem10('Enter an HTTPS address without credentials.')}
 const project=$('#project10').value,name=$('#destination10').value.trim()||$('#project10').selectedOptions[0].textContent
 if(!/^[\p{L}\d][\p{L}\d _.-]{0,49}$/u.test(name))return problem10('Choose a short name with letters, numbers or spaces.')
 const to=$('#hostMove10').value
 work10.close()
 createMove10({name,project,from,to})
}
function createMove10({name,project,from,to,draft}){
 const id='preview-'+Date.now()
 const parts=draft?.custom?.parts||READS[draft?.repo]?.parts
 const dbs=parts?.filter(p=>p.kind==='db')||[{name:'PostgreSQL',id:'db'}]
 const services=(draft?[targetPart10(draft)].filter(Boolean):[{id:'web',name:'Website'},{id:'api',name:'API'}]).map((p,i)=>({
  name:p.name,domain:draft?(draft.addr==='none'?'Private':draft.addr==='own'?draft.own:draft.repo+'.'+S.workspace.domain):(i?'api.':'')+project+'.example.org',
  temp:p.id+'.'+to+'.example.org',data:i===0,state:'ready'
 }))
 if(!services.length)services.push({name:'Private service',domain:'Private',data:true,state:'ready'})
 const m={id,name,project,from,to,draft,step:1,at:Date.now(),by:S.me.name,services,
  report:services.map(s=>['moves',s.name,s.data?'Switch together with the verified data.':'Check the preview address before switching.']),
  pairs:dbs.map((d,i)=>({target:d.name,source:'db-'+(i+1)})),copied:[]}
 movesData().push(m);log(S.me.name,'started a move for',name,'from '+from)
 go('move/'+id)
}
function moveStage10(m){
 if(m.step===1)return `<h2>Match the databases</h2><p>Choose which source fills each destination. Only the preview copy changes.</p>
 ${m.pairs.map(({target,source},i)=>pickFlow10('pair10-'+i,target,[...m.pairs.map((_,j)=>['db-'+(j+1),m.project+'-db-'+(j+1)]),['empty','Start empty']],source)).join('')}
 <div class="mvBar10">${primary10('moveCheck10','Copy and compare',m.id,'copy')}</div>`
 if(m.step===2)return `<h2>Verify the copy</h2><p>Each sample count must match before its service can switch.</p>
 <div class="trial10"><div><span>Data</span><b>Dokploy</b><b>Stackstead</b></div>${m.copied.map(([name,,count])=>`<div><b>${esc(name)}</b><span>${esc(count)}</span><span>${esc(count)}</span></div>`).join('')}</div>
 <div class="mvBar10">${button10('moveEdit10','Edit matches',m.id)}${primary10('moveReady10','Review switches',m.id,'arrow')}</div>`
 const done=m.step===5
 const services=services10(m)
 return `<div class="mvTop10"><h2>${done?'Final decisions':'Switch services'}</h2>${badge8(done?'ok':'live',moveTitle10(m))}</div>
 ${services.length?`<p>${moved10(m)} switched · ${left10(m)} left on Dokploy · ${services.filter(x=>x.state==='ready').length} undecided</p>
 <div class="mvProgress10">${services.map(s=>`<i class="${s.state}"></i>`).join('')}</div>`:'<p>The source connection has been removed.</p>'}
 ${services.map(s=>{
  const key=m.id+'|'+s.name,sw=s.state==='switched',left=s.state==='skipped'
  const actions=left?button10('moveRestore10','Include again',key,'sm','undo'):sw?s.data?'':Date.now()-s.at<7*DAY?button10('moveBack','Switch back',key,'sm','undo'):'':button10('moveSkip','Leave behind',key,'sm')+button10('moveSwitch','Switch',key,'primary sm','route')
  return `<div class="mvService10"><div class="mvRow10">${ic(left?'pause':sw?'okc':'globe')}<span><b>${esc(s.name)}</b><small>${esc(s.domain)}</small></span>${badge8(left?'mute':sw?'ok':'live',left?'On Dokploy':sw?'Switched':'Ready')}</div>
  ${sw&&s.domain!=='Private'?`<div class="dnsFlow10"><span>A</span><code>${esc(s.domain)}</code>${ic('arrow','sm')}<code>${esc(srvOf(m.to)?.ip||m.to)}</code></div>`:''}
  ${!done?`<small>${left?'Stays on the source with its data.':s.data?'Includes data. A completed switch cannot be reversed here.':sw?'Switch back is available for seven days or until you finish.':'Preview · '+esc(s.temp)}</small><div class="mvBar10">${actions}</div>`:''}</div>`
 }).join('')}
 ${!done&&resolved10(m)?`<div class="mvBar10">${primary10('moveLetGo','Finish migration',m.id,'check')}</div>`:''}
 ${done&&m.created?`<a class="btn primary" href="#/app/${m.created}">Open app ${ic('arrow')}</a>`:''}`
}
VIEWS.move=r=>{
 const m=move10(r.id)
 if(!m)return VIEWS.notfound()
 return `<div class="start10"><a class="backMoves10" href="#/moves">${ic('left','sm')} All migrations</a>
 <div class="head10"><div><h1>${esc(m.name)}</h1><p>${esc(m.from)} to ${esc(m.to)} · Offline preview</p></div>${button10('moveReport','Download report',m.id,'','download')}</div>
 <div class="moveGrid10"><div class="sections10"><section class="surface10 mvInfo10">${moveStage10(m)}</section>
 ${m.report?.length?`<details class="surface10 mvInfo10" ${m.step===1?'open':''}><summary>Source report · ${m.report.length} items</summary>${m.report.map(([type,title,desc])=>`<div class="mvUnit10">${ic(type==='moves'?'okc':type==='behind'?'minus':'info')}<span><b>${esc(title)}</b><small>${esc(desc)}</small></span></div>`).join('')}</details>`:''}
 </div><aside class="surface10 mvInfo10"><h2>Migration progress</h2>
 ${['Connected','Review source','Compare copies','Switch services','Finish'].map((label,i)=>`<div class="mvUnit10 ${i<m.step?'done10':i===m.step?'now10':''}">${ic(i<m.step?'okc':i===m.step?'arrow':'minus')}<b>${label}</b></div>`).join('')}
 ${m.copied?.length?facts10(m.copied.map(([n,size,count])=>[n,size+' · '+count])):''}
 <p class="note10">Started by ${esc(m.by)} · ${esc(when(m.at))}</p></aside></div></div>`
}
ACT.moveCheck10=id=>{
 const m=move10(id),choices=m.pairs.map((_,i)=>$('#pair10-'+i).value)
 const active=choices.filter(v=>v!=='empty')
 if(active.length!==new Set(active).size)return toast('Source selected twice','Choose a different source for each database. No data was copied.','warn')
 m.copied=m.pairs.map((x,i)=>{x.source=choices[i];return [x.target,x.source==='empty'?'Empty':x.source,x.source==='empty'?'0 rows':(96204+i*139).toLocaleString()+' rows']})
 m.step=2;log(S.me.name,'compared data for',m.name);render()
}
ACT.moveEdit10=id=>{move10(id).step=1;render()}
ACT.moveReady10=id=>{move10(id).step=3;render()}
function moveAction10(key,state,title,body,cta){
 const [id,name]=key.split('|'),m=move10(id),s=m.services.find(x=>x.name===name)
 if(m.step!==3||s.data&&s.state==='switched')return
 confirmBox({title:title+' '+s.name+'?',body,cta,run:()=>{
   s.state=state;s.at=Date.now()
   log(S.me.name,cta,s.name,'in '+m.name)
   if(m.draft&&s.data&&state==='switched'&&!m.created){
    const original=S.add
    S.add=m.draft
    S.add.dep={at:Date.now()}
    try{addFinish();m.created=S.add.repo;delete m.draft}finally{S.add=original}
   }
   render()
 }})
}
ACT.moveSkip=k=>moveAction10(k,'skipped','Leave behind','This service and its data stay on Dokploy. You can include it again before finishing.','Leave behind')
ACT.moveRestore10=k=>{const [id,n]=k.split('|'),m=move10(id),s=m.services.find(x=>x.name===n);if(m.step===3&&s.state==='skipped'){s.state='ready';log(S.me.name,'included',s.name,'in '+m.name);render()}}
ACT.moveSwitch=k=>{
 const [id,n]=k.split('|'),s=move10(id).services.find(x=>x.name===n)
 moveAction10(k,'switched','Switch',s.data?'The sample source stops, final changes are copied and counts checked. The app starts here after they match. This data switch cannot be reversed.':'Traffic will point to the new address. The original site stays available for seven days or until you finish.','Switch')
}
ACT.moveBack=k=>moveAction10(k,'ready','Return to Dokploy for','The address will point to the original service again. Writes made here stay here.','Switch back')
ACT.moveLetGo=id=>{
 const m=move10(id)
 if(!resolved10(m))return
 confirmBox({title:'Finish '+m.name+'?',body:`${moved10(m)} switched and ${left10(m)} remain on Dokploy. This closes the preview connection and ends switch-back access. The report stays available.`,
 cta:'Finish',run:()=>{m.step=5;delete m.draft;log(S.me.name,'finished the migration of',m.name);render()}})
}
ACT.moveReport=id=>{
 const m=move10(id)
 fileOut10('migration-'+m.id+'.txt',[m.name+' · Stackstead migration preview',m.from+' to '+m.to,moveTitle10(m),...(m.report||[]).map(r=>r.join(' · ')),...(m.copied||[]).map(r=>r.join(' · ')),...services10(m).map(s=>[s.name,s.domain,s.state].join(' · '))].join('\n'))
}
