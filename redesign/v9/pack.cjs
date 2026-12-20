// Package the interactive drawing, local fonts and their licenses for double-click use.
const {readFileSync,writeFileSync}=require('node:fs')
const {resolve}=require('node:path')
const read=(name,format='utf8')=>readFileSync(resolve(__dirname,name),format)
const bundle=read('index.html')
  .replace(/<link rel="stylesheet" href="([^"]+)">/g,(_,file)=>{
    const css=read(file).replace(/url\((geist|mono)\.woff2\)/g,(_,font)=>
      'url(data:font/woff2;base64,'+read(font+'.woff2','base64')+')')
    return '<style>\n'+css+'\n</style>'
  })
  .replace(/<script src="([^"]+)"><\/script>/g,(_,file)=>
    '<script>\n'+read(file).replace(/<\/script/gi,'<\\/script')+'\n</script>')
  .replace('</head>',()=>`<style>/*\n${read('LICENSE-Geist.txt')}\n${read('LICENSE-Geist-Mono.txt')}\n*/</style>\n</head>`)
  .replace('The sibling drawing supplies the simulation and secondary tools.', 'Offline drawing generated with pack.cjs. All actions use sample data.')
if(/<script src=|<link rel="stylesheet"/i.test(bundle)) throw Error('Unbundled asset')
writeFileSync(resolve(__dirname,'stackstead-v9.html'),bundle)
