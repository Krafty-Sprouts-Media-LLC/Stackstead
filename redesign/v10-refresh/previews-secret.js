// Secrets in previews (#2199, decision 0019), approved by the owner on 2026-12-24: changing a secret says
// whether previews of the repository's own pull requests may use it. Off until it is let in, which is asked
// first; production's secrets never reach a preview. A secret let in says so in the list.
const inPreviews10=new Set(['BETTER_AUTH_SECRET'])
const ownSecrets10=['BETTER_AUTH_SECRET','S3_ACCESS_KEY_ID','S3_SECRET_ACCESS_KEY']
const copyShown10=()=>document.querySelector('[aria-label^="Which copy"]')?.getAttribute('aria-label').replace('Which copy: ','')||''
function drawInPreviews10(){
 if(R?.name!=='app'||R.tab!=='variables')return
 const production=copyShown10()==='production'
 for(const row of document.querySelectorAll('.v7-row')){
  const name=row.querySelector('.nm')?.textContent.trim()
  if(!ownSecrets10.includes(name)||row.querySelector('.inPreviews10,.letPreviews10'))continue
  if(!production&&inPreviews10.has(name))row.querySelector('.v7-n').insertAdjacentHTML('beforeend','<div class="inPreviews10"><span>In previews</span></div>')
  const edit=row.querySelector('.v7-edit')
  if(!edit)continue
  edit.insertAdjacentHTML('beforeend',production
   ?'<div class="letPreviews10"><span><b>Never in previews</b><small>Production’s secrets never reach a preview. Set this one on another copy to let previews use it.</small></span></div>'
   :`<div class="letPreviews10"><span><b id="letPreviews10">Use in previews</b><small>Previews of your own pull requests get this value. Pull requests from outside never do.</small></span><button type="button" class="sw" role="switch" aria-labelledby="letPreviews10" aria-checked="${inPreviews10.has(name)}" data-act="inPreviews10" data-a="${name}"></button></div>`)
 }
}
ACT.inPreviews10=name=>{
 if(inPreviews10.has(name)){inPreviews10.delete(name);render();return toast('Kept out of previews',name+' no longer reaches a preview.')}
 confirmBox({title:'Let previews use '+name+'?',body:'Anyone who can open a pull request in your own repository could then read it in a preview. Pull requests from outside never get it. This is recorded in Activity.',cta:'Let previews use it',run:()=>{inPreviews10.add(name);render();toast('In previews',name+' now reaches previews of your own pull requests.')}})
}
new MutationObserver(drawInPreviews10).observe(document.documentElement,{childList:true,subtree:true})
