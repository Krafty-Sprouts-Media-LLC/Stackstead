// Puts the drawing of an app's alerts into the app settings one: node redesign/app-alerts/build.cjs
const fs=require('node:fs'),path=require('node:path')
const here=f=>fs.readFileSync(path.join(__dirname,f),'utf8')
const base=here('../app-settings/index.html')
const start='<script>startWorkspace()</script>',at=base.lastIndexOf(start),first='"#/app/countlytics/settings")'
if(at<0||!base.includes(first))throw Error('The app settings drawing has changed.')
let html=base.slice(0,at)+'<script>\n'+here('alerts.js').replace(/<\/script/gi,'<\\/script')+'\n</script>\n'+base.slice(at)
html=html.replace(first,'"#/app/teme/alerts")')
 .replace('</head>',()=>'<style>'+here('alerts.css')+'</style></head>')
 .replace(/<title>[^<]*<\/title>/,()=>'<title>Stackstead: an app’s own alerts</title>')
 .replace(/<meta name="claude:search"[^>]*>/,()=>'<meta name="claude:search" content="A clickable drawing of an alerts page inside an app in a hosting dashboard: what is open now, what ended in the last 90 days, what keeps coming back, and the story of each alert. Sample data only.">')
fs.writeFileSync(path.join(__dirname,'index.html'),html)
