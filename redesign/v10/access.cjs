// Keyboard and contrast checks for the focusable prototype, including nested and native dialogs.
const assert=require('node:assert/strict')
const {chromium}=require('./browser-test.cjs')
const url=require('node:url').pathToFileURL(__dirname+'/'+(process.argv[2]||'index.html')).href
async function run(){
 const b=await chromium.launch({channel:'chrome'})
 try{
 const p=await b.newPage({offline:true,reducedMotion:'reduce',viewport:{width:1440,height:900}})
 const errors=[]
 p.on('pageerror',e=>errors.push(e.message))
 p.setDefaultTimeout(8000)
 const go=async (r,later='')=>{await p.goto(url+later+'#/'+r);await p.waitForTimeout(100)}
 const key=k=>p.keyboard.press(k)
 const check=async s=>assert.ok(await p.locator(s+':focus').count(),'Expected focus on '+s)
 const start=async s=>{await p.locator(s).first().focus();await key('Enter')}
 await go('app/telema')
 const fails=[]
 for(const theme of ['light','dark']){
   const contrast=await p.evaluate(theme=>{
     if(S.ui.theme!==theme)ACT.theme()
     const style=getComputedStyle(document.documentElement)
     const lum=name=>{
        const hex=style.getPropertyValue('--'+name).trim().slice(1)
        const vals=(hex.length===3?hex.split('').map(s=>s+s):hex.match(/../g)).map(x=>parseInt(x,16)/255)
        return vals.reduce((v,c,i)=>v+[.2126,.7152,.0722][i]*(c<=.04045?c/12.92:((c+.055)/1.055)**2.4),0)
     }
     const report=[]
     for(const [fg,bg] of [['ink','canvas'],['ink-2','bg'],['ink-3','bg'],['ink-3','canvas'],['ink-3','fill'],['brand-ink','brand'],['brand','brand-soft'],['brand','canvas'],['ok-t','ok-soft'],['warn-t','warn-soft'],['bad-t','bad-soft'],['rail-text','rail'],['rail-label','rail']]){
       const a=lum(fg),b=lum(bg)
       const ratio=(Math.max(a,b)+.05)/(Math.min(a,b)+.05)
       if(!(ratio>=4.5))report.push([theme,fg,bg,ratio.toFixed(2)])
     }
     return report
   },theme)
   fails.push(...contrast)
 }
 console.log('Contrast failures',fails)
 await start('.orbit82 [data-key=web]')
 await check('.orbit82 [data-key=web]')
 await start('.org8')
 await check('.orgmenu8 a:first-child')
 await key('ArrowDown');await key('Escape');await check('.org8')
 await start('.search8')
 await check('#pal-input')
 await key('Shift+Tab');await check('.pal-item:last-child')
 await key('Escape');await check('.search8')
 await go('design')
 await start('#ds-confirm')
 await check('.dlg [data-act=closeConfirm]')
 await key('Shift+Tab');await check('#confirm-go')
 await key('Tab');await check('.dlg [data-act=closeConfirm]')
 await key('Escape');await check('#ds-confirm')
 await start('#ds-menu');await key('ArrowDown');await key('ArrowRight')
 await check('[data-choice=staging]')
 await key('Escape');await check('#ds-more')
 await key('Escape');await check('#ds-menu')
 await go('app/telema/settings','?later=1')
 await start('[data-act=editMark82]');await key('Escape')
 await check('[data-act=editMark82]')
 await p.setViewportSize({width:375,height:820})
 await p.waitForFunction(()=>document.querySelector('#side').inert)
 await start('#top [data-act=nav]');await check('#side .back82');await key('Escape')
 await check('#top [data-act=nav]')
 assert.deepEqual(fails,[])
 assert.deepEqual(errors,[])
 console.log('Passed keyboard navigation, focus return and 26 theme contrast checks.')
 }finally{await b.close()}
}
run().catch(e=>{console.error(e);process.exitCode=1})
