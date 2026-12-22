// Synthetic traffic for Bingegy. The map has its own clock so pause, speed and traces stay in sync.
(()=>{
const el=s=>document.querySelector(s),all=s=>[...document.querySelectorAll(s)]
const icons={
 play:'M6 4l13 8-13 8z',pause:'M8 5v14m8-14v14',sun:'M12 2v2m0 16v2M2 12h2m16 0h2M5 5l1 1m12 12 1 1M5 19l1-1M18 6l1-1M17 12a5 5 0 1 1-10 0 5 5 0 0 1 10 0',
 moon:'M21 13A9 9 0 1 1 11 3a8 8 0 0 0 10 10Z',
 trace:'M5 7a2 2 0 1 0 0-4 2 2 0 0 0 0 4zm14 14a2 2 0 1 0 0-4 2 2 0 0 0 0 4zM7 5h10a3.5 3.5 0 0 1 0 7H7a3.5 3.5 0 0 0 0 7h10',
 visitors:'M21 12a9 9 0 1 1-18 0 9 9 0 1 1 18 0M3 12h18M12 3q-8 9 0 18 8-9 0-18',
 web:'M3 7l9-4 9 4-9 4zM3 12l9 4 9-4M3 17l9 4 9-4',
 pg:'M8 6Q2 2 2 9l2 8q1 2 5-3M16 6q7-3 6 3l-3 7q-1 2-4 0M8 13Q4 4 12 4q8 0 4 10l-1 5q-2 4-4 1v-6l-3 3H5m11-3q1 4 5 3-3 3-6 1M9 9h.5m5 0h.5',
 redis:'M2 8l10-4 10 4-10 4zM2 12l10 4 10-4M2 16l10 4 10-4',
 search:'M17 10a7 7 0 1 1-14 0 7 7 0 1 1 14 0M15 15l6 6',
 files:'M3 13l3-8h12l3 8M5 13h14q2 0 2 2v3q0 2-2 2H5q-2 0-2-2v-3q0-2 2-2m1 3.5h.1m3 0h.1'
}
const icon=(key,size=18)=>`<svg width="${size}" height="${size}" viewBox="0 0 24 24" aria-hidden="true" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="${key==='pause'?3:1.8}" fill="none"><path d="${icons[key]}"/></svg>`
const db=[
 ['pg','PostgreSQL 18','blue',4,628,17,'Primary database'],
 ['redis','Redis 8','pink',3,72,3,'Cache'],
 ['search','Meilisearch','purple',1,337,26,'Search index'],
 ['files','Files','gold',2,85,12,'File storage']
]
const web=['web','Web','accent',5,520,42,'Application server'], visitors=['visitors','Visitors','blue',0,0,42,'Incoming requests']
const parts=[visitors,web,...db], find=k=>parts.find(a=>a[0]===k)
el('.targets').innerHTML=db.map(([key,label,color])=>`<button data-part="${key}" class="target" aria-pressed="false" style="--tint:var(--${color})"><span class="glyph">${icon(key,22)}</span><span><strong>${label}<i></i></strong><small></small></span><svg class="spark" viewBox="0 0 90 34" preserveAspectRatio="none" aria-hidden="true"></svg></button>`).join('')
const stage=el('.stage'),canvas=el('#paths'),ctx=canvas.getContext('2d'),g=el('#globe').getContext('2d')
const reduce=matchMedia('(prefers-reduced-motion:reduce)')
let time=0,playing=!reduce.matches,speed=1,scenario='normal',selected='web',hover='',trace=null,frame,prior=0,lastSample=-1
let w,h,routes=[],theme={}
const color=k=>getComputedStyle(document.documentElement).getPropertyValue('--'+k).trim()
const point=(x,y)=>({x,y})
const tau=Math.PI*2
function measure(){
 const box=stage.getBoundingClientRect(),scale=Math.min(devicePixelRatio,2)
 w=box.width;h=box.height
 canvas.width=w*scale;canvas.height=h*scale;ctx.setTransform(scale,0,0,scale,0,0)
 const center=s=>{const r=el(s).getBoundingClientRect();return point(r.x+r.width/2-box.x,r.y+r.height/2-box.y)}
 const a=center('#globe'),b=center('.server'),mobile=innerWidth<=700
 const left=el('#globe').offsetWidth*.39,right=el('.server').clientWidth*.35
 const path=(id,d)=>{
   const p=document.createElementNS('http://www.w3.org/2000/svg','path')
   p.setAttribute('d',d)
   const len=p.getTotalLength()
   const steps=Math.ceil(len/2)
   const coords=Array.from({length:steps+1},(_,i)=>p.getPointAtLength(len*i/steps))
   return {id,curve:new Path2D(d),len,at:t=>coords[Math.max(0,Math.min(steps,Math.round(t*steps)))]}
 }
 routes=[path('visitors',`M${a.x+left} ${a.y} L${b.x-right} ${b.y}`)]
 db.forEach(([id],i)=>{
   const target=el('[data-part='+id+']'),d=center('[data-part='+id+']')
   d.x+=target.offsetWidth/2*(mobile&&i%2===0?1:-1)
   const x=b.x+right,y=b.y+(i-1.5)*9,mid=(x+d.x)/2
   const spine=w/2,turn=i%2===0?-1:1
   const curve=mobile?`M${b.x+29} ${b.y+12} Q${b.x+65} 200 ${b.x} 200 H${spine+26} Q${spine} 200 ${spine} 226 V${d.y-14} Q${spine} ${d.y} ${spine+turn*14} ${d.y} H${d.x}`:
    `M${x} ${y} C${mid+15} ${y} ${mid-15} ${d.y} ${d.x} ${d.y}`
   routes.push(path(id,curve))
 })
 theme=Object.fromEntries(['green','blue','pink','gold','purple','accent','hot','amber','muted','ink'].map(k=>[k,color(k)]))
 draw()
}
// Project a rotating, dotted globe from coarse coastlines, hiding the far side of each land mass.
const land=[
 [[-166,68],[-114,74],[-62,65],[-54,48],[-79,32],[-90,20],[-78,9],[-97,16],[-124,38],[-135,56]],
 [[-80,10],[-59,8],[-36,-6],[-49,-26],[-68,-55],[-77,-19]],
 [[-54,60],[-70,78],[-20,84],[-25,67]],
 [[-16,33],[11,37],[34,31],[44,12],[52,10],[40,-8],[34,-25],[18,-35],[11,-17],[10,4],[-11,6],[-18,18]],
 [[-8,37],[-5,51],[13,56],[21,70],[54,66],[97,76],[158,67],[168,55],[136,43],[118,22],[108,6],[90,22],[77,8],[66,24],[54,16],[40,33],[28,42],[19,39],[6,46]],
 [[112,-22],[133,-12],[151,-20],[149,-38],[116,-34]]
]
const dots=[]
for(let y=-68;y<85;y+=4)for(let x=-180;x<180;x+=4/Math.cos(y*tau/360)){
 if(land.some(poly=>{
   let inside=false
   poly.forEach(([u,v],i)=>{let [m,n]=poly[(i+1)%poly.length];if((v>y)!==(n>y)&&x<(m-u)*(y-v)/(n-v)+u)inside=!inside})
   return inside
 }))dots.push([x*tau/360,Math.sin(y*tau/360),Math.cos(y*tau/360)])
}
function globe(){
 const r=142
 g.clearRect(0,0,420,420);g.save();g.translate(210,210);g.rotate(-.22)
 const radial=g.createRadialGradient(-32,-35,0,0,0,207)
 radial.addColorStop(0,'#5fbaff30');radial.addColorStop(.68,'#398eff23');radial.addColorStop(.69,'#4597ff33');radial.addColorStop(1,'#438aff00')
 g.fillStyle=radial;g.fillRect(-210,-210,420,420);g.strokeStyle=theme.blue
 for(let i=-3;i<=3;i++){
  g.globalAlpha=.27;g.lineWidth=1.2;g.beginPath();g.ellipse(0,0,r*Math.cos(i*.48),r,0,0,tau);g.stroke()
  const y=r*Math.sin(i*.46),x=Math.sqrt(r*r-y*y)
  g.beginPath();g.moveTo(-x,y);g.lineTo(x,y);g.stroke()
 }
 g.fillStyle=theme.blue
 for(const [lng,y,c] of dots){
   const lon=lng+time*.135+.21,z=c*Math.cos(lon)
   if(z<0)continue
   g.globalAlpha=.4+.53*z;g.beginPath();g.arc(c*Math.sin(lon)*r,-y*r,2.5+z,0,tau);g.fill()
 }
 g.globalAlpha=.65;g.lineWidth=1.8;g.beginPath();g.arc(0,0,r,0,tau);g.stroke()
 g.rotate(-.17);g.beginPath();g.ellipse(0,0,191,53,0,0,tau);g.stroke()
 g.fillStyle=theme.ink;g.globalAlpha=1;g.beginPath();g.arc(191*Math.cos(time),53*Math.sin(time),5,0,tau);g.fill();g.restore()
}
function packet(route,t,shade,reverse,large){
 const p=route.at(t),tail=large?48:23
 ctx.save();ctx.fillStyle=ctx.strokeStyle=shade;ctx.lineCap='round'
 for(let i=tail;i>0;i-=2){
   const q=route.at(t+(reverse?1:-1)*i/route.len),s=route.at(t+(reverse?1:-1)*(i-2)/route.len)
   ctx.globalAlpha=(tail-i)/tail;ctx.lineWidth=large?4:2.5;ctx.beginPath();ctx.moveTo(q.x,q.y);ctx.lineTo(s.x,s.y);ctx.stroke()
 }
 ctx.globalAlpha=1;ctx.shadowColor=shade;ctx.shadowBlur=large?16:9
 ctx.beginPath();ctx.arc(p.x,p.y,large?5:3,0,tau);ctx.fill()
 ctx.fillStyle='white';ctx.beginPath();ctx.arc(p.x,p.y,large?2.7:1.45,0,tau);ctx.fill();ctx.restore()
}
function draw(){
 if(!routes.length)return
 globe()
 ctx.clearRect(0,0,w,h)
 const active=trace?.id||hover||selected
 const focus=db.some(d=>d[0]===active)
 for(const [i,route] of routes.entries()){
   const slow=scenario==='slow'&&route.id==='pg'
   const lit=!focus||!i||route.id===active
   const hue=slow?theme.amber:i?theme[find(route.id)[2]]:theme.accent
   ctx.strokeStyle=hue;ctx.globalAlpha=lit?.13:.04;ctx.lineWidth=6;ctx.stroke(route.curve)
   ctx.globalAlpha=lit?.68:.18;ctx.lineWidth=1.55;ctx.stroke(route.curve);ctx.globalAlpha=1
   if(!lit)continue
   if(trace){
     const progress=(time-trace.start)/trace.step
     const section=Math.floor(progress),reverse=section>=2
     if((section===0||section===3)?i===0:route.id===active)packet(route,reverse?1-progress%1:progress%1,reverse?theme.green:hue,reverse,true)
   }else{
     const count=scenario==='surge'?5:i?1:2
     for(let n=0;n<count;n++)packet(route,(time*(slow?.19:.48+i*.038)+i*.207+n/count+.16)%1,hue,false,false)
     packet(route,1-(time*(slow?.13:.42)+.38+i*.126)%1,theme.green,true,false)
   }
 }
 el('.server').style.transform=reduce.matches?'none':`translateY(${Math.sin(time*1.65)*3}px)`
 el('#flow').dataset.tick=String(Math.round(time*1000))
}
function spark(seed,big=false){
 const size=big?64:22,step=Math.floor(time*1.5)
 const points=Array.from({length:size},(_,n)=>{
   const i=n+step+seed*17
   const val=Math.sin(i*2.1)*3+Math.sin(i*.63)*3+Math.sin(i*4.65)*2+(i%11===0?8:0)+(scenario!=='normal'&&n>size*.55?6:0)
   return (n*90/(size-1)).toFixed(1)+','+(22-val).toFixed(1)
 }).join(' ')
 return `<polygon points="0,34 ${points} 90,34" fill="currentColor" opacity=".1"/><polyline points="${points}" fill="none" stroke="currentColor" stroke-linejoin="round" stroke-width="1.65" vector-effect="non-scaling-stroke"/>`
}
function sample(){
 lastSample=Math.floor(time)
 const spike=scenario==='surge',slow=scenario==='slow'
 const rate=Math.round((272+Math.sin(lastSample*.81)*9)*(spike?5.8:1))
 const stats=([id,,shade,cpu,mem,ms])=>{
   const hit=slow&&['web','pg','visitors'].includes(id)
   return {cpu:hit&&id==='pg'?91:Math.round(cpu*(spike?8:1)),mem:Math.round(mem*(spike?1.21:1)),ms:Math.round((ms+(hit?620:0))*(spike?2.75:1)),color:hit?'amber':shade}
 }
 el('#rate').textContent=rate.toLocaleString('en-US')+' req/min'
 for(const part of [web,...db]){
   const [id]=part,{cpu,mem,ms,color}=stats(part)
   const target=el('[data-part='+id+']')
   target.style.setProperty('--tint','var(--'+color+')')
   const warn=slow&&id==='pg'
   target.classList.toggle('warn',warn)
   target.querySelector('small').textContent=warn?ms+' ms · Slow query':cpu+'% CPU · '+mem+' MB'
   if(id!=='web')target.querySelector('.spark').innerHTML=spark(parts.indexOf(part))
 }
 const part=find(selected),[id,title,,,,,desc]=part,{cpu,mem,ms,color}=stats(part)
 const metrics=id==='visitors'?[['Requests',rate+'/min'],['Response time',ms+' ms'],['Success','100%']]:[['CPU',cpu+'%'],['Memory',mem+' MB'],['Latency',ms+' ms']]
 el('#inspector').style.setProperty('--tint','var(--'+color+')')
 el('#inspector').innerHTML=`<div class="summary"><span class="glyph">${icon(id,23)}</span><div><h2>${title}</h2><p>${desc}</p></div></div>
 <div class="metricrow">${metrics.map(([k,v])=>`<div><small>${k}</small><b>${v}</b></div>`).join('')}</div>
 <div class="historywrap"><div class="minihead"><span>${id==='visitors'?'Requests':'Latency'}</span><span>Last minute</span></div><svg class="history" viewBox="0 0 90 34" preserveAspectRatio="none" aria-hidden="true">${spark(parts.indexOf(part),true)}</svg></div>`
}
function note(msg){el('#trace-status').innerHTML=icon('trace')+'<span>'+msg+'</span>'}
function traceLabel(){
 el('#trace').innerHTML=icon('trace')+(trace?'Stop trace':'Trace request')
}
function finish(msg){
 trace=null;traceLabel();note(msg)
}
const hint='Select a part to inspect it, or trace a request.'
function setPart(id){
 selected=id
 for(const b of all('[data-part]'))b.setAttribute('aria-pressed',String(b.dataset.part===id))
 sample();draw()
}
function advance(){
 if(!trace)return
 const i=Math.floor((time-trace.start)/trace.step)
 if(i===trace.index)return
 trace.index=i
 const dbName=find(trace.id)[1]
 if(i>3){finish('Trace complete · Visitors → Web → '+dbName+' → Web → Visitors');return}
 note('Step '+(i+1)+' of 4 · '+['Visitors send a request to Web.','Web contacts '+dbName+'.',dbName+' replies to Web.','Web sends the response to visitors.'][i])
}
function animate(now){
 if(!playing)return
 if(!prior||now-prior>=1000/36){
   time+=prior?Math.min(now-prior,80)/1000*speed:0
   prior=now;advance()
   if(lastSample!==Math.floor(time))sample()
   draw()
 }
 frame=requestAnimationFrame(animate)
}
function setPlay(on){
 playing=on;cancelAnimationFrame(frame);prior=0
 el('#play').setAttribute('aria-label',on?'Pause animation':'Play animation')
 el('#play').innerHTML=icon(on?'pause':'play')
 if(on)frame=requestAnimationFrame(animate)
}
el('#play').onclick=()=>setPlay(!playing)
el('#speed').onclick=()=>{speed=speed===1?2:speed===2?.5:1;el('#speed').textContent=speed+'×'}
el('#trace').onclick=()=>{
 if(trace){finish(hint);draw();return}
 const id=db.some(x=>x[0]===selected)?selected:'pg'
 hover='';setPart(id)
 trace={id,start:time,step:.92,index:-1}
 traceLabel();advance();setPlay(true)
}
for(const b of all('[data-part]')){
 const id=b.dataset.part
 b.onclick=()=>{finish(hint);setPart(id)}
 b.onpointerenter=e=>{if(e.pointerType==='mouse'){hover=id;draw()}}
 b.onpointerleave=()=>{hover='';draw()}
}
for(const b of all('[data-scenario]'))b.onclick=()=>{
 scenario=b.dataset.scenario
 all('[data-scenario]').forEach(x=>x.setAttribute('aria-pressed',String(x===b)))
 finish(scenario==='normal'?hint:scenario==='slow'?'PostgreSQL is slow. Web is waiting longer for each query.':'Traffic is nearly six times higher. Watch the request rate and CPU.')
 setPart(scenario==='slow'?'pg':'web')
}
el('#map-theme').innerHTML=icon('sun')
el('#map-theme').onclick=()=>{
 const light=document.documentElement.dataset.theme==='dark'
 document.documentElement.dataset.theme=light?'light':'dark'
 el('#map-theme').innerHTML=icon(light?'moon':'sun')
 el('#map-theme').setAttribute('aria-label',light?'Switch to dark mode':'Switch to light mode')
 measure()
}
reduce.addEventListener('change',()=>{setPlay(!reduce.matches);draw()})
new ResizeObserver(measure).observe(stage)
document.fonts.ready.then(measure)
finish(hint);setPart('web');measure();setPlay(playing)
})()

