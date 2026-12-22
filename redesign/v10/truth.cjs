// What the drawing must not say, and what it must not have lost (#2090, #2091).
const assert=require('node:assert/strict')
const {chromium}=require('./browser-test.cjs')
const url=require('node:url').pathToFileURL(__dirname+'/'+(process.argv[2]||'index.html')).href
async function run(){
 const b=await chromium.launch({channel:'chrome'})
 try{
  const p=await b.newPage({offline:true,viewport:{width:1440,height:900}})
  const errors=[];p.on('pageerror',e=>errors.push(e.message))
  const go=async(r,q='')=>{await p.goto(url+q+'#/'+r);await p.waitForTimeout(60);return p.innerText('body')}
  await go('')
  // The memory rule (#2050): room is measured, and a limit is only a ceiling.
  const sums=await p.evaluate(()=>hosts().map(s=>[freeMb(s),Math.max(0,s.ramMb-usedMb(s)-marginMb(s))]))
  for(const [shown,measured] of sums)assert.equal(shown,measured)
  assert.equal(await p.evaluate(()=>typeof reservedMb),'undefined')
  const routes=await p.evaluate(()=>['','apps','servers','new/app','new/server','activity','backups','settings',...S.servers.flatMap(s=>['server/'+s.id,'server/'+s.id+'/settings']),...S.apps.flatMap(a=>['app/'+a.id,'app/'+a.id+'/settings','app/'+a.id+'/environments'])])
  for(const r of routes){
   const text=await go(r)
   assert.doesNotMatch(text,/set aside|sets aside|after current limits/i,r)
   // Not in Stackstead yet: hidden unless ?later=1.
   assert.doesNotMatch(text,/Hetzner|Helsinki|Falkenstein|Nuremberg|Design System|Change icon|Change logo|Installed last night/,r)
  }
  assert.match(await go('server/apps-01','?later=1'),/Hetzner/)
  // A server whose room is short is said, not refused.
  await go('new/app');await p.locator('[data-act=pickRepo]').first().click();await p.locator('[data-act=addServer]').first().waitFor()
  assert.equal(await p.locator('[data-act=addServer][aria-disabled=true]').count(),0)
  // Screens the dashboard has.
  for(const [route,has] of [['server/apps-01/logs',/Helper log/],['server/control-01/logs',/Control server log/],['server/control-01/activity',/updated Stackstead/],['home-empty',/Add your first app/]])assert.match(await go(route),has,route)
  await go('new/app')
  for(const name of ['An image','A Compose file']){await p.getByRole('button',{name}).click();await p.getByRole('button',{name:'Read it'}).waitFor()}
  await go('app/telema/settings');await p.reload();await p.evaluate(()=>ACT.gpOpen());await p.getByText('How new versions arrive').first().waitFor()
  // Words never run under the icon of their field, on any page that has one.
  for(const r of ['','apps','addresses','activity','alerts','backups','new/app','app/telema/variables','app/telema/domains','app/telema/logs','app/telema/settings','settings']){
   await go(r)
   assert.deepEqual(await p.evaluate(()=>[...document.querySelectorAll('input')].filter(i=>{const g=i.parentElement.querySelector(':scope>svg');if(!g||!i.getClientRects().length)return false;const a=g.getBoundingClientRect(),b=i.getBoundingClientRect();return a.left>=b.left&&a.right<=b.right&&a.left<b.left+30&&b.left+parseFloat(getComputedStyle(i).paddingLeft)<a.right+2}).map(i=>i.id||i.placeholder)),[],r)
  }
  // Add an app, whole: the image and the Compose file read, a database kept as written asks for its files, and deploys.
  await p.reload();await go('new/app')
  await p.locator('[data-act=codeFrom][data-a=compose]').click();await p.locator('[data-act=addTryYaml]').click();await p.locator('#read10').click();await p.locator('#add-sum').waitFor()
  assert.equal(await p.locator('#files10').count(),0)
  await p.locator('[data-ch=addRunBy10][data-a=ch]').selectOption('plain');await p.locator('#files10').waitFor()
  assert.ok(await p.locator('[data-act=addDeploy]').isDisabled())
  await p.locator('[data-ch=addRunBy10][data-a=ch]').selectOption('own')
  await p.locator('[data-act=addDeploy]').click();await p.waitForFunction(()=>S.add.phase==='live',null,{timeout:30000})
  // The handoff's colours are the drawing's, in both themes, and every place it names opens.
  const doc=require('node:fs').readFileSync(__dirname+'/HANDOFF.md','utf8')
  const rows=[...doc.matchAll(/^\| `--[^|]*\| `(#\w+)` \| `(#\w+)` \| `(--[\w-]+)` \|$/gm)]
  assert.ok(rows.length>=20,'the colour table')
  for(const [i,theme] of ['light','dark'].entries()){
   const shown=await p.evaluate(([t,names])=>{if(S.ui.theme!==t)ACT.theme();const c=getComputedStyle(document.documentElement);return names.map(n=>c.getPropertyValue(n).trim())},[theme,rows.map(r=>r[3])])
   const full=c=>c.length===4?'#'+[...c.slice(1)].map(x=>x+x).join(''):c
   rows.forEach((r,n)=>assert.equal(full(r[i+1]),full(shown[n]),theme+' '+r[3]))
  }
  const places=[...new Set([...doc.matchAll(/`#\/([\w/.-]*)`/g)].map(m=>m[1]))]
  assert.ok(places.length>20,'the places')
  for(const r of places){const text=await go(r);assert.doesNotMatch(text,/could not be drawn|Page not found|Nothing here/i,r)}
  assert.deepEqual(errors,[])
  console.log('Checked '+routes.length+' pages: measured memory, nothing Stackstead lacks, no screen lost; '+rows.length+' colours and '+places.length+' places of the handoff.')
 }finally{await b.close()}
}
run().catch(e=>{console.error(e);process.exitCode=1})
