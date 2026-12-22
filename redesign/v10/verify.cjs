// Exercise V10 with real text measurements and mock actions in offline Chrome.
const assert=require('node:assert/strict')
const {chromium}=require('./browser-test.cjs')
const url=require('node:url').pathToFileURL(__dirname+'/'+(process.argv[2]||'index.html')).href
async function run(){
 const browser=await chromium.launch({channel:'chrome'})
 try{
  const p=await browser.newPage({offline:true,viewport:{width:1280,height:850}})
  p.setDefaultTimeout(3500)
  const errors=[]
  p.on('pageerror',e=>errors.push(e.message))
  p.on('console',e=>{if(e.type()==='error')errors.push(e.text())})
  const click=s=>p.locator(s).first().click()
  const go=async route=>{
   await p.goto(url+'#/'+route)
   await p.evaluate(()=>new Promise(r=>requestAnimationFrame(()=>requestAnimationFrame(r))))
   assert.deepEqual(errors,[])
   assert.ok(!(await p.locator('main').innerText()).includes('could not be drawn'))
  }
  await go('')
  await click('.ask8')
  await p.locator('body.ai-open').waitFor()
  await p.evaluate(()=>{S.workspace.name='Krafty Sprouts Media Production Workspace';render()})
  await p.locator('.ask8').click({trial:true,timeout:1500})
  await p.keyboard.press('Escape')
  await click('[data-act=customize81]')
  await click('[data-act=toggle81][data-a=servers]')
  await p.keyboard.press('Escape')
  assert.equal(await p.locator('.fleet8').count(),0)
  await click('[data-act=customize81]')
  await click('[data-act=reset81]')
  await p.keyboard.press('Escape')
  await click('[data-act=layout8][data-a=cards]')
  await click('.cards81 a[href="#/app/telema"]')
  await click('[data-act=pick81][data-a="worker"]')
  await p.locator('.part81').getByText('Worker',{exact:true}).first().waitFor()
  await go('server/apps-01')
  await p.locator('#copies81').fill('80')
  assert.match(await p.locator('#estimate81').innerText(),/short|exceed|more/i)
  await go('deploy/d-3118')
  await click('[data-act=stage81][data-a="1"]')
  assert.match(await p.locator('.console81').innerText(),/heap limit/i)
  await click('[data-act=retry81]')
  await p.locator('.pipeline81 .active81').first().waitFor()
  await go('app/telema/metrics')
  await click('[data-act=focus81]')
  await p.locator('#find81').fill('memory')
  await click('[data-act=save81]')
  await p.locator('[data-act=recall81]').first().waitFor()
  await click('[data-act=inspect81]')
  await p.locator('dialog[open]').waitFor()
  await p.keyboard.press('Escape')
  await p.setViewportSize({width:375,height:810})
  await click('[data-act=tabs81]')
  await click('dialog a[href="#/app/telema/logs"]')
  await p.waitForURL(url+'#/app/telema/logs')
  await go('addresses')
  await p.locator('#hosts81').fill('searchtura')
  await click('.host81')
  await p.locator('.pdetail [data-act=certFix]').waitFor()
  await go('backups')
  await click('.backup81 [data-act=bkNow]')
  await p.locator('.backup81 progress').first().waitFor()
  await go('settings')
  await click('.settings81 [href="#/settings/people"]')
  await p.locator('#ws7-invite').waitFor()
  assert.ok(await p.evaluate(()=>document.querySelector('#ws7-invite').getBoundingClientRect().height)<=48,'Invitation field should stay one line high')
  await go('app/telema')
  // A simulated deployment can finish before the asynchronous toggle event.
  assert.deepEqual(await p.evaluate(()=>[true,false].map(()=>{
    document.querySelector('.fold81 summary').click()
    render()
    return document.querySelector('.fold81').open
  })),[true,false],'An immediate refresh lost the open or closed state')
  await click('.fold81 summary')
  await p.locator('.fold81[open]').waitFor()
  await p.evaluate(()=>render())
  assert.ok(await p.locator('.fold81').evaluate(e=>e.open),'An unrelated refresh closed Copies and previews')
  await click('.fold81 [data-act=addEnv]')
  await p.locator('.fold81[open]').waitFor()
  await go('')
  await click('[data-act=incident8][data-a=p-oom]')
  assert.ok(await p.locator('dialog[open]').evaluate(el=>el.scrollWidth<=el.clientWidth+1))
  await click('dialog [data-act=investigate81]')
  await p.locator('.diagnostics81 .window81').waitFor()
  assert.match(await p.locator('.stream81').innerText(),/memory limit reached/)
  await p.evaluate(()=>{
    appOf('telema').parts[0].name='productionworker'.repeat(5)
    S.addresses[0].host='preview'.repeat(8)+'.example.com'
    W.hosts81=''
  })
  for(const width of [320,375,768,1024,1280,1440]){
   await p.setViewportSize({width,height:810})
   await p.evaluate(w=>{
    appOf('telema').name='kraftysprouts-production-worker-01'
    srvOf('apps-01').name='production-europe-helsinki-apps-01'
    S.ai.open=w===1024||w===1280
    S.ui.menu=null
    render()
   },width)
   for(const path of ['','apps','servers','app/telema','server/apps-01','deploy/d-3118','app/telema/logs','app/telema/metrics','alerts','activity','backups','addresses','app/telema/settings','settings','settings/people']){
    await go(path)
    const bad=await p.evaluate(()=>{
      const faults=[]
      // Connectors span adjacent steps. Measure the whole strip and the individual labels.
      for(const el of document.querySelectorAll('#top,#scroll,.panel8,.part81,.pipeline81,.step81 b,.step81 small,.log81,.app-head,.projection81,.title8,.cards81,.node81,.console81,.map81,.numbers81,.row8,.perf8,.incident81,.settings81,.backup81,.host81,.tabs,.s7-card,.sline .sl,.s7-t,.sline .sv')){
       if(el.clientWidth && el.scrollWidth>el.clientWidth+2)faults.push([el.className,el.scrollWidth-el.clientWidth])
      }
      const boxes=[...document.querySelectorAll('.node81')].map(e=>e.getBoundingClientRect())
      boxes.forEach((a,i)=>boxes.slice(i+1).forEach(b=>{if(a.x<b.right&&a.right>b.x&&a.y<b.bottom&&a.bottom>b.y)faults.push('map overlap')}))
      return faults
    })
    assert.deepEqual(bad,[],width+' '+path+' '+JSON.stringify(bad))
   }
  }
  assert.deepEqual(errors,[])
  console.log('Passed core and secondary workflows, long names, assistant and 90 responsive route checks.')
 }finally{await browser.close()}
}
run().catch(e=>{console.error(e);process.exitCode=1})
