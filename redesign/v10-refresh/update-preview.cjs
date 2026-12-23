// Build the independent update proposal without replacing the standard V10 update screen.
const fs=require('node:fs')
const read=file=>fs.readFileSync(require('node:path').join(__dirname,file),'utf8')
const input=read('stackstead-v10.html')
const output=input.replace('#/app/telema/settings"','#/server/control-01/settings/updates"')
 .replace('</head>',()=>'<style>'+read('update.css')+'</style>\n</head>')
 .replace('<script>startWorkspace()</script>',()=>'<script>\n'+read('update.js').replace(/<\/script/gi,'<\\/script')+'\n</script>\n<script>startWorkspace()</script>')
if(!output.includes('id="upScreen10"')||!output.includes('replaceState(null,"","#/server/control-01/settings/updates")'))throw Error('Rebuild the main V10 preview with pack.cjs first.')
fs.writeFileSync(require('node:path').join(__dirname,'update.html'),output)
