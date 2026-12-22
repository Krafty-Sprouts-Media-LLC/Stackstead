// What the drawing must not say, and what it must not have lost (#2090, #2091).
const assert=require('node:assert/strict')
const {chromium}=require('./browser-test.cjs')
const url=require('node:url').pathToFileURL(__dirname+'/'+(process.argv[2]||'index.html')).href
async function run(){
 const b=await chromium.launch({channel:'chrome'})
 try{
  const p=await b.newPage({offline:true,viewport:{width:1440,height:900}})
  const errors=[];p.on('pageerror',e=>errors.push(e.message))
  const go=async(r,q='?now=1')=>{await p.goto(url+q+'#/'+r);await p.waitForTimeout(60);return p.innerText('body')}
  await go('')
  // The memory rule (#2050): room is measured, and a limit is only a ceiling.
  const sums=await p.evaluate(()=>hosts().map(s=>[freeMb(s),Math.max(0,s.ramMb-usedMb(s)-marginMb(s))]))
  for(const [shown,measured] of sums)assert.equal(shown,measured)
  assert.equal(await p.evaluate(()=>typeof reservedMb),'undefined')
  const routes=await p.evaluate(()=>['','apps','servers','new/app','new/server','activity','backups','settings',...S.servers.flatMap(s=>['server/'+s.id,'server/'+s.id+'/settings']),...S.apps.flatMap(a=>['app/'+a.id,'app/'+a.id+'/settings','app/'+a.id+'/environments'])])
  for(const r of routes){
   const text=await go(r)
   assert.doesNotMatch(text,/set aside|sets aside|after current limits/i,r)
   // Not in Stackstead yet: ?now=1 hides it.
   assert.doesNotMatch(text,/Hetzner|Helsinki|Falkenstein|Nuremberg|Design System|Templates|Start with a template|Change icon|Change logo|Installed last night/,r)
  }
  assert.match(await go('server/apps-01',''),/Hetzner/)
  // A server whose room is short is said, not refused.
  await go('new/app');await p.locator('[data-act=pickRepo]').first().click();await p.locator('[data-act=addServer]').first().waitFor()
  assert.equal(await p.locator('[data-act=addServer]:disabled').count(),0)
  await p.evaluate(()=>{S.add.mem[addParts()[0].id]=1048576;render()});assert.match(await p.locator('#servers10').innerText(),/Tight/)
  assert.equal(await p.evaluate(()=>blocker10()?.[0]==='#servers10'),false)
  // Screens the dashboard has.
  for(const [route,has] of [['server/apps-01/logs',/Helper log/],['server/control-01/logs',/Control server log/],['server/control-01/activity',/updated Stackstead/],['home-empty',/Add your first app/]])assert.match(await go(route),has,route)
  await go('new/app')
  for(const [k,field] of [['image','#image10'],['compose','#compose10']]){await p.locator('[data-act=codeFrom][data-a='+k+']').click();await p.locator(field).waitFor()}
  await go('app/telema/settings');await p.reload();await p.evaluate(()=>ACT.gpOpen());await p.getByText('How new versions arrive').first().waitFor()
  // Words never run under the icon of their field, on any page that has one.
  for(const r of ['','apps','addresses','activity','alerts','backups','new/app','app/telema/variables','app/telema/domains','app/telema/logs','app/telema/settings','settings']){
   await go(r)
   assert.deepEqual(await p.evaluate(()=>[...document.querySelectorAll('input')].filter(i=>{const g=i.parentElement.querySelector(':scope>svg');if(!g||!i.getClientRects().length)return false;const a=g.getBoundingClientRect(),b=i.getBoundingClientRect();return a.left>=b.left&&a.right<=b.right&&a.left<b.left+30&&b.left+parseFloat(getComputedStyle(i).paddingLeft)<a.right+2}).map(i=>i.id||i.placeholder)),[],r)
  }
  // Signing in, GitHub's endings, the first run and Add a server say what the dashboard says.
  for(const [r,has] of [['signin/wrong',/don’t match/],['signin/nomail',/Ask an instance admin/],['signin/code',/Two-step/],['forgot/sent',/a link is on its way/],['reset/used',/cannot be used/],['setup',/Create the admin account/],['invite/account',/Sign in to accept/],['invite/used',/expire after 7 days/],['github/made',/GitHub is connected/],['github/waiting',/Waiting for an owner/],['github/failed',/did not finish/],['server/control-01',/Answers in/]])assert.match(await go(r),has,r)
  assert.doesNotMatch(await go('signin'),/paused|Two more tries/)
  assert.equal(await p.locator('.door11>nav a[href*=stopped]').count(),0)
  await go('new/server');await p.reload();assert.equal(await p.locator('[data-act=joinRole]').count(),0)
  await p.context().grantPermissions(['clipboard-read','clipboard-write'])
  await p.locator('[data-act=joinCopy]').click();await p.getByText('Waiting for apps-03 to call in').waitFor()
  await p.getByText('apps-03 called in.').waitFor({timeout:9000})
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
