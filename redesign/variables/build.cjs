// Puts the Variables drawing into the app settings one: node redesign/variables/build.cjs
const fs=require('node:fs'),path=require('node:path')
const here=f=>fs.readFileSync(path.join(__dirname,f),'utf8')
const base=here('../app-settings/index.html')
const start='<script>startWorkspace()</script>',at=base.lastIndexOf(start),first='"#/app/countlytics/settings")'
if(at<0||!base.includes(first))throw Error('The app settings drawing has changed.')
let html=base.slice(0,at)+'<script>\n'+here('variables.js').replace(/<\/script/gi,'<\\/script')+'\n</script>\n'+base.slice(at)
html=html.replace(first,'"#/app/plantnimals/variables")')
 .replace('</head>',()=>'<style>'+here('variables.css')+'</style></head>')
 .replace(/<title>[^<]*<\/title>/,()=>'<title>Stackstead: Variables, one row for each name</title>')
 .replace(/<meta name="claude:search"[^>]*>/,()=>'<meta name="claude:search" content="A clickable drawing of an app’s Variables page: one row for each name, with the parts that read each value, and a warning with a fix where a part’s empty value hides the one set for every part. Sample data only.">')
fs.writeFileSync(path.join(__dirname,'index.html'),html)
