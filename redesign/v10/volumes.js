// An in-memory volume for the Files drawing. Never write to the user's source files.
const GB10=1024**3
const folderRows10=(v,path)=>Object.hasOwn(v.tree,path)?v.tree[path]:(Object.defineProperty(v.tree,path,{value:[],enumerable:true,configurable:true,writable:true}),v.tree[path])
const isText10=r=>typeof r[4]==='string'||r[4]==null&&(/\.(txt|csv|md|json)$/i.test(r[0])||r[0]==='.gitignore')
const fileText10=r=>r[5]??r[4]??(r[0]==='robots.txt'?'User-agent: *\nDisallow: /admin\nSitemap: https://temecms.com/sitemap.xml':'*\n!.gitignore')
function volume10(){
 const a=appOf(R.id),f=S.ui.files,v=filesOf(a).find(v=>v.id===f.vol)
 const path=f.path||'',rows=folderRows10(v,path)
 return {a,f,v,rows,path,full:n=>path?path+'/'+n:n}
}
const validEntry10=n=>n&&n.length<=100&&/^[\p{L}\d _.-]+$/u.test(n)&&!/^[. ]|[. ]$|^(?:credentials|id_rsa|authorized_keys|secrets?)(?:\.|$)|\.(?:env|pem|key|pfx)$/i.test(n)
function finishFile10(state,verb,name){
 const {f,v}=state
 f.open=null;S.ui.fileQ='';S.ui.menu=null
 log(S.me.name,verb,name,'in '+v.id)
 if(work10.open)work10.close()
 render()
}
function fileDialog10(was){
 const state=volume10()
 task10={...state,was}
 S.ui.menu=null;render()
 openWork10('files',was?'Rename '+was:'New folder',esc(state.full('')||state.v.id),
 entry10('folder10',was?'New name':'Folder name',was||'')+noteFlow10('info','Changes only affect this sample volume.'),
 close10()+primary10('nameFile10',was?'Rename':'Create folder'))
 $('#folder10').select()
}
ACT.fileFolder=()=>fileDialog10(null)
ACT.fileRename=fileDialog10
ENTER.newFolder10=()=>ACT.nameFile10()
work10.addEventListener('keydown',e=>{if(e.key==='Enter'&&e.target.id==='folder10'){e.preventDefault();ACT.nameFile10()}})
function treeChange10({v,full},old,newName){
 const prefix=full(old)
 for(const path of Object.keys(v.tree))if(path===prefix||path.startsWith(prefix+'/')){
  if(newName)v.tree[full(newName)+path.slice(prefix.length)]=v.tree[path]
  delete v.tree[path]
 }
}
ACT.nameFile10=()=>{
 const t=task10,n=$('#folder10').value.trim()
 if(!validEntry10(n))return problem10('Use a short public name without a leading dot, sensitive file extension or path separators.')
 if(t.rows.some(r=>r[0]!==t.was&&r[0].toLowerCase()===n.toLowerCase()))return problem10('This name is already in use. Choose another name.')
 if(t.was){
  const row=t.rows.find(r=>r[0]===t.was)
  if(row[1]==='dir'&&t.was!==n)treeChange10(t,t.was,n)
  if(isText10(row)&&row[4]==null)row[4]=fileText10(row)
  row[0]=n;row[3]=0
 }else{t.rows.push([n,'dir',0,0]);folderRows10(t.v,t.full(n))}
 finishFile10(t,t.was?'renamed':'created',n)
}
ACT.fileDelete=n=>{
 const state=volume10(),row=state.rows.find(r=>r[0]===n)
 S.ui.menu=null;render()
 confirmBox({title:'Delete '+n+'?',tone:'bad',body:'This removes the '+(row[1]==='dir'?'folder and its contents':'file')+' from the preview volume. The original files on your computer stay unchanged.',cta:'Delete',run:()=>{
  if(row[1]==='dir')treeChange10(state,n,null)
  state.rows.splice(state.rows.indexOf(row),1)
  state.v.gb=Math.max(0,state.v.gb-row[2])
  finishFile10(state,'deleted',n)
 }})
}
INPUT.textDraft10=value=>{
 const {f,rows}=volume10(),r=rows.find(r=>r[0]===f.open)
 if(r)r[5]=value
}
ACT.fileSave=n=>{
 const t=volume10(),row=t.rows.find(r=>r[0]===n)
 row[4]=$('#fileText10').value;delete row[5]
 const size=new Blob([row[4]]).size/GB10
 t.v.gb+=size-row[2];row[2]=size;row[3]=0
 finishFile10(t,'saved',n)
}
ACT.fileDownload=n=>{
 const {v,rows,full}=volume10(),row=rows.find(r=>r[0]===n)
 if(row[1]==='dir'){
  const path=full(n),lines=Object.keys(v.tree).filter(k=>k===path||k.startsWith(path+'/')).flatMap(k=>v.tree[k].map(r=>k+'/'+r[0]+' · '+gbWords(r[2])))
  return fileOut10(n+'-listing.txt',[path+' · Preview folder listing',...lines].join('\n'))
 }
 if(isText10(row))return fileOut10(n,row[4]??fileText10(row))
 if(row[4] instanceof Blob)return fileOut10(n,row[4])
 openWork10('download',n,'Sample file',facts10([['Size',gbWords(row[2])],['Folder',v.id]])+noteFlow10('info','Only metadata is available for this sample. Upload a local file to test a full download.'),close10('Close')+primary10('saveMetadata10','Save file details'))
 task10={n,row}
}
ACT.saveMetadata10=()=>{fileOut10(task10.n+'-details.txt',task10.n+' · '+gbWords(task10.row[2]));work10.close()}
ACT.fileUpload=()=>uploadSheet10([])
function uploadSheet10(files){
 const state=volume10()
 task10={...state,files}
 openWork10('upload','Upload files',esc(state.v.id+' / '+state.path),
 `<label class="inputFlow10">Choose sample files<input id="uploads10" type="file" multiple data-ch="uploads10"></label><div id="batch10"></div>`+
 noteFlow10('lock','Choose text, CSV, Markdown, JSON, PNG, JPEG, WebP or PDF files up to 5 MB total. No file leaves this tab. Use sample data only.'),
 close10()+primary10('uploadFiles10','Add to preview','','upload'))
 listBatch10(files)
}
function listBatch10(files){
 task10.files=files
 $('#batch10').innerHTML=files.length?facts10(files.map(f=>[f.name,gbWords(f.size/GB10)])):''
}
INPUT.uploads10=(_,el)=>listBatch10([...el.files])
ACT.uploadFiles10=async(_,btn)=>{
 const t=task10,files=t.files,used=new Set(t.rows.map(r=>r[0].toLowerCase()))
 if(!files.length||sum(files,f=>f.size)>5242880)return problem10('Choose at least one file and keep the total under 5 MB.')
 for(const f of files){
  if(!validEntry10(f.name)||!/\.(txt|csv|md|json|png|jpe?g|webp|pdf)$/i.test(f.name))return problem10('Choose a supported sample file without sensitive information.')
  const key=f.name.toLowerCase()
  if(used.has(key))return problem10('A file named '+f.name+' already exists. Nothing was overwritten.')
  used.add(key)
 }
 btn.disabled=true
 try{
  const pending=await Promise.all(files.map(async f=>[f.name,'file',f.size/GB10,0,isText10([f.name])?await f.text():f]))
  if(task10!==t||!work10.open)return
  t.rows.push(...pending);t.v.gb+=sum(pending,r=>r[2])
  finishFile10(t,'uploaded',plural(files.length,'file'))
 }catch{if(task10===t){btn.disabled=false;problem10('Could not read the files. Nothing was uploaded. Choose them again.')}}
}
for(const action of ['dragover','drop'])document.addEventListener(action,e=>{
 if(!e.target.closest('.f7-main')||!e.dataTransfer.types.includes('Files'))return
 e.preventDefault()
 if(action==='drop')uploadSheet10([...e.dataTransfer.files])
})
ACT.sftpOn=id=>{S.ui.sftp??={};S.ui.sftp[id]=Date.now()+7*DAY;log(S.me.name,'enabled SFTP for',id);render()}
ACT.sftpOff=id=>{delete S.ui.sftp[id];log(S.me.name,'disabled SFTP for',id);render()}
