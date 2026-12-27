// Offline coverage for shared V10 controls and the component page.
const assert=require('node:assert/strict')
const {chromium}=require('./browser-test.cjs')
const url=file=>require('node:url').pathToFileURL(__dirname+'/'+file).href
async function test(){
 const browser=await chromium.launch({channel:'chrome'})
 try{
 const p=await browser.newPage({offline:true,viewport:{width:1380,height:890}})
 const errors=[]
 p.setDefaultTimeout(2300)
 p.on('pageerror',e=>errors.push(e.message))
 p.on('request',r=>{if(/^https?:/.test(r.url()))errors.push(r.url())})
 const click=s=>p.locator(s).first().click()
 const go=async path=>{await p.goto(url('stackstead-v10.html')+'#/'+path);await p.waitForTimeout(80)}
 const fit=async selectors=>assert.deepEqual(await p.evaluate(s=>Array.from(document.querySelectorAll(s)).filter(x=>x.clientWidth&&x.scrollWidth>x.clientWidth+4).map(x=>[x.className,x.clientWidth,x.scrollWidth]),selectors),[])
 await go('app/bingegy')
 assert.ok(await p.locator('a[href="#/design"]').count(),'Design System navigation')
 await p.locator('.part82').first().hover()
 await p.locator('#tip.show').waitFor()
 await p.keyboard.press('Escape')
 assert.equal(await p.locator('#tip.show').count(),0)
 await click('[href="#/design"]')
 await p.locator('#ds82').waitFor()
 await click('#ds82 [data-act=theme]')
 assert.equal(await p.getAttribute('html','data-theme'),'dark')
 await p.fill('#ds-search','redis')
 await click('#ds-options [data-value=redis]')
 assert.match(await p.innerText('#ds-tags'),/Redis/)
 await p.fill('#ds-email','oops')
 await click('#ds-validate')
 assert.equal(await p.getAttribute('#ds-email','aria-invalid'),'true')
 await click('#ds-menu')
 await click('#ds-more')
 await click('[data-choice=staging]')
 await p.locator('#ds-action-result').getByText(/staging/i).waitFor()
 await click('#ds-next')
 await click('#ds-sort')
 await p.fill('#ds-filter','bingegy')
 assert.equal(await p.locator('#ds-rows tr').count(),1)
 await click('#ds-toast')
 await p.locator('.toast').first().waitFor()
 for(const width of [1440,1024,768,390,320]){
  await p.setViewportSize({width,height:820})
  await fit('#scroll,#ds82,.ds-card,.ds-grid,.ds-bar')
 }
 for(const [route,field] of [['app/telema/settings','#identity-name'],['app/telema/settings/code','main select'],['settings/people','#ws7-role'],['app/telema/variables','#v2-v'],['activity','main select']]){
  await go(route)
  const size=await p.locator(field).first().evaluate(el=>[el.offsetHeight,getComputedStyle(el).borderRadius])
  assert.deepEqual(size,[38,'9px'],route+' '+size)
 }
 assert.deepEqual(errors,[])
 console.log('Passed shared controls, interactive design system and responsive checks.')
 }finally{await browser.close()}
}
test().catch(e=>{console.error(e);process.exitCode=1})

