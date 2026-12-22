// A repeatable sample series keeps comparisons stable across navigation and resizing.
const periods8={'1h':HOUR,'24h':DAY,'7d':7*DAY,'30d':30*DAY}
const compact8=n=>Intl.NumberFormat('en-US',{notation:'compact',maximumFractionDigits:2}).format(n)
const rates8=Object.fromEntries(S.apps.map(a=>[a.id,a.rps]))
const plots8=new Map()
function wave8(seed,n=136){
  const points=[.46,.52,.4,.47,.3,.26,.33,.44,.52,.65,.55,.73,.5,.57,.49,.38,.46,.62,.59,.79,.66,.7,.55,.61,.51,.58,.72,.63]
  const rand=()=>{seed=seed*16807%2147483647;return seed/2147483647}
  const mix=rand()*6
  return Array.from({length:n},(_,i)=>{
    const t=i/(n-1)*(points.length-1), j=Math.floor(t)
    return points[j]+((points[j+1]??points[j])-points[j])*(t-j)+.046*Math.sin(mix+i*.82)+(rand()-.5)*.125
  })
}
function line8(values,max,width=1000,height=180,min=0){
  return values.map((v,i)=>`${i?'L':'M'}${(i*width/(values.length-1)).toFixed(2)} ${(height*(1-(v-min)/(max-min))).toFixed(2)}`).join(' ')
}
function spark8(a){
  const seed=Array.from(a.name).reduce((n,ch)=>(n*31+ch.charCodeAt(0))%2147483647,1)
  const data=wave8(seed,38).map((v,i)=>v*.75+.15+.15*Math.sin(i*.23+seed))
  return `<svg class="spark8" viewBox="0 0 90 26" preserveAspectRatio="none" aria-hidden="true"><path d="${line8(data,1,90,25)}" fill="none" stroke="currentColor" stroke-linejoin="round" stroke-width="1.6"/></svg>`
}
function performance8(app){
  const range=W.range, duration=periods8[range], idx=W.metric
  const factor=Object.keys(periods8).indexOf(range)
  const rate=app?(rates8[app.id]??app.rps):sum(S.apps,a=>rates8[a.id]??a.rps)
  const count=rate*duration/1000*[1.04,.95,.92,.89][factor]
  const slow=app?40+app.name.length*6:86
  const err=app?(app.id==='telema'&&!S.fixed['p-oom']?1:.1):.18
  const metrics=[
    ['Requests',compact8(count),[4.2,12.4,9.2,18.6][factor],rate*60,'/min',1],
    ['Response time',slow+[5,0,4,12][factor]+' ms',-8.2,slow+[5,0,4,12][factor],' ms',-1],
    ['Error rate',+(err*[.9,1,1.1,1.3][factor]).toFixed(2)+'%',-5.3,err*[.9,1,1.1,1.3][factor],'%',-1],
    ['Uptime',['100%','99.98%','99.96%','99.98%'][factor],0,[100,99.98,99.96,99.98][factor],'%',1]
  ]
  const [name,,delta,base,unit]=metrics[idx]
  function series(previous){
    const samples=wave8(377+factor*511+idx*4561+(previous?76078:0)+(app?.name.length||0))
    const average=sum(samples)/samples.length
    return samples.map((v,i)=>{
      if(idx===3) return i>=82&&i<86?100-(100-base+(previous ? .01 : 0))*samples.length/4:100
      const scaled=idx===1?1+(v-average)*.9:v/average
      return base*scaled/(previous?1+delta/100:1)
    })
  }
  const now=series(false), past=series(true)
  const min=idx===3?98:0
  const step=base>1000?1000:base>50?40:base>1?1:.1
  const max=idx===3?100:Math.max(step,Math.ceil(Math.max(...now,...past)/step)*step)
  const fmt=v=>idx<2?fmtNum(v):+v.toFixed(2)+'%'
  const date=t=>new Date(t).toLocaleDateString('en-GB',{day:'numeric',month:'short'})
  const time=i=>T0-duration*(1-i/(now.length-1))
  plots8.set('current',{now,past,min,max,unit,fmt,date,time})
  const path=line8(now,max,1000,180,min)
  return `<section class="panel8 perf8">
    <header><h2>Performance</h2><div class="switch8" aria-label="Time range">${Object.keys(periods8).map(r=>`<button data-act="range8" data-a="${r}" aria-pressed="${range===r}">${r}</button>`).join('')}</div></header>
    <div class="metrics8">${metrics.map(([k,v,d,,,good],i)=>`<button data-act="metric8" data-a="${i}" aria-pressed="${idx===i}"><span>${k}</span><strong>${v}</strong>
      ${d?`<small class="${d*good>0?'ok-t':'bad-t'}" data-tip="Compared with the previous ${range}">${ic(d>0?'rise8':'fall8')}${Math.abs(d)}%</small>`:''}</button>`).join('')}</div>
    <div class="graph8">
      <div class="axis8">${[4,3,2,1,0].map(i=>`<span>${fmt(min+(max-min)*i/4)}</span>`).join('')}</div>
      <div class="plot8" tabindex="0" role="slider" aria-label="${name} over ${range}" aria-valuemin="0" aria-valuemax="${now.length-1}" aria-valuenow="${now.length-1}">
        <svg viewBox="0 0 1000 180" preserveAspectRatio="none" aria-hidden="true">
          <defs><linearGradient id="under8" x2="0" y2="1"><stop stop-color="var(--brand)" stop-opacity=".27"/><stop offset="1" stop-color="var(--brand)" stop-opacity=".015"/></linearGradient></defs>
          ${[0,45,90,135,180].map(y=>`<path d="M0 ${y}H1000" stroke="var(--line-2)" stroke-dasharray="3 4" />`).join('')}
          <path d="${path} L1000 180H0Z" fill="url(#under8)"/>
          ${W.compare?`<path d="${line8(past,max,1000,180,min)}" fill="none" stroke="var(--compare)" stroke-width="1.6" stroke-dasharray="4 4"/>`:''}
          <path d="${path}" fill="none" stroke="var(--brand)" stroke-width="2.35" stroke-linejoin="round" stroke-linecap="round"/>
        </svg>
        <div class="times8">${Array.from({length:7},(_,i)=>`<span>${i===6?'Now':duration<=DAY?clock(T0-duration*(1-i/6)):date(T0-duration*(1-i/6))}</span>`).join('')}</div>
        <div class="cursor8" hidden><i></i><output></output></div>
      </div>
    </div>
    <footer><span>${name}${idx===0?' per minute':''}</span><button data-act="compare8" aria-pressed="${W.compare}">Previous ${range}</button>
      ${app?`<a href="#/app/${app.id}/metrics">All metrics ${ic('arrow','sm')}</a>`:`<button class="help8" data-act="ask" data-a="How are my apps performing over the last ${range}?">${ic('sparkle','sm')} Ask AI</button>`}
    </footer></section>`
}
function trace8(el,index){
  const {now,past,min,max,fmt,time,date,unit}=plots8.get('current')
  const i=clamp(index,0,now.length-1), t=time(i)
  const cursor=$('.cursor8',el)
  cursor.hidden=false
  cursor.style.left=100*i/(now.length-1)+'%'
  cursor.classList.toggle('reverse',i>now.length/2)
  $('i',cursor).style.top=100*(max-now[i])/(max-min)+'%'
  const val=v=>fmt(v)+(unit==='%'?'':unit)
  $('output',cursor).innerHTML=`${date(t)} · ${clock(t)}<b>${val(now[i])}</b>${W.compare?'Previous '+val(past[i]):''}`
  el.setAttribute('aria-valuenow',i)
  el.setAttribute('aria-valuetext',date(t)+' '+clock(t)+' '+val(now[i]))
}
function pointer8(e){
  const el=e.target.closest('.plot8')
  if(!el) return
  const box=el.getBoundingClientRect()
  trace8(el,Math.round((e.clientX-box.left)/box.width*Number(el.ariaValueMax)))
}
document.addEventListener('pointermove',pointer8)
document.addEventListener('pointerdown',pointer8)
document.addEventListener('focusin',e=>{if(e.target.matches('.plot8'))trace8(e.target,+e.target.ariaValueNow)})
for(const name of ['pointerleave','blur']) document.addEventListener(name,e=>{
  if(e.target.matches?.('.plot8')) $('.cursor8',e.target).hidden=true
},true)
document.addEventListener('keydown',e=>{
  if(!e.target.matches('.plot8')) return
  const i=Number(e.target.ariaValueNow)
  const next={ArrowRight:i+1,ArrowLeft:i-1,Home:0,End:Number(e.target.ariaValueMax)}[e.key]
  if(next!=null){e.preventDefault();trace8(e.target,next)}
})
function redraw8(key,value,button){
  W[key]=value
  const selector='[data-act="'+button.dataset.act+'"]'+(button.dataset.a?'[data-a="'+button.dataset.a+'"]':'')
  render()
  $(selector)?.focus({preventScroll:true})
}
ACT.metric8=(i,b)=>redraw8('metric',+i,b)
ACT.range8=(r,b)=>redraw8('range',r,b)
ACT.compare8=(_,b)=>redraw8('compare',!W.compare,b)
