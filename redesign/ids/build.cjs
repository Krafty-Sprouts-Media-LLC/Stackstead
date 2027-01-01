// Puts the drawing of IDs into the app settings one: node redesign/ids/build.cjs
const fs=require('node:fs'),path=require('node:path')
const here=f=>fs.readFileSync(path.join(__dirname,f),'utf8')
const base=here('../app-settings/index.html')
const start='<script>startWorkspace()</script>',at=base.lastIndexOf(start),first='"#/app/countlytics/settings")'
if(at<0||!base.includes(first))throw Error('The app settings drawing has changed.')
let html=base.slice(0,at)+'<script>\n'+here('ids.js').replace(/<\/script/gi,'<\\/script')+'\n</script>\n'+base.slice(at)
html=html.replace(first,'"#/app/telema/settings")')
 .replace('</head>',()=>'<style>'+here('ids.css')+'</style></head>')
 .replace(/<title>[^<]*<\/title>/,()=>'<title>Stackstead: an ID you can see and search for</title>')
 .replace(/<meta name="claude:search"[^>]*>/,()=>'<meta name="claude:search" content="A clickable drawing of IDs in a hosting dashboard: each app shows the ID its server calls it by, what it has there is listed by name, search finds an app from any code, and what a deleted app left keeps the app’s name. Sample data only.">')
fs.writeFileSync(path.join(__dirname,'index.html'),html)
