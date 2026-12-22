// Walk visible routes and check control wiring, basic accessibility and layout offline.
const assert=require('node:assert/strict')
const {chromium}=require('./browser-test.cjs')
const url=require('node:url').pathToFileURL(__dirname+'/'+(process.argv[2]||'index.html')).href
async function run(){
 const b=await chromium.launch({channel:'chrome'})
 try{
 const p=await b.newPage({offline:true})
 const errors=[]
 p.on('pageerror',e=>errors.push(e.message))
 p.on('request',r=>{if(/^https?:|\/v7\//.test(r.url()))errors.push(r.url())})
 await p.goto(url+'#/apps')
 const routes=await p.evaluate(()=>{
   const app=a=>'app/'+a.id
   const server=s=>'server/'+s.id
   return [...new Set(['','apps','servers','deployments','addresses','activity','alerts','backups','design',
     'templates','new/app','new/server','signin','signin/wrong','signin/nomail','signin/code','signin/stopped','signin/ended','forgot','forgot/sent','reset/k7q','reset/used','setup','invite/m3x','invite/account','invite/used','github','github/made','github/waiting','github/failed','moves',
     ...movesData().map(m=>'move/'+m.id),
     ...S.apps.map(app),...S.servers.map(server),
     ...S.deployments.slice(0,3).map(d=>'deploy/'+d.id),
     ...['telema','teme','bingegy'].flatMap(name=>APP_TABS.slice(1).map(([t])=>'app/'+name+'/'+t)),
     ...['apps-01',control().id].flatMap(id=>['terminal','logs',...SETTINGS[srvOf(id).role].map(s=>'settings/'+s.id)].map(t=>'server/'+id+'/'+t)),
     ...SETTINGS.workspace.map(s=>'settings/'+s.id),
     ...['telema','bingegy'].flatMap(name=>s2Targets(appOf(name)).flatMap(t=>SETTINGS[t.scope].map(s=>'app/'+name+'/settings/'+(t.thing.part?t.thing.part.id+':':'')+s.id))),
     'app/telema/settings/files','restore/telema','home-empty','server/'+control().id+'/activity'
    ])]
 })
 const issues=new Map()
 for(const width of [1440,360,820,2180]){
  await p.setViewportSize({width,height:900})
  const res=await p.evaluate(async({routes,width})=>{
   const problems={}
   const add=(k)=>{problems[k]??=location.hash}
   const visible=e=>e.getClientRects().length&&e.offsetWidth
   const named=e=>e.getAttribute('aria-label')||e.getAttribute('aria-labelledby')||e.textContent.trim()||e.closest('label')?.innerText.trim()||e.labels?.length||e.title
   if((width===360||width===2180)!==(S.ui.theme==='dark'))ACT.theme()
   for(const route of routes){
    if(location.hash!=='#/'+route)await new Promise(done=>{window.addEventListener('hashchange',done,{once:true});location.hash='#/'+route})
    const main=document.querySelector('main')
    if(/could not be drawn|Nothing here|Page not found/i.test(main.innerText))add('render '+route)
    for(const [att,table] of [['act',ACT],['ch',INPUT],['in',INPUT],['enter',ENTER]]){
     for(const e of document.querySelectorAll('[data-'+att+']'))if(!table[e.dataset[att]])add(att+' '+e.dataset[att])
    }
    for(const e of document.querySelectorAll('button,a[href],input,textarea,select')){
      if(!visible(e))continue
      const key=e.dataset.act||e.dataset.in||e.dataset.ch||e.className||e.id
      if(!named(e))add('label '+e.tagName+' '+key)
      if(e.matches('button')&&!e.closest('[data-act]')&&!e.disabled&& !e.onclick&&!e.closest('#ds82')&&!e.hasAttribute('data-jump'))add('button '+key+' '+e.innerText.slice(0,22))
      if(e.matches('a[href^="#/"]')&&e.hash.slice(2)&&!VIEWS[e.hash.split('/')[1]])add('unrouted '+e.hash.split('/')[1])
    }
    for(const el of document.querySelectorAll('#scroll,.panel8,.prefhead82,.toolhead82,.architecture81,.orbit82,.identityrow82,.field82,.v7-row,.dm7-row,.ds-card,.pair8,.tab-body,.app-head,.page')){
      if(el.clientWidth&&el.scrollWidth>el.clientWidth+3)add('overflow '+width+' '+el.className)
    }
    if(/^app\/[^/]+$/.test(route)){
      const a=appOf(R.id),map=document.querySelector('.orbit82')
      if(!map){add('missing Orbit '+R.id);continue}
      const actual=[...map.querySelectorAll('.route82')].map(g=>g.dataset.from+'>'+g.dataset.route)
      const expected=a.parts.flatMap(p=>[...(p.reaches||[]).map(k=>p.id+'>'+k),...(p.public?['traffic>'+p.id]:[])])
      if(actual.sort().join('|')!==expected.sort().join('|'))add('wrong routes '+R.id)
      const boxes=[...map.querySelectorAll('[data-key]')].map(e=>e.getBoundingClientRect())
      if(boxes.length!==a.parts.length+Number(a.parts.some(p=>p.public)))add('missing parts '+R.id)
      if(boxes.some((a,i)=>boxes.slice(i+1).some(b=>a.x<b.right&&a.right>b.x&&a.y<b.bottom&&a.bottom>b.y)))add('overlap '+width+' '+R.id)
    }
   }
   return problems
  },{routes,width})
  for(const [k,v] of Object.entries(res))if(!issues.has(k))issues.set(k,v)
  if(width===1440&&issues.size)console.log('Desktop findings',Object.fromEntries(issues))
 }
 if(issues.size)console.log('Findings',Object.fromEntries(issues))
 assert.deepEqual([...new Set(errors)],[])
 assert.equal(issues.size,0)
 console.log('Verified '+routes.length+' routes at four widths with light and dark themes, controls and Orbit connections.')
 }finally{await b.close()}
}
run().catch(e=>{console.error(e);process.exitCode=1})
