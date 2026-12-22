// Compute the diagram from real part references. Use rows for graphs with shared dependencies.
function orbitParts82(a){
  if(!a.parts.length)return null
  const web=a.parts.find(p=>p.public)||a.parts.find(p=>p.kind==='web')||a.parts[0]
  const branch=a.parts.filter(p=>p!==web)
  const edges=[]
  for(const p of a.parts){
    if(p.public)edges.push(['traffic',p.id])
    for(const dest of new Set(p.reaches||[])){
      if(partOf(a,dest)&&dest!==p.id)edges.push([p.id,dest])
    }
  }
  const simple=branch.length<=4&&branch.every(p=>!p.public&&!p.reaches?.length&&web.reaches?.includes(p.id))
  const compute=a.parts.filter(p=>p===web||p.public||['web','proxy','worker','job'].includes(p.kind))
  const services=a.parts.filter(p=>!compute.includes(p))
  if(compute.length===3&&compute[0]===web)compute.unshift(compute.splice(1,1)[0])
  if(!simple&&(compute.length>3||services.length>4))return null
  return {web,branch,edges,simple,compute,services}
}
function orbitMode82(a,shape){
  const preferred=modes81[a.id]||new URLSearchParams(location.hash.split('?')[1]||'').get('view')
  if(!shape||preferred==='list')return 'list'
  return shape&&preferred!=='map'?'orbit':'map'
}
function orbitMap82(a,p,shape){
  const {web,branch,compute,services,simple,edges}=shape
  afterRender.push(()=>{
    orbitSize82.disconnect()
    const board=$('.orbit82')
    if(!board)return
    board.edges=edges
    orbitSize82.observe(board)
    drawOrbit82(board)
  })
  const status=x=>x.external?'External':partState(x).word
  const label=x=>a.parts.some(y=>y!==x&&y.name===x.name)?x.name+' · '+x.id:x.name
  const busy=x=>['failing','stopped','restarting','deploying'].includes(x.status)
  function meta(x){
    if(x.external)return 'External'
    if(busy(x))return x.status==='failing'?'Restarting':esc(status(x))
    const key=a.id+'|'+x.id
    return live('pcpu',key)+' CPU · '+live('pmemv',key)
  }
  const props=x=>`data-key="${esc(x.id)}" data-act="pick81" data-a="${esc(x.id)}" aria-pressed="${p===x}" data-tip="${esc(label(x)+' · '+status(x))}" aria-label="${esc(label(x)+', '+status(x))}"`
  function cell(x,i){
    const key=a.id+'|'+x.id
    const tone=x.external?'mute':partState(x).tone
    if(x===web)return `<button class="core82 o-indigo" ${props(x)}>
      <span class="weborb82"><span class="orbitRing82"></span><span class="badgeOrbit82">${mark8(a)}<i class="dot8 ${tone}"></i></span></span>
      <strong>${esc(label(x))}</strong><span class="partmeta82">${meta(x)}</span>
    </button>`
    return `<button class="endpoint82 ${orbitStyle82(x)} port${i}" ${props(x)} data-failed="${x.status==='failing'}">
      <span class="partname82"><span class="orbicon82">${partMark82(x,a)}</span><b>${esc(label(x))}</b><i class="dot8 ${tone}"></i></span>
      <span class="partmeta82">${meta(x)}</span>
      ${x.external?`<span class="provider82">${esc(x.tech.split(',')[0])}</span>`:live('orbitSpark82',key)}
    </button>`
  }
  const row=(parts,kind)=>!parts.length?'':`<div class="orbitRow82 ${kind}" style="--n:${parts.length}">${parts.map(cell).join('')}</div>`
  const incoming=a.parts.some(x=>x.public)
  return `<div class="orbit82 ${simple?'radial82 count'+branch.length:'tier82'}" data-selected="${esc(p.id)}" data-hub="${esc(web.id)}" data-paused="${pausedOrbit82}">
    <svg class="routes82" aria-hidden="true"></svg>
    ${incoming?`<div data-key="traffic" class="incoming82">${ic('globe','sm')}<b>Visitors</b><span>${live('arpm',a.id)} req/min</span></div>`:'<div class="incoming82">Private app</div>'}
    ${simple?cell(web,0)+branch.map(cell).join(''):row(compute,'compute82')+row(services,'storage82')}
  </div>`
}
// Measure real rendered anchors. A link to a shared database must start at its actual caller.
function drawOrbit82(board){
  const svg=$('svg.routes82',board),origin=svg.getBoundingClientRect()
  if(!origin.width||!board.edges)return
  const radial=board.classList.contains('radial82')
  const boxes=new Map($$('[data-key]',board).map(node=>{
    const r=($('.weborb82',node)||node).getBoundingClientRect()
    return [node.dataset.key,{x:r.left-origin.left+r.width/2,y:r.top-origin.top+r.height/2,w:r.width,h:r.height,
      color:[...node.classList].find(c=>c.startsWith('o-'))||'o-indigo',failed:node.dataset.failed==='true'}]
  }))
  function link([from,to],i){
    const a=boxes.get(from),b=boxes.get(to)
    if(!a||!b)return ''
    const traffic=from==='traffic'
    const active=board.dataset.selected===from||board.dataset.selected===to
    const color=a.failed||b.failed?'o-red':traffic?'o-indigo':b.color
    let x=a.x,y=a.y,xx=b.x,yy=b.y,d=''
    if(traffic){
      y+=a.h/2
      yy-=b.h/2
      d=`M${x} ${y} C${x} ${y+18} ${xx} ${yy-18} ${xx} ${yy}`
    }else if(radial){
      if(origin.width<480){
        yy-=Math.sign(yy-y)*b.h/2
        d=`M${x} ${y} C${(x+xx)/2} ${y} ${xx} ${(y+yy)/2} ${xx} ${yy}`
      }else{
        xx-=Math.sign(xx-x)*b.w/2
        const mx=(x+xx)/2
        d=`M${x} ${y} C${mx} ${y} ${mx} ${yy} ${xx} ${yy}`
      }
    }else if(Math.abs(y-yy)<40){
      const dx=Math.sign(xx-x)
      x+=dx*a.w/2;xx-=dx*b.w/2
      const bend=Math.abs(xx-x)>100?-Math.max(a.h,b.h):0
      d=`M${x} ${y} C${x+dx*16} ${y+bend} ${xx-dx*16} ${yy+bend} ${xx} ${yy}`
    }else{
      const dy=Math.sign(yy-y),mx=Math.sign(xx-x)
      y+=dy*a.h/2;yy-=dy*b.h/2
      if(from===board.dataset.hub)y+=dy*45
      x+=mx*Math.min(16,a.w*.12);xx-=mx*Math.min(15,b.w*.12)
      const mid=(y+yy)/2
      d=`M${x} ${y} C${x} ${mid} ${xx} ${mid} ${xx} ${yy}`
    }
    const duration=traffic?1.75:2.5+i*.11
    const particle=(r,cls)=>`<circle class="${cls}" r="${r}"><animateMotion path="${d}" begin="-${.5+i*.71}s" dur="${duration}s" repeatCount="indefinite" calcMode="paced"/></circle>`
    return `<g class="route82 ${color} ${active?'active82':''}" data-from="${esc(from)}" data-route="${esc(to)}">
      <path class="track82" d="${d}"/><path class="line82" d="${d}"/>
      <circle cx="${xx}" cy="${yy}" r="4" class="terminal82"/>
      ${particle(6,'halo82')}${particle(3,'signal82')}
    </g>`
  }
  svg.innerHTML=board.edges.map(link).join('')
  if(pausedOrbit82)svg.pauseAnimations()
  else svg.unpauseAnimations()
}
