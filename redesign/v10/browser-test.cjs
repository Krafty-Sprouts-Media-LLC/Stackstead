// Test-only dependency. Prefer a local install, then use the repository's existing test tooling.
const {resolve}=require('node:path')
module.exports=require(require.resolve('playwright-core',{paths:[__dirname,resolve(__dirname,'../../web')]}))
