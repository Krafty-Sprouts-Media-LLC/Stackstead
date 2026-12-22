// Template catalog for the local drawing. Resource allocations are editable sample values.
ICONS.templates10='<rect x="3" y="3" width="8" height="10" rx="1.5"/><rect x="14" y="3" width="7" height="6" rx="1.5"/><rect x="3" y="16" width="8" height="5" rx="1.5"/><rect x="14" y="12" width="7" height="9" rx="1.5"/>'
ICONS.compose10='<path d="M5 3h10l4 4v14H5zM14 3v5h5m-9 4-2 2 2 2m4-4 2 2-2 2"/>'
ICONS.docker10=glyphs82.docker[2].replace('white','currentColor')
ICONS.dok10='<path d="M3 6l8-4 9 5-8 5-9-5zm0 4 9 5 9-5v4l-9 5-9-5z" fill="currentColor" stroke="none"/>'
const catalog10=[
 ['wordpress','WordPress','Publishing','Publish a website or blog with a media library and visual editor.',512,80,'MariaDB','wordpress','#1978a2',glyphs82.wordpress[2]],
 ['n8n','n8n','Automation','Connect apps and automate tasks with a visual workflow editor.',512,5678,'PostgreSQL','n8nio/n8n','#ea4268','<path d="M5 13h3m4 0h3l3-5m-3 5 3 4"/><circle cx="3" cy="13" r="2"/><circle cx="10" cy="13" r="2"/><circle cx="20" cy="7" r="2"/><circle cx="20" cy="18" r="2"/>'],
 ['umami','Umami','Analytics','Track visits, referrals and events across your websites.',384,3000,'PostgreSQL','ghcr.io/umami-software/umami','#171822','<circle cx="12" cy="12" r="9"/><path fill="white" d="M3 12a9 9 0 0 0 18 0z"/>'],
 ['ghost','Ghost','Publishing','Run a newsletter and publish articles for paying members.',512,2368,'MySQL','ghost','#273746','<path stroke-width="3.5" stroke-linecap="butt" d="M2 5h13m2 0h5M2 12h20M2 19h5m2 0h13"/>'],
 ['uptime-kuma','Uptime Kuma','Monitoring','Monitor endpoints and share a public status page.',256,3001,'','louislam/uptime-kuma','#068160','<path d="M2 12h5l3-7 4 14 3-7h5"/><circle cx="12" cy="12" r="10" opacity=".5"/>'],
 ['plausible','Plausible','Analytics','Measure site traffic, goals and campaign performance.',512,8000,'PostgreSQL,ClickHouse','ghcr.io/plausible/community-edition','#5850cc','<path stroke-width="3" d="M5 21V10a7 7 0 1 1 7 7h-1m-3-5 4-4"/>'],
 ['gitea','Gitea','Development','Host Git repositories, track issues and review changes.',384,3000,'PostgreSQL','gitea/gitea','#528735','<path d="M5 6h16l-3 13H8L5 6Q0 5 2 10l5 4m5-7 3 7-4 2-2-5 4-2"/>'],
 ['grafana','Grafana','Monitoring','Explore metrics and build dashboards for your services.',512,3000,'','grafana/grafana','#de680c','<path d="M14 14c2-4-5-5-5 0 0 6 10 6 10-1C19 3 4 3 4 13c0 5 5 9 10 8M3 10 1 7l6-1 1-4 6 3 5-1 1 6 2 2-3 4"/>'],
 ['directus','Directus','Publishing','Manage structured content and deliver it through an API.',512,8055,'PostgreSQL,Redis','directus/directus','#6644df','<path d="M3 4l10 1 8 6-8 7-10 2 6-8zm7 3 6 5-6 5"/>'],
 ['metabase','Metabase','Analytics','Query a database and share reports with your team.',1024,3000,'PostgreSQL','metabase/metabase','#3383c7',Array.from({length:15},(_,i)=>`<circle cx="${4+i%5*4}" cy="${6+Math.floor(i/5)*6}" r="1.45" fill="white" stroke="none" opacity="${[1,3,7].includes(i) ? 0.35 : 1}"/>`).join('')],
 ['miniflux','Miniflux','Productivity','Collect RSS feeds in a distraction-free reader.',128,8080,'PostgreSQL','miniflux/miniflux','#26293d','<path d="M3 19V5l9 9 9-9v14" stroke-width="3"/>'],
 ['outline','Outline','Productivity','Create a searchable knowledge base for your team.',512,3000,'PostgreSQL,Redis','outlinewiki/outline','#2157ba','<path d="M12 2a10 10 0 1 1-10 10h10zM2 7l5-5m-5 5h5V2"/>'],
 ['vaultwarden','Vaultwarden','Productivity','Organize passwords in a self-hosted vault.',256,80,'','vaultwarden/server','#245386','<path d="M12 2 3 6v5q1 8 9 11 8-3 9-11V6zM12 3v17"/>'],
 ['dozzle','Dozzle','Monitoring','Follow service logs and filter messages in real time.',128,8080,'','amir20/dozzle','#136175','<path d="m4 5 7 7-7 7m9 0h8" stroke-width="3"/>'],
 ['activepieces','Activepieces','Automation','Build reusable workflows with triggers and actions.',768,80,'PostgreSQL,Redis','activepieces/activepieces','#6d4be9','<path d="m2 17 7-13 10 16H8l9-14 5 9" stroke-width="3"/>'],
 ['code-server','Code Server','Development','Edit code in a browser-based development workspace.',768,8080,'','codercom/code-server','#147dbe','<path d="m2 7 14 12 5-2V5l-5-2L2 17m14-14v16" stroke-width="2.8"/>'],
 ['nocodb','NocoDB','Productivity','Work with structured data in shared spreadsheets.',512,8080,'PostgreSQL','nocodb/nocodb','#1c62cf','<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M3 10h18m-12 0v10m6-10v10M3 15h18"/>'],
 ['changedetection','ChangeDetection','Automation','Watch pages and get notified when their content changes.',256,5000,'','dgtlmoon/changedetection.io','#087e76','<path d="M2 12q10-15 20 0-10 15-20 0z"/><circle cx="12" cy="12" r="4"/>']
].map(([id,name,category,what,mb,port,extras,image,color,art])=>{
 const parts=[{id:'web',name,kind:'web',line:esc(image)+' · Port '+port,mem:mb,port,public:true}]
 for(const db of extras.split(',').filter(Boolean))parts.push({id:db.toLowerCase(),name:db,kind:db==='Redis'?'cache':'db',line:db==='Redis'?'Shared cache':'Persistent storage',mem:db==='Redis'?128:db==='ClickHouse'?1024:512,managed:true})
 return {id,name,category,what,parts,image,color,art,mem:parts.reduce((s,p)=>s+p.mem,0)}
})
const templateBy10=id=>catalog10.find(t=>t.id===id)
const stamp10=t=>`<span aria-hidden="true" class="stamp10" style="--stamp:${t.color}"><svg viewBox="0 0 24 24" fill="none" stroke="white" stroke-width="1.85" stroke-linejoin="round" stroke-linecap="round">${t.art}</svg></span>`
const catalogState10={q:'',category:'All',sort:'Popular',saved:new Set()}
try{catalogState10.saved=new Set(JSON.parse(localStorage.getItem('ss10-favorites')||'[]'))}catch{}
function art10(){
 // The floating layers use the workspace mark's actual geometry and colours.
 return `<div class="art10" aria-hidden="true"><svg viewBox="0 0 360 148" fill="none">
 <defs><linearGradient id="lid10" x1="0" y1="0" x2="1" y2="1"><stop stop-color="#b5afff"/><stop offset=".57" stop-color="#7968f7"/><stop offset="1" stop-color="#5f48de"/></linearGradient>
 <linearGradient id="edge10"><stop stop-color="#8b7aff"/><stop offset=".5" stop-color="#7664f0"/><stop offset=".501" stop-color="#503ad0"/><stop offset="1" stop-color="#6a5aed"/></linearGradient></defs>
 <g stroke="#9384ee" stroke-width="1.35" stroke-dasharray="4 4" class="pulse10">
 <path d="M15 64h40l45-25 82 44 73-42h54l48 25M-10 119l46-25h53l58-32M350 129l-54-31h-37l-63-34"/></g>
 <path fill="#7966f1" opacity=".12" d="M116 101l64-34 64 34-64 34z"/>
 ${[38,19,0].map((n,i)=>`<g transform="translate(180 ${50+n})"><path fill="url(#edge10)" d="M-53 0v8q0 3 5 6L-5 37q5 3 10 0l43-23q5-3 5-6V0Z"/><path fill="${i===2?'url(#lid10)':'#b9b3ff'}" stroke="#d4d0ff" d="M-48-5-6-28q6-3 12 0L48-5q10 5 0 10L6 28q-6 3-12 0L-48 5q-10-5 0-10Z"/><circle cx="34" cy="16" r="1.7" fill="#c7ffed"/></g>`).join('')}
 <path d="m169 44-13 6 13 6m22-12 13 6-13 6m-5-17-12 22" stroke="white" stroke-width="3.4" stroke-linecap="round" stroke-linejoin="round"/>
 </svg>${['wordpress','ghost','n8n','umami'].map(id=>stamp10(templateBy10(id))).join('')}</div>`
}
function query10(id,handler,value,hint){
 return `<label class="search10">${ic('search')}<input id="${id}" autocomplete="off" aria-label="${hint}" placeholder="${hint}" data-in="${handler}" value="${esc(value)}">${value?`<button aria-label="Clear search" data-act="clear10" data-a="${id}">${ic('x','sm')}</button>`:''}</label>`
}
ACT.clear10=id=>{if(id==='addq')S.add.q='';else catalogState10.q='';render();document.getElementById(id)?.focus()}
function select10(label,handler,options,current){
 return `<label class="select10"><select aria-label="${esc(label)}" data-ch="${handler}">${options.map(([v,t])=>`<option value="${esc(v)}" ${v===current?'selected':''}>${esc(t)}</option>`).join('')}</select>${ic('down','sm')}</label>`
}
function tile10(t){
 const saved=catalogState10.saved.has(t.id)
 return `<article class="tile10 surface10"><button class="save10" data-act="star10" data-a="${t.id}" aria-pressed="${saved}" aria-label="Save ${t.name}" data-tip="${saved?'Remove from saved':'Save template'}">${ic('star')}</button>
 <button class="mainTile10" data-act="template10" data-a="${t.id}">
 <span class="flex10">${stamp10(t)}<span><strong>${t.name}</strong><small>${t.category}</small></span></span>
 <span class="desc10">${t.what}</span><span class="foot10">${ic('layers','sm')}${plural(t.parts.length,'part')}<i></i>${ic('cpu','sm')}${fmtMb(t.mem)}<span>${ic('arrow')}</span></span></button></article>`
}
if(LATER)VIEWS.templates=()=>{ // for later (#2091)
 const {q,category,sort,saved}=catalogState10
 const categories=['All',...new Set(catalog10.map(t=>t.category)),'Saved']
 const visible=catalog10.filter(t=>(category==='All'||category===t.category||category==='Saved'&&saved.has(t.id))&&[t.name,t.what,t.category,...t.parts.map(p=>p.name)].join(' ').toLowerCase().includes(q.trim().toLowerCase()))
 if(sort==='Name')visible.sort((a,b)=>a.name.localeCompare(b.name))
 if(sort==='Memory')visible.sort((a,b)=>a.mem-b.mem)
 return `<div class="start10 library10">
 <header class="catalogHero10"><div><h1>Templates</h1><p>Start with a ready-made app and choose where it runs.</p>
 <div class="flex10">${query10('findTemplate10','filter10',q,'Search templates or services')}</div></div>${art10()}</header>
 <div class="bar10"><nav aria-label="Filter by category">${categories.map(c=>`<button data-act="cat10" data-a="${c}" aria-pressed="${category===c}">${c==='Saved'?ic('star','sm'):''}${c}${c==='All'?' '+catalog10.length:c==='Saved'?' '+saved.size:''}</button>`).join('')}</nav>
 ${select10('Sort templates','sort10',[['Popular','Featured first'],['Name','Name A to Z'],['Memory','Least memory']],sort)}</div>
 <div class="tiles10">${visible.map(tile10).join('')||`<div class="empty10">${ic('templates10','lg')}<h2>${category==='Saved'&&!saved.size?'No saved templates yet':'No matching templates'}</h2><p>${category==='Saved'&&!saved.size?'Use the star to keep templates here.':'Try another name or category.'}</p><button class="btn" data-act="all10">Show all templates</button></div>`}</div></div>`
}
ACT.all10=()=>{Object.assign(catalogState10,{category:'All',q:''});render()}
INPUT.filter10=q=>{catalogState10.q=q;render()}
INPUT.sort10=sort=>{catalogState10.sort=sort;render()}
ACT.cat10=c=>{catalogState10.category=c;render();$('.bar10 [aria-pressed=true]')?.focus({preventScroll:true})}
ACT.star10=id=>{
 const {saved}=catalogState10
 if(saved.has(id))saved.delete(id);else saved.add(id)
 try{localStorage.setItem('ss10-favorites',JSON.stringify([...saved]))}catch{}
 render()
 if(detail10.open){ACT.template10(id);$('button[data-act=star10]',detail10).focus();return}
 $('button[data-act=star10][data-a="'+id+'"]')?.focus({preventScroll:true})
}
const detail10=document.createElement('dialog')
detail10.className='detail10'
detail10.setAttribute('aria-labelledby','tplName10')
document.body.append(detail10)
ACT.template10=id=>{
 const t=templateBy10(id)
 detail10.innerHTML=`<div class="start10"><header class="flex10">${stamp10(t)}<div><h2 id="tplName10">${t.name}</h2><small>${t.category}</small></div><button class="btn quiet sm" data-act="close10" aria-label="Close template" autofocus>${ic('x')}</button></header>
 <p>${t.what}</p>
 <div class="stack10">${t.parts.map(p=>`<div class="flex10">${partMark82(p,t)}<div><b>${p.name}</b><small>${p.line}</small></div><span>${fmtMb(p.mem)}</span></div>`).join('')}</div>
 <div class="flex10 total10">Suggested memory<b>${fmtMb(t.mem)}</b></div>
 <p class="note10">Review the server, address and nightly backups before deploying. This preview uses sample settings.</p>
 <footer class="flex10"><button class="btn" data-act="star10" data-a="${id}" aria-pressed="${catalogState10.saved.has(id)}">${ic('star','sm')}${catalogState10.saved.has(id)?'Saved':'Save'}</button><button class="btn primary" data-act="use10" data-a="${id}">Use template ${ic('arrow','sm')}</button></footer></div>`
 if(!detail10.open)detail10.showModal()
}
ACT.close10=()=>detail10.close()
ACT.use10=id=>{
 detail10.close()
 if(R.name==='new')return fromTemplate10(id)
 window.addEventListener('hashchange',()=>{if(R.name==='new'&&R.id==='app')fromTemplate10(id)},{once:true})
 go('new/app')
}
window.addEventListener('hashchange',()=>detail10.close())
