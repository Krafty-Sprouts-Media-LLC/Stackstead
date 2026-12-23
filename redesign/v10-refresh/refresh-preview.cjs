// Compile the refreshed screens into an independent, offline V10 dashboard.
const fs=require('node:fs'),path=require('node:path')
const read=f=>fs.readFileSync(path.join(__dirname,f),'utf8')
const scripts=['refresh','refresh-access','refresh-tools','drawers'].map(f=>read(f+'.js')).join('\n')
const html=read('update.html').replace('replaceState(null,"","#/server/control-01/settings/updates")','replaceState(null,"","#/server/apps-01")')
 .replace('</head>',()=>'<style>'+read('refresh.css')+'\n'+read('drawers.css')+'</style></head>')
 .replace('<script>startWorkspace()</script>',()=>'<script>\n'+scripts.replace(/<\/script/gi,'<\\/script')+'\n</script>\n<script>startWorkspace()</script>')
if(!html.includes('replaceState(null,"","#/server/apps-01")')||!html.includes('const refreshRoutes10'))throw Error('Build update.html first.')
fs.writeFileSync(path.join(__dirname,'stackstead-v10-refresh.html'),html)
