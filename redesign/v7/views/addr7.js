// The workspace's Addresses, V7 (#1039): every address every app answers on,
// in one table grouped by app, with what needs you as strips on top. An
// address still opens its detail under its row (v6's content). The first
// version shows with ?list=6.

const addr6 = VIEWS.addresses
VIEWS.addresses = () => {
	if (location.search.includes('list=6')) return addr6()
	const all = S.addresses
	const needs = all.filter(addrNeeds)
	const list = S.ui.addrFilter === 'needs' ? needs : all
	const groups = S.apps.filter((a) => list.some((x) => x.app === a.id))
	const ciBad = S.checkins.filter((c) => c.state !== 'ok' && c.state !== 'waiting').length
	const strip = (x) => x.state === 'dns'
		? `<section class="v7c-alert is-warn"><div class="prob">${ic('warn', 'warn-t')}<div><p class="t">${esc(x.host)} does not point here yet</p><p class="c">It points to <span class="mono">${esc(x.dnsNow)}</span>. Where its DNS is kept, change it to <span class="mono">${esc(x.host)} CNAME ${esc(x.dnsWant)}</span>; the certificate follows by itself.</p></div><div class="acts"><button class="btn primary sm" data-act="copy" data-what="DNS record" data-a="${esc(x.host)} CNAME ${esc(x.dnsWant)}">${ic('copy', 'sm')}Copy the record</button></div></div></section>`
		: `<section class="v7c-alert is-warn"><div class="prob">${ic('lock', 'warn-t')}<div><p class="t">The certificate for ${esc(x.host)} ends in ${x.cert} days</p><p class="c">${esc(x.certWhy || '')}</p></div><div class="acts"><button class="btn primary sm" data-act="certFix" data-a="${esc(x.host)}">Let Stackstead’s proxy answer it, and renew</button><button class="btn ghost sm ai" data-act="ask" data-a="Why does the certificate for ${esc(x.host)} not renew?">${ic('sparkle', 'sm')}Ask why</button></div></div></section>`
	const row = (x) => {
		const st = ADDR_ST[x.state], open = S.ui.addrOpen === x.host
		return `<button class="tb7-r ad7-r ${open ? 'on' : ''}" data-act="addrOpen" data-a="${esc(x.host)}" aria-expanded="${open}">
			<span class="tb7-n"><span><b class="mono">${esc(x.host)}</b><small>${esc(kindWord(x))}</small></span></span>
			<span>${stateHTML(st)}${certWarn(x) ? ` <span class="warn-t small">${ic('lock', 'sm')}${x.cert} d</span>` : ''}</span>
			<span class="ad7-bars">${x.days.map((v) => `<i class="${v == null ? 'n' : v >= 99.95 ? '' : v >= 99 ? 'w' : 'b'}"></i>`).join('')}</span>
			<span class="num">${fmtUp(upShare(x.days))}</span>
			<span class="num">${x.ms ? live('addrMs', x.host) : '<span class="muted">—</span>'}</span>
			<span class="tb7-a">${ic(open ? 'down' : 'right', 'sm muted')}</span>
		</button>${open ? `<div class="ad7-open">${addrDetail(x)}</div>` : ''}`
	}
	return `<header><h1 class="h1">Addresses</h1><p class="lead">Every address your apps answer on, checked every minute from control-01. ${hint('An address is down only after two failed checks, 30 seconds apart. Grey days were not checked and count neither way.', 'Nothing outside your servers checks them yet, so if control-01 itself stops, nothing here can tell you.')}</p></header>
		${sum7([['Addresses', all.length], ['Answering', all.filter((x) => x.state === 'up').length, 'ok-t'], ['Needs you', needs.length, needs.length ? 'warn-t' : ''], ['Up, 90 days', fmtUp(upShare(all.flatMap((x) => x.days)))]])}
		${needs.length ? `<div class="h7-strips" style="margin-top:22px">${needs.map(strip).join('')}</div>` : ''}
		<div class="v7-bar" style="margin-top:22px">${segHTML('addrFilter', [['all', 'All'], ['needs', 'Needs you', ` <span class="tag warn num" style="height:17px">${needs.length}</span>`]], S.ui.addrFilter)}<span class="spacer"></span><span class="small muted">90 days, newest on the right. Times in ${tzOffset()}.</span></div>
		<div class="tb7 ad7" style="--cols:minmax(220px,1.4fr) minmax(150px,1fr) minmax(180px,1.3fr) 76px 80px 24px;margin-top:14px">
			<div class="tb7-h" aria-hidden="true"><span>Address</span><span>State</span><span>90 days</span><span>Up</span><span>Answers</span><span></span></div>
			${groups.map((a) => `<div class="ad7-g"><a href="#/app/${a.id}/domains">${monoTile(a, 'xs')}<b>${esc(a.name)}</b></a></div>${list.filter((x) => x.app === a.id).map(row).join('')}`).join('') || '<p class="empty" style="padding:18px">Every address is answering, with its certificate in order.</p>'}
		</div>
		${checkinsSection(ciBad)}`
}
