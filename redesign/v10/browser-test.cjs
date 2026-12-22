// Test-only dependency. Prefer a local install, then use the repository's existing test tooling.
const {resolve}=require('node:path')
const pw=require(require.resolve('playwright-core',{paths:[__dirname,resolve(__dirname,'../../web')]}))
// Chrome where it is installed; else CHROMIUM=<path>, or the Chromium Playwright downloaded.
const {existsSync,readdirSync}=require('node:fs')
const {homedir}=require('node:os')
function downloaded(){
  const root=resolve(homedir(),'.cache/ms-playwright')
  if(!existsSync(root))return
  for(const dir of readdirSync(root).filter(d=>/^chromium/.test(d)).sort().reverse())
    for(const file of ['chrome-linux/chrome','chrome-linux64/chrome','chrome-linux/headless_shell','chrome-headless-shell-linux64/chrome-headless-shell'])
      if(existsSync(resolve(root,dir,file)))return resolve(root,dir,file)
}
const executablePath=process.env.CHROMIUM||(process.platform==='linux'?downloaded():undefined)
module.exports={...pw,chromium:{launch:o=>pw.chromium.launch(executablePath?{...o,channel:undefined,executablePath}:o)}}
