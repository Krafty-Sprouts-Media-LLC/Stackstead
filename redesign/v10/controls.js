// Shared selection semantics, keyboard help and schedule controls for V8.2.
const renderPartPicker82=partPick
partPick=function(...args){
  const html=renderPartPicker82(...args)
  if(args[0].length>5)return html
  return html.replace(/<button class="(on|)"/g,(_,on)=>`<button class="${on}" aria-pressed="${!!on}"`)
}
const backupLine82=SETTINGS.workspace.find(s=>s.id==='backups').lines.find(l=>l.k==='at')
const baseControl82=sControl
sControl=function(scope,thing,line){
  if(line!==backupLine82)return baseControl82(scope,thing,line)
  const at=sVal(scope,thing,line)
  // Preserve an unsaved edit during a redraw, only while the saved time is unchanged.
  const current=$('#backup-time82')
  const draft=current?.defaultValue===at?current.value:at
  afterRender.push(()=>{
    const field=$('#backup-time82')
    if(!field)return
    field.value=draft
    INPUT.schedule82(field.value,field)
  })
  return `<div class="time82"><input id="backup-time82" type="time" required aria-label="Nightly backup time" data-in="schedule82" value="${esc(at)}">
    <button class="btn sm primary" data-act="applyTime82" disabled>Save</button></div>`
}
INPUT.schedule82=(v,input)=>{
  input.nextElementSibling.disabled=!input.validity.valid||v===sVal('workspace',S.workspace,backupLine82)
}
ACT.applyTime82=(_,button)=>{
  const field=button.previousElementSibling
  if(field.reportValidity())sPut('workspace',S.workspace,backupLine82,field.value)
}
// Keep focus on the selected option when the simulator redraws the whole page.
document.addEventListener('click',e=>{
  const b=e.target.closest('.seg button,.switch8 button,button.sw,.tick,.stepper button,.query82 button')
  if(!b||!b.dataset.act)return
  const keyboard=e.detail===0
  queueMicrotask(()=>{
    if(b.isConnected||!keyboard||document.querySelector('dialog[open],#layer .dlg'))return
    const match=$$('button[data-act]').find(x=>x.dataset.act===b.dataset.act&&x.dataset.a===b.dataset.a&&x.getClientRects().length)
    match?.focus({preventScroll:true})
  })
},true)
document.addEventListener('keydown',e=>{
  if(dialog82.open){
    if(e.key==='Escape'||(e.ctrlKey||e.metaKey)&&/^[jk]$/i.test(e.key))e.stopPropagation()
    return
  }
  if(e.key==='Escape'&&tipEl().classList.contains('show'))hideTip()
  const group=e.target.closest('.seg,.switch8')
  if(!group||!['ArrowRight','ArrowLeft','Home','End'].includes(e.key))return
  const buttons=$$('button:not([disabled])',group)
  const i=buttons.indexOf(e.target)
  if(i<0)return
  e.preventDefault()
  buttons[e.key==='Home'?0:e.key==='End'?buttons.length-1:(i+(e.key==='ArrowRight'?1:-1)+buttons.length)%buttons.length].focus()
},true)
document.addEventListener('click',e=>{
  const help=e.target.closest('.hint[data-tip]')
  if(help){help.focus();showTip(help)}
  else if(!e.target.closest('[data-tip]'))hideTip()
})

