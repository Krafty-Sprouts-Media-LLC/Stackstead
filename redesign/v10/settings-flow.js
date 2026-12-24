// Whose settings these are (#2196, approved 2026-12-24): the groups of the app, or of the one part
// open, sit in a box under its name; what stops or deletes it is last and says so by name; the whole
// app and the other parts are apart, below. Deleting an app asks everything in one question: its
// backups, its protected databases, and its name typed.
let choice83='keep'
const dangerName83=(t,scope)=>{
  const p=t.thing.part
  if(!p)return 'Stop or delete '+t.name
  return p.managed?'Stop or protect '+t.name:'Stop or delete '+t.name
}
const base83={menu:prefsMenu82,card:groupCard82,page:preferences82}
prefsMenu82=function(){
  const m=model82()
  if(!m.app)return base83.menu()
  const {item,targets,target,active,sections,base,url,filtered}=m
  const part=target.thing.part
  const link=sec=>{
    const here=!filtered&&active===sec
    const changed=!sec.custom&&sLines(target.scope,target.thing,sec).some(l=>sChanged(target.scope,target.thing,l))
    const name=sec.id==='danger'?dangerName83(target):titlePref82(sec)
    return `<a class="item82 group82 ${sec.id==='danger'?'risk82':''}" href="${url(target,sec)}" data-act="prefLink82" ${here?'aria-current="page"':''}>${ic(iconPref82(sec))}<span>${esc(name)}</span>${changed?'<i class="dot8 live" data-tip="Changed from defaults"></i>':''}</a>`
  }
  const others=targets.slice(1).filter(t=>t!==target)
  return `<a class="back82" href="#/app/${item.id}">${ic('left')}<span>Back to ${esc(item.name)}</span></a>
  <button class="switch82" data-act="switch82" aria-label="Switch app">${mark8(item)}<b>${esc(item.name)}</b>${ic('expand','sm')}</button>
  <div class="sections82 prefnav82">
    <section class="own83" aria-label="${esc(part?part.name:item.name)} settings"><header>${part?partMark82(part,item):mark8(item)}<div><b>${esc(part?part.name:'All of '+item.name)}</b><small>${part?'One part of '+esc(item.name):'Settings of the whole app'}</small></div></header>
    ${sections.filter(s=>s.id!=='danger').map(link).join('')}
    ${sections.filter(s=>s.id==='danger').map(link).join('')}</section>
    ${part?`<h3>The whole app</h3><a class="item82" href="#/${base}" data-act="prefLink82">${mark8(item)}<span>All of ${esc(item.name)}</span></a>`:''}
    <h3>${part?'Another part':'Settings of one part'}</h3>
    ${others.map(t=>{
      const p=t.thing.part,state=p.external?{tone:'mute',word:'External'}:partState(p)
      return `<a href="${url(t)}" data-act="prefLink82" class="item82 target82">${partMark82(p,item)}<span>${esc(t.name)}</span><i class="dot8 ${p.external?'mute':state.tone}" aria-label="${esc(state.word)}" data-tip="${esc(state.word)}"></i></a>`
    }).join('')}
  </div>`
}
groupCard82=function(m,t,s){
  const html=base83.card(m,t,s)
  if(!m.app||s.id!=='danger')return html
  const what=t.thing.part?`This is about <b>${esc(t.name)}</b> only. The rest of ${esc(m.item.name)} is not touched.`:`This is about all of <b>${esc(t.name)}</b>: ${m.item.parts.filter(p=>!p.external).map(p=>esc(p.name)).join(', ')}.`
  return html.replace('Danger zone',esc(dangerName83(t))).replace(/<p class="caution82">.*?<\/p>/,`<p class="caution82">${what}</p>`)
}
preferences82=function(){
  const html=base83.page()
  const m=model82()
  const part=m.target.thing.part
  if(!m.app||m.filtered||!part)return html
  return html.replace('</header>',`</header><p class="where83">These settings are for <b>${esc(part.name)}</b> only. For the whole app, open <a href="#/${m.base}" data-act="prefLink82">App settings</a>.</p>`)
}
{
  const sec=SETTINGS.app2.find(s=>s.id==='danger'),was=sec.lines
  sec.lines=a=>{
    const kept=a.parts.filter(p=>p.managed).map(p=>p.name)
    const names=kept.length>1?kept.slice(0,-1).join(', ')+' and '+kept.at(-1):kept[0]
    const del=was.find(l=>l.k==='delete')
    return [
      {...was.find(l=>l.k==='stop'),label:'Stop '+a.name,tip:'Every part stops and visitors are told the site is not running. Files, databases, settings and backups are kept. Start brings it back.'},
      {...del,label:'Delete '+a.name,when:undefined,tip:'Removes the app and all its parts, and asks what to do with its backups. To remove one part only, choose it on the left.',run:x=>{
        confirmBox({title:'Delete '+x.name+'?',tone:'bad',cta:'Delete '+x.name,
          body:`All its parts go in one step: ${x.parts.map(p=>esc(p.name)).join(', ')}.
            <fieldset class="bk83"><legend>Its backups: 9 restore points, 3 GB</legend>
            <label><input type="radio" name="bk83" value="keep" checked><span><b>Keep its backups for 30 days</b><small>Until then, Backups can restore it into a new app. After that they are deleted.</small></span></label>
            <label><input type="radio" name="bk83" value="now"><span><b>Delete its backups now</b><small>They cannot be restored afterwards. You are asked once more.</small></span></label></fieldset>${kept.length?`<label class="tick83"><input type="checkbox" id="tick83"><span><b>Also delete ${esc(names)}, with ${kept.length>1?'their':'its'} data</b><small>${kept.length>1?'They are':'It is'} protected from deletion. Ticking this turns that off.</small></span></label>`:''}<label class="type83" for="type83"><span>Type <b>${esc(x.name)}</b> to confirm</span><input id="type83" autocomplete="off" spellcheck="false"></label>`,
          run:()=>{
            const gone=()=>{S.apps=S.apps.filter(y=>y!==x);toast(x.name+' deleted',now83?'Its backups were deleted too.':'Its backups are kept for 30 days.');go('apps')}
            const now83=choice83==='now'
            if(!now83)return gone()
            confirmBox({title:'Also delete the backups of '+x.name+'?',tone:'bad',cta:'Delete '+x.name+' and its backups',body:'All 9 restore points, 3 GB, are deleted now with '+esc(x.name)+'. Nothing can bring them back.',run:gone})
          }})
        choice83='keep'
        const lock=()=>{
          const b=$('#confirm-go'),c=$('#tick83'),n=$('#type83');if(!b||!n)return
          const set=()=>{b.disabled=(c&&!c.checked)||n.value.trim()!==x.name;b.textContent=choice83==='now'?'Next':'Delete '+x.name}
          if(c)c.onchange=set
          n.oninput=set
          document.querySelectorAll('[name=bk83]').forEach(r=>{r.onchange=()=>{choice83=r.value;set()}})
          set()
        }
        lock();setTimeout(lock,60)
      }}]
  }
}
