// Rebuild from an isolated folder containing only the editable prototype and its own assets.
const fs=require('node:fs')
const path=require('node:path')
const assert=require('node:assert/strict')
const {execFileSync}=require('node:child_process')
const tmp=fs.mkdtempSync(path.join(require('node:os').tmpdir(),'ss82-source-'))
try{
 for(const name of fs.readdirSync(__dirname)){
   if(!/^(?:core|pack\.cjs|index\.html|flow\.html|[\w.-]+\.(?:css|js|woff2|txt))$/.test(name))continue
   fs.cpSync(path.join(__dirname,name),path.join(tmp,name),{recursive:true})
 }
 for(const file of ['index.html','flow.html']){
   const text=fs.readFileSync(path.join(tmp,file),'utf8')
   for(const [,asset] of text.matchAll(/(?:href|src)="([^"]+)"/g)){
     if(asset.startsWith('data:')||asset.startsWith('#'))continue
     assert.ok(path.resolve(tmp,asset).startsWith(tmp+path.sep),'Asset outside V10 '+asset)
     assert.ok(fs.existsSync(path.join(tmp,asset)),asset)
   }
 }
 execFileSync(process.execPath,['pack.cjs'],{cwd:tmp})
 for(const file of ['database.html','add-app.html','templates.html','stackstead-v10.html','design-system.html','bingegy-map.html','bingegy-orbit.html']){
   const data=fs.readFileSync(path.join(tmp,file),'utf8')
   assert.ok(data===fs.readFileSync(path.join(__dirname,file),'utf8'),'Rebuild '+file)
   assert.doesNotMatch(data,/<script src=|<link rel="stylesheet"|\.\.\/v7\//)
 }
 console.log('Isolated rebuild matched all seven offline files.')
} finally {
 if(path.dirname(tmp)===path.resolve(require('node:os').tmpdir())&&path.basename(tmp).startsWith('ss82-source-'))fs.rmSync(tmp,{recursive:true,force:true})
}
