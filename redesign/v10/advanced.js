// Add-app settings shared with the build, service and migration views.
function buildServer10(a){
 if(a.build10!=='server')return 'github'
 if(srvOf(a.server)?.vcpu>1)return 'here'
 return hosts().find(h=>h.vcpu>1)?.id||'here'
}
INPUT.build10=v=>{S.add.build10=v;render();$('#build10')?.focus({preventScroll:true})}
INPUT.release10=v=>{S.add.release10=v;drawSummary()}
INPUT.optional10=(v,el)=>{S.add.vals[el.dataset.k]=v}
INPUT.routeTarget10=v=>{S.add.routeTarget10=v;delete S.add.exposedPort10;render()}
INPUT.exposedPort10=v=>{S.add.exposedPort10=v;drawSummary()}
function targetPart10(a=S.add){
 const parts=(a.custom||READS[a.repo]).parts
 return parts.find(p=>p.id===a.routeTarget10)||parts.find(p=>p.public)
}
function appPort10(){
 const p=targetPart10()
 return S.add.exposedPort10??p?.port??(S.add.repo==='imagepressor'?8080:3000)
}
function addressTarget10(){
 const a=S.add,candidates=chosenRead().parts.filter(p=>['web','worker'].includes(p.kind))
 if(a.addr==='none'||!targetPart10())return ''
 return `<div class="pairFlow10">
 ${candidates.length>1?pickFlow10('routeTarget10','Service to open',candidates.map(p=>[p.id,p.name]),targetPart10().id,'routeTarget10'):''}
 <label class="inputFlow10">Listening port<input id="exposedPort10" class="input" type="number" min="1" max="65535" data-in="exposedPort10" value="${esc(appPort10())}"></label></div>`
}
function optional10(rd){
 return rd.vars.filter(v=>v.to==='empty').map(v=>`<label>${esc(v.k)} · Optional<small>${esc(v.note)}</small><input id="extra-${v.k}" class="input" type="password" autocomplete="new-password" data-k="${v.k}" data-in="optional10" placeholder="Leave empty or enter a sample value" value="${esc(S.add.vals[v.k]||'')}"></label>`).join('')
}
function extraSettings10(rd){
 const a=S.add
 let out=''
 if(a.source==='gh'){
  const via=buildServer10(a)
  out+=block10('hammer','Build and release',
    pickFlow10('build10','Where to build',[['github','On GitHub'],['server','On a server']],a.build10||'github','build10')+
    `<p class="note10">${via==='github'?'GitHub builds the image. Your server only runs it.':via==='here'?'Build on the selected server before each deployment.':'This server has one CPU. The build runs on '+esc(via)+'.'}</p>
    <label class="inputFlow10">Release command · Optional<input id="release10" data-in="release10" value="${esc(a.release10)}" class="input mono" placeholder="npm run migrate"><small>Runs once before the new version receives traffic. The preview never executes commands.</small></label>
    <div class="toggleFlow10"><span><b>Wait for GitHub checks</b><small>Only deploy once the repository checks pass.</small></span>${sw(a.checks10!==false,'checkBuild10','','Wait for GitHub checks')}</div>`)
 }
 if(a.source==='image'){
  const tag=rd.image.split('/').at(-1).split(':')[1]||''
  const match=tag.match(/^v?(\d+)(?:\.\d+){0,2}$/)
  out+=block10('refresh','Image updates',match?`<div class="toggleFlow10"><span><b>Follow version ${match[1]}.x</b><small>Preview new releases in the same major version.</small></span>${sw(a.watch10,'addFlag','watch10','Follow image updates')}</div>`:`<p>Deploy manually. Use a numeric version tag to follow new releases.</p>`)
 }
 if(rd.parts.some(p=>p.kind==='db')){
  out+=block10('database','Starting data',segHTML('data10',[['empty','Start empty'],['dokploy','Bring from Dokploy']],a.data10||'empty','sm')+`<p class="note10">${a.data10==='dokploy'?'Pair databases and compare the copies before starting the app.':'Create the database on the selected server.'}</p>`)
 }
 return out
}
ACT.checkBuild10=()=>{S.add.checks10=S.add.checks10===false;render()}
ACT.data10=v=>{S.add.data10=v;render();$('[data-act=data10][aria-pressed=true]')?.focus({preventScroll:true})}
ACT.pair10=()=>{
 if(blocker10())return ACT.addFocusNeed()
 const a=S.add
 const draft={...a,vals:{},compose:'',dep:null}
 createMove10({name:nameOf(),project:a.repo,from:'dokploy.example.com',to:a.server,draft})
}
