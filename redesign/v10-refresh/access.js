// Preserve keyboard context across simulated page redraws and the two non-native overlays.
const keyboardMotion82=()=>matchMedia('(prefers-reduced-motion: reduce)').matches?'instant':'smooth'
const focusables82=element=>$$('a[href],button:not(:disabled),input,textarea,select,[tabindex="0"]',element)
 .filter(item=>item.getClientRects().length&&!item.closest('[hidden],[inert]'))
function menuToggle82(id){
 return $$('[data-act=menu]').find(x=>x.dataset.a===id&&x.getClientRects().length)
}
const baseMenu82=ACT.menu
ACT.menu=(id,trigger,event)=>{
  baseMenu82(id,trigger,event)
  const btn=menuToggle82(id),panel=$('.menu:not([hidden])',btn?.parentElement||document)
  btn?.setAttribute('aria-expanded',String(S.ui.menu===id))
  if(S.ui.menu===id&&panel){
    if(!event?.detail)focusables82(panel)[0]?.focus()
  }else btn?.focus({preventScroll:true})
}
const renderLayer82=drawLayer
let restore82=null
drawLayer=function(){
 const prior=$('#layer [role=dialog]')
 const focused=document.activeElement
 if(!prior&&(S.ui.palette||S.ui.confirm)){
   restore82=S.ui.palette?()=>focused!==document.body&&focused?.isConnected?focused:$('.search8'):()=>focused
 }
 renderLayer82()
 const active=$('#layer [role=dialog]')
 if(active){
   if(!active.contains(document.activeElement))focusables82(active)[0]?.focus()
 }else if(restore82){
   const old=restore82()
   restore82=null
   if(old?.isConnected)old.focus({preventScroll:true})
 }
}
document.addEventListener('keydown',e=>{
 const native=$('dialog[open]')
 const overlay=$('#layer [role=dialog]')
 if(native){
   if(e.key==='Escape')e.stopImmediatePropagation()
   return
 }
 if(overlay){
   if(e.key==='Tab'){
     const items=focusables82(overlay)
     if(!items.length)return
     const first=items[0],end=items.at(-1)
     if(!overlay.contains(e.target)||e.target===(e.shiftKey?first:end)){
       e.preventDefault()
       ;(e.shiftKey?end:first).focus()
     }
   }
   if(S.ui.confirm&&(e.ctrlKey||e.metaKey)&&/^[jk]$/i.test(e.key))e.preventDefault()
   if(e.key==='Escape'){
     e.preventDefault()
     if(S.ui.confirm)ACT.closeConfirm()
     else ACT.closePalette()
     hideTip()
   }
   if(e.key==='Escape'||e.key==='Tab'||(S.ui.confirm&&(e.ctrlKey||e.metaKey)))e.stopImmediatePropagation()
   return
 }
 if(!S.ui.menu)return
 if(e.key==='Escape'){
   const id=S.ui.menu
   e.preventDefault()
   e.stopImmediatePropagation()
   S.ui.menu=null
   render()
   menuToggle82(id)?.focus({preventScroll:true})
   hideTip()
   return
 }
 const popup=e.target.closest('.menu')
 if(!popup||e.target.matches('input,textarea,select'))return
 if(!['ArrowDown','ArrowUp','Home','End'].includes(e.key))return
 const items=focusables82(popup)
 if(!items.length)return
 e.preventDefault()
 const next=items.indexOf(e.target)+(e.key==='ArrowDown'?1:-1)
 items[e.key==='Home'?0:e.key==='End'?items.length-1:(next+items.length)%items.length].focus()
},true)

