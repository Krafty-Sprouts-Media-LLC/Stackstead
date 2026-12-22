// Package the interactive drawing, local fonts and their licenses for double-click use.
const {readFileSync,writeFileSync}=require('node:fs')
const {resolve}=require('node:path')
const read=(name,format='utf8')=>{
  const file=resolve(__dirname,name)
  if(!file.startsWith(__dirname+require('node:path').sep)) throw Error('Source outside V10 '+name)
  return readFileSync(file,format)
}
function buildPreview(file,output,route=''){
const bundle=read(file)
  .replace(/<link rel="stylesheet" href="([^"]+)">/g,(_,file)=>{
    const css=read(file).replace(/url\((geist|mono)\.woff2\)/g,(_,font)=>
      'url(data:font/woff2;base64,'+read(font+'.woff2','base64')+')')
    return '<style>\n'+css+'\n</style>'
  })
  // Only the opening tag is replaced: the page's own closing tag ends the script put in.
  .replace(/<script src="([^"]+)">/g,(_,file)=>
    '<script>\n'+read(file).replace(/<\/script/gi,'<\\/script')+'\n')
  // Open on the example that shows both navigation levels. Explicit deep links win.
  .replace('<body>',()=>route?'<body>\n  <script>if(!location.hash) history.replaceState(null,"","#/'+route+'")</script>':'<body>')
  .replace('</head>',()=>`<style>/*\n${read('LICENSE-Geist.txt')}\n${read('LICENSE-Geist-Mono.txt')}\n*/</style>\n</head>`)
  .replace('The local core directory holds simulation state and supporting views.', 'Offline drawing generated with pack.cjs. All actions use sample data.')
if(/<script src=|<link rel="stylesheet"/i.test(bundle)) throw Error('Unbundled asset')
writeFileSync(resolve(__dirname,output),bundle)
}
buildPreview('flow.html','bingegy-map.html')
buildPreview('index.html','stackstead-v10.html','app/telema/settings')
buildPreview('index.html','design-system.html','design')
buildPreview('index.html','bingegy-orbit.html','app/bingegy?view=orbit')

buildPreview('index.html','add-app.html','new/app')
buildPreview('index.html','templates.html','templates')

buildPreview('index.html','database.html','app/telema/database/pg')
