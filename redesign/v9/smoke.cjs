// Exercise the offline prototype against the repository's browser test dependency.
const assert = require('node:assert/strict')
const { pathToFileURL } = require('node:url')
const { chromium } = require('../../web/node_modules/playwright-core')
const url = pathToFileURL(__dirname + '/' + (process.argv[2] || 'index.html')).href

async function verify() {
  const browser = await chromium.launch({channel: 'chrome'})
  try {
    const page = await browser.newPage({viewport:{width:1440,height:960}, offline:true})
    page.setDefaultTimeout(3000)
    const errors = []
    page.on('pageerror', e => errors.push(e.message))
    page.on('console', m => {if (m.type()==='error') errors.push(m.text())})
    const click = selector => page.locator(selector).first().click()
    const check = async () => {
      assert.deepEqual(errors, [])
      assert.equal(await page.locator('main').getByText('This screen could not be drawn.').count(), 0)
      assert.ok(await page.locator('main').evaluate(el => el.innerText.length > 45))
      assert.ok(await page.locator('#scroll').evaluate(el => el.scrollWidth <= el.clientWidth+1), page.url())
    }
    await page.goto(url)
    await check()
    await page.locator('.plot8').press('Home')
    assert.equal(await page.locator('.plot8').getAttribute('aria-valuenow'),'0')
    await click('[data-act="pins8"]')
    await click('dialog [data-a="beleteye"]')
    await page.keyboard.press('Escape')
    await page.locator('#side a[href="#/app/beleteye"]').waitFor()
    await click('[data-act="metric8"][data-a="1"]')
    await click('[data-act="range8"][data-a="7d"]')
    assert.match(await page.locator('.plot8').getAttribute('aria-label'), /Response time/)
    await click('[data-act="incident8"][data-a="p-disk"]')
    await click('dialog [data-act="cleanDisk"]')
    assert.equal(await page.locator('.queue8 [data-act="incident8"]').count(), 2)
    await click('.queue8 a[href="#/alerts"]')
    await click('[data-act="alertFilter8"][data-a="resolved"]')
    await page.getByText('Freed 9.4 GB.',{exact:false}).first().waitFor()
    await click('#side a[href="#/activity"]')
    await page.locator('#eventSearch8').fill('cleared old images')
    assert.equal(await page.locator('.journal8 article').count(),1)
    await click('#side a[href="#/"]')
    await click('[data-act="layout8"][data-a="map"]')
    await click('.map8 a[href="#/app/telema"]')
    await page.waitForURL(url+'#/app/telema')
    await click('a[href="#/app/telema/logs"]')
    await check()
    await page.keyboard.press('Control+k')
    await page.locator('#layer input').waitFor()
    await page.keyboard.press('Escape')
    await click('[data-act="theme"]')
    assert.equal(await page.locator('html').getAttribute('data-theme'),'dark')
    for (const width of [1440,390]) {
      await page.setViewportSize({width,height:850})
      for (const path of ['','apps','servers','server/apps-01','server/control-01','alerts','deployments','deploy/d-3118','backups','addresses','activity','settings','new/app','new/server','app/teme/files', ...['','/logs','/metrics','/settings','/deployments','/variables','/domains','/terminal'].map(t=>'app/telema'+t)]) {
        await page.goto(url+'#/'+path)
        await page.waitForFunction(hash => location.hash===hash, '#/'+path)
        await page.evaluate(()=>new Promise(done=>requestAnimationFrame(()=>requestAnimationFrame(()=>done()))))
        await check()
      }
    }
    await click('#top [data-act="nav"]')
    await click('#side a[href="#/"]')
    await page.locator('.queue8').waitFor()
    console.log('Passed offline desktop and phone navigation, chart, map, alert, search and theme checks.')
  } finally {await browser.close()}
}
verify().catch(err=>{console.error(err);process.exitCode=1})
