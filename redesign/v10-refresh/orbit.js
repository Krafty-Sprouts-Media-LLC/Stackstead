// Architecture controls, motion and history shared by all app overviews.
// Use the dashboard's own samples, selection and part inspector throughout.
ICONS.orbit82='<circle cx="12" cy="12" r="2"/><ellipse cx="12" cy="12" rx="10" ry="4.5" transform="rotate(-32,12,12)"/><path d="M6 13A8 8 0 1 1 16 19M9 20l-3-1"/>'
const quietOrbit82=matchMedia('(prefers-reduced-motion:reduce)')
let pausedOrbit82=quietOrbit82.matches
let orbitMetric82='cpu'
// At narrower widths the original map is already rendered as a list.
const orbitHeader82=new ResizeObserver(entries=>{
  for(const {target,contentRect} of entries){
    const tools=$('.orbit-tools82',target)
    if(!tools||!target.isConnected)continue
    const selected=tools.dataset.mode==='map'&&contentRect.width<=570?'list':tools.dataset.mode
    for(const b of tools.querySelectorAll('[data-act=graph81]'))b.setAttribute('aria-pressed',String(b.dataset.a===selected))
  }
})
function orbitTools82(mode,enabled){
  afterRender.push(()=>{
    orbitHeader82.disconnect()
    const header=$('.orbit-tools82')
    if(header)orbitHeader82.observe(header.closest('section'))
    if(mode!=='orbit')orbitSize82.disconnect()
  })
  const options=enabled?[['orbit','Orbit','orbit82'],['map','Map','map'],['list','List','list']]:[['map','Map','map'],['list','List','list']]
  const labels=options.map(([key,label,i])=>`<button data-act="graph81" data-a="${key}" aria-pressed="${mode===key}">${ic(i,'sm')}${label}</button>`).join('')
  const motion=mode==='orbit'?`<button class="motion82" data-act="orbitMotion82" aria-label="${pausedOrbit82?'Play':'Pause'} animation" data-tip="${pausedOrbit82?'Play':'Pause'} animation">${ic(pausedOrbit82?'play':'pause','sm')}</button>`:''
  return `<div class="${enabled?'orbit-tools82':'graph-tools82'}" data-mode="${mode}">${motion}<div class="switch8" role="group" aria-label="Architecture view">${labels}</div></div>`
}
const orbitHues82={db:'blue',cache:'red',search:'violet',files:'amber',web:'indigo',worker:'teal',job:'teal',proxy:'blue'}
function orbitStyle82(p){return 'o-'+(orbitHues82[p.kind]||'indigo')}
const orbitSize82=new ResizeObserver(entries=>entries.forEach(({target})=>{if(target.isConnected)drawOrbit82(target)}))
function motionOrbit82(){
  const board=$('.orbit82'),button=$('[data-act=orbitMotion82]')
  if(!board||!button)return
  board.dataset.paused=String(pausedOrbit82)
  const svg=$('svg.routes82',board)
  if(pausedOrbit82)svg.pauseAnimations()
  else svg.unpauseAnimations()
  button.dataset.tip=(pausedOrbit82?'Play':'Pause')+' animation'
  button.setAttribute('aria-label',button.dataset.tip)
  button.innerHTML=ic(pausedOrbit82?'play':'pause','sm')
  hideTip()
}
ACT.orbitMotion82=()=>{pausedOrbit82=!pausedOrbit82;motionOrbit82()}
quietOrbit82.addEventListener('change',()=>{pausedOrbit82=quietOrbit82.matches;motionOrbit82()})
window.addEventListener('hashchange',()=>{if(!$('.orbit82'))orbitSize82.disconnect();if(!$('.orbit-tools82'))orbitHeader82.disconnect()})
// Both chart sizes follow the same 60 samples as the resource readings.
function orbitPlot82(key,big){
  const [aid,pid]=key.split('|'),part=partOf(appOf(aid),pid)
  const metric=big?orbitMetric82:'cpu'
  const values=part?.hist?.[metric]?.slice(big?-60:-26)
  if(!values?.length)return ''
  const low=Math.min(...values),high=Math.max(...values),span=Math.max(high-low,.01)
  const pts=values.map((v,i)=>(200*i/(values.length-1)).toFixed(1)+','+(33-28*(v-low)/span).toFixed(1)).join(' ')
  const id=(big?'detail':'spark')+'-'+esc(pid)
  return `<svg class="orbplot82" viewBox="0 0 200 40" preserveAspectRatio="none" role="img" aria-label="${metric==='cpu'?'CPU':'Memory'} over ${values.length} seconds">
    <defs><linearGradient id="${id}" x1="0" x2="0" y1="0" y2="1"><stop stop-color="currentColor" stop-opacity=".22"/><stop offset="100%" stop-color="currentColor" stop-opacity="0"/></linearGradient></defs>
    <polygon points="0,40 ${pts} 200,40" fill="url(#${id})"/>
    <polyline points="${pts}" fill="none" stroke="currentColor" stroke-width="1.6" vector-effect="non-scaling-stroke" stroke-linejoin="round"/>
  </svg>`
}
BIND.orbitSpark82=id=>orbitPlot82(id,false)
BIND.orbitChart82=id=>orbitPlot82(id,true)
function orbitHistory82(a,p){
 if(p.external||!p.hist)return ''
 return `<div class="orbHistory82 ${orbitStyle82(p)}"><div><small>Last 60 seconds</small><div class="orbMetric82">${[['cpu','CPU'],['mem','Memory']].map(([k,v])=>`<button data-act="orbitMetric82" data-a="${k}" aria-pressed="${orbitMetric82===k}">${v}</button>`).join('')}</div></div>
 ${live('orbitChart82',a.id+'|'+p.id)}</div>`
}
ACT.orbitMetric82=(metric,button)=>{
 orbitMetric82=metric
 for(const x of button.parentElement.children)x.setAttribute('aria-pressed',String(x===button))
 refreshLive()
}
