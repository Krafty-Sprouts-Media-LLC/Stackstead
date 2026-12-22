// Addresses (v6 gap 2, 2026-11-23): every address across the apps, with its
// DNS, its certificate and its uptime on one line, and the jobs that check in.
// An address opens in place. Comparison: redesign/README.md, "domains and
// routing" and "uptime checks, a status page, and what visitors see".

S.ui.addrFilter = 'all'
S.ui.addrOpen = null
S.ui.addrEdit = null
S.ui.ciAdd = null

// ---------------------------------------------------------------- sample data
/** 90 days of the share up, oldest first; null when not checked. */
function days90(o = {}) {
	const out = []
	for (let i = 0; i < 90; i++) {
		const age = 89 - i
		if (o.since != null && age > o.since) { out.push(null); continue }
		if (o.gap && o.gap.includes(age)) { out.push(null); continue }
		out.push(o.dips && o.dips[age] != null ? o.dips[age] : 100)
	}
	return out
}
S.addresses = (function seed() {
	const L = []
	const add = (host, app, o = {}) => L.push(Object.assign({ host, app, kind: 'app', state: 'up', path: '/healthz', word: '', slowMs: 1000, ms: 80, cert: 60, days: days90(), incidents: [] }, o))
	add('telema.kraftysprouts.app', 'telema', { ms: 96, cert: 61, days: days90({ dips: { 7: 99.93 } }), incidents: [{ at: ago(7 * DAY + 3 * HOUR), took: '1 min', what: 'Answered 502 twice', during: 'A deploy that failed at Build (c3e2b98); the old version kept answering after a restart of the proxy' }] })
	add('www.telema.app', 'telema', { kind: 'redirect', ms: 41, cert: 58, path: '/' })
	add('staging-telema.kraftysprouts.app', 'telema', { kind: 'staging', ms: 140, cert: 82, days: days90({ since: 29 }) })
	add('pr-58-telema.kraftysprouts.app', 'telema', { kind: 'preview', state: 'asleep', ms: null, cert: 88, days: days90({ since: 2, gap: [0] }) })
	add('bingegy.com', 'bingegy', { ms: 118, cert: 47, days: days90({ dips: { 3: 99.2 } }), incidents: [{ at: ago(3 * DAY), took: '18 min', what: 'Slow: half the answers took over 1 s', during: 'Meilisearch was re-indexing; it ended by itself', slow: true }] })
	add('beleteye.com', 'beleteye', { ms: 88, cert: 70 })
	add('temecms.com', 'teme', { ms: 132, cert: 81, days: days90({ dips: { 41: 99.6 } }), incidents: [{ at: ago(41 * DAY), took: '6 min', what: 'Did not answer', during: 'apps-01 restarted for a kernel update' }] })
	add('almanica.com', 'almanica', { ms: 54, cert: 40, days: days90({ dips: { 2: 99.86 } }), incidents: [{ at: ago(2 * DAY), took: '2 min', what: 'Did not answer', during: 'It restarted by itself after 3 failed health checks' }] })
	add('biribo.kraftysprouts.app', 'biribo', { ms: 102, cert: 66, path: '/' })
	add('searchtura.com', 'searchtura', { ms: 71, cert: 9, path: '/', certWhy: "Renewing failed twice: Let's Encrypt asked for /.well-known/acme-challenge/ and Searchtura's own nginx answered 404." })
	add('pinney.app', 'pinney', { ms: 93, cert: 52 })
	add('countlytics.com', 'countlytics', { ms: 77, cert: 64 })
	add('biobele.com', 'biobele', { ms: 110, cert: 44 })
	add('app.biobele.com', 'biobele', { kind: 'own', state: 'dns', ms: null, cert: null, days: days90({ since: 0, gap: [0] }), dnsNow: '76.76.21.21', dnsWant: 'biobele.com' })
	return L
})()
S.checkins = [
	{ id: 'ci-1', name: 'Off-site copy of the backups', where: 'A cron job on the office NAS', every: 'Every night at 03:00', grace: 30, last: LAST_NIGHT + 61 * MIN, state: 'ok' },
	{ id: 'ci-2', name: 'Keyword rank import', app: 'telema', where: 'A GitHub Action', every: 'Every hour', grace: 10, last: ago(76 * MIN), state: 'late', why: 'Due 16 minutes ago; it is late after 10 minutes of grace.' },
	{ id: 'ci-3', name: 'Weekly invoice export', app: 'biribo', where: 'A script on a laptop', every: 'Mondays at 07:00', grace: 60, last: ago(2 * DAY), state: 'failed', why: 'It called back to say it failed: "exit 1, could not reach the bank feed".' },
	{ id: 'ci-4', name: 'Sitemap ping', app: 'almanica', where: 'A Cloudflare Worker', every: 'Every 6 hours', grace: 30, last: ago(2.4 * HOUR), state: 'ok' },
]

// ---------------------------------------------------------------- helpers
const addrApp = (x) => appOf(x.app)
const certWarn = (x) => x.cert != null && x.cert < 30
const addrNeeds = (x) => x.state === 'down' || x.state === 'dns' || x.state === 'slow' || certWarn(x)
const upShare = (days) => { const c = days.filter((v) => v != null); return c.length ? (sum(c) / c.length) : null }
const fmtUp = (v) => (v == null ? '—' : (v >= 99.995 ? '100' : v.toFixed(2)) + '%')
const ADDR_ST = {
	up: { tone: 'ok', word: 'Answering' }, slow: { tone: 'warn', word: 'Slow' }, down: { tone: 'bad', word: 'Not answering' },
	dns: { tone: 'warn', word: 'Not pointing here yet' }, asleep: { tone: 'mute', word: 'Asleep, not checked' },
}
const KIND = { app: '', redirect: 'Sends visitors to ', staging: 'Staging', preview: 'Preview #58, behind a password', own: 'Your domain' }
function kindWord(x) {
	if (x.kind === 'redirect') return 'Sends visitors to ' + addrApp(x).address
	if (x.kind === 'staging') return 'Staging'
	if (x.kind === 'preview') return 'Preview #58, behind a password'
	if (x.kind === 'own') return 'Your domain'
	return x.host.endsWith(S.workspace.domain) ? 'Its Stackstead address' : 'Your domain'
}
function bars(days) {
	return `<span class="ubars" aria-hidden="true">${days.map((v) => `<i class="${v == null ? 'n' : v >= 99.95 ? '' : v >= 99 ? 'w' : 'b'}"></i>`).join('')}</span>`
}
BIND.addrMs = (h) => { const x = S.addresses.find((a) => a.host === h); return x && x.ms ? Math.round(x.ms + Math.sin(Date.now() / 4000 + h.length) * 6) + ' ms' : '—' }

// ---------------------------------------------------------------- the page
ACT.addrFilter = (f) => { S.ui.addrFilter = f; render() }
VIEWS.addresses = () => {
	const all = S.addresses
	const needs = all.filter(addrNeeds)
	const answering = all.filter((x) => x.state === 'up').length
	const list = S.ui.addrFilter === 'needs' ? needs : all
	const parts = [`${all.length} addresses, ${answering} answering.`]
	if (all.some((x) => x.state === 'dns')) parts.push(plural(all.filter((x) => x.state === 'dns').length, 'does not point here yet', 'do not point here yet').replace(/^1 /, 'One '))
	if (all.some(certWarn)) parts.push(plural(all.filter(certWarn).length, 'certificate needs', 'certificates need').replace(/^1 /, 'One ') + ' you.')
	const groups = S.apps.filter((a) => list.some((x) => x.app === a.id))
	const ciBad = S.checkins.filter((c) => c.state !== 'ok' && c.state !== 'waiting').length
	return `
	<header class="row-flex" style="justify-content:space-between;align-items:flex-end">
		<div><h1 class="h1">Addresses</h1><p class="lead">${parts.join(' ').replace('yet One', 'yet. One')}${parts.length > 1 && !parts[parts.length - 1].endsWith('.') ? '.' : ''}
			${hint('Checked every minute from control-01. An address is down only after two failed checks, 30 seconds apart. Grey days were not checked and count neither way.', 'Nothing outside your servers checks them yet, so if control-01 itself stops, nothing here can tell you.')}</p></div>
	</header>
	<div class="row-flex" style="margin-top:22px">${segHTML('addrFilter', [['all', 'All'], ['needs', 'Needs you', ` <span class="tag warn num" style="height:17px">${needs.length}</span>`]], S.ui.addrFilter)}
		<span class="spacer"></span><span class="small muted hide-s">90 days, newest on the right. Times in ${tzOffset()}.</span></div>
	${groups.map((a) => `<section style="margin-top:22px">
		<p class="row-flex small" style="gap:8px;margin-bottom:2px">${monoTile(a, 'xs')}<a class="ulink" href="#/app/${a.id}/domains" style="font-weight:600;color:var(--ink)">${esc(a.name)}</a></p>
		<div class="lines">${list.filter((x) => x.app === a.id).map((x) => `<div>${addrLine(x)}${S.ui.addrOpen === x.host ? addrDetail(x) : ''}</div>`).join('')}</div>
	</section>`).join('') || '<p class="empty">Every address is answering, with its certificate in order.</p>'}
	${checkinsSection(ciBad)}`
}

function addrLine(x) {
	const st = ADDR_ST[x.state], up = upShare(x.days), open = S.ui.addrOpen === x.host
	return `<button class="line hit addrl ${open ? 'on' : ''}" data-act="addrOpen" data-a="${esc(x.host)}" aria-expanded="${open}" style="width:100%;text-align:left">
		<span class="addr-n"><b class="mono" style="font-weight:500">${esc(x.host)}</b>
			<span class="row-flex small muted" style="gap:4px 10px;margin-top:2px">${stateHTML(st)}<span>${esc(kindWord(x))}</span>${certWarn(x) ? `<span class="warn-t">${ic('lock', 'sm')} Certificate ends in ${x.cert} days</span>` : ''}</span></span>
		<span class="addr-b">${bars(x.days)}</span>
		<span class="addr-u num">${fmtUp(up)}</span>
		<span class="addr-m num muted hide-s">${x.ms ? live('addrMs', x.host) : '—'}</span>
		${ic(open ? 'down' : 'right', 'muted')}
	</button>`
}
ACT.addrOpen = (h) => { S.ui.addrOpen = S.ui.addrOpen === h ? null : h; S.ui.addrEdit = null; render() }

// ---------------------------------------------------------------- one address, in place
function addrDetail(x) {
	const a = addrApp(x), st = ADDR_ST[x.state]
	const k = 'ad-' + x.host
	let top = ''
	if (x.state === 'dns') top = `<div style="margin-top:12px"><p>${esc(x.host)} points to <span class="mono">${esc(x.dnsNow)}</span>, which is not one of your servers. Where its DNS is kept, change it to:</p>
		<div class="cmd"><span>${esc(x.host)}  CNAME  ${esc(x.dnsWant)}</span><button class="btn xs" data-act="copy" data-what="DNS record" data-a="${esc(x.host)} CNAME ${esc(x.dnsWant)}">${ic('copy')}Copy</button></div>
		<p class="wait"><span class="radar"></span>Looked again ${agoText(ago(3 * MIN))}; checked every few minutes. Its certificate is issued once it points here, and its checks start then.</p></div>`
	if (certWarn(x)) top = `<div class="prob" style="padding:12px 0 4px">${ic('warn', 'warn-t')}<div><p class="t">Its certificate ends in ${x.cert} days</p><p class="c">${esc(x.certWhy)}</p></div>
		<div class="acts"><button class="btn primary sm" data-act="certFix" data-a="${esc(x.host)}">Let Stackstead's proxy answer it, and renew</button><button class="btn ghost sm ai" data-act="ask" data-a="Why does the certificate for ${esc(x.host)} not renew?">${ic('sparkle')}Ask why</button></div></div>`
	const checks = x.state === 'dns' || x.state === 'asleep' ? '' : `
		<div class="pgrid" style="margin-top:14px">
			<div><p class="lbl">Up, 90 days</p><p class="v num">${fmtUp(upShare(x.days))}</p><p class="small muted">${x.incidents.length ? plural(x.incidents.length, 'time') + ' not simply up' : 'Not once down'}</p></div>
			<div><p class="lbl">Answers in</p><p class="v num">${live('addrMs', x.host)}</p><p class="small muted">Slow after ${x.slowMs >= 1000 ? x.slowMs / 1000 + ' s' : x.slowMs + ' ms'}</p></div>
			<div><p class="lbl">Certificate</p><p class="v ${certWarn(x) ? 'warn-t' : ''}">${x.cert} days left</p><p class="small muted">${certWarn(x) ? 'Renewal is failing' : "Renews by itself at 30, Let's Encrypt"}</p></div>
		</div>
		<p class="lbl" style="margin-top:16px">Answer time, the last 24 hours</p>
		<div style="margin-top:8px">${chart(k, () => history('ms-' + x.host, x.ms, x.ms * 0.12, '24h'), { h: 70, axis: rangeAxis('24h'), color: 'var(--ink-2)', fill: 'var(--fill)', fmt: (v) => Math.round(v) + ' ms', at: rangeAt('24h'), limit: x.slowMs > x.ms * 4 ? null : x.slowMs })}</div>
		${x.app === 'telema' && x.kind === 'app' ? `<p class="small muted" style="margin-top:6px">${ic('rocket', 'sm')} Deploy a41c9e2 ${agoText(liveDep('telema').at)}: answers took 40 ms longer for a minute, never down.</p>` : ''}
		<p class="lbl" style="margin-top:16px">When it was not simply up</p>
		${x.incidents.length ? `<div class="lines">${x.incidents.map((i) => `<div class="line" style="align-items:flex-start;min-height:0;padding:9px 0">${ic(i.slow ? 'warn' : 'alert', i.slow ? 'warn-t' : 'bad-t')}<span style="flex:1"><b style="font-weight:500">${esc(i.what)}</b>, for ${esc(i.took)}<span class="small muted" style="display:block">${when(i.at)}. ${esc(i.during)}.</span></span></div>`).join('')}</div>` : `<p class="small muted" style="margin-top:4px">Not once in 90 days.</p>`}
		<p class="lbl" style="margin-top:16px">What the check asks</p>
		<div>
			${addrSet(x, 'path', 'Asks for', x.path, 'mono', 'A GET to this path. An answer from 200 to 399 counts as up; a 4xx is “answers, with an error”, not down.')}
			${addrSet(x, 'word', 'And the page holds', x.word, '', 'A word or phrase the page must contain, so an error page that answers 200 is caught. Empty: any answer will do.')}
			<div class="sline"><div class="sl"><span>Slow after ${hint('Slower than this counts as slow, shown amber. It never counts as down.')}</span></div><div class="sv">${segHTML('addrSlow', [[x.host + '|500', '500 ms'], [x.host + '|1000', '1 s'], [x.host + '|2000', '2 s']], x.host + '|' + x.slowMs, 'sm')}</div></div>
			<div class="sline"><div class="sl"><span>Called down after ${hint('One failure can be the network. Two in a row, 30 seconds apart, is the address.')}</span></div><div class="sv"><span class="valtxt">2 failed checks, 30 s apart</span></div></div>
		</div>`
	const asleep = x.state === 'asleep' ? `<p class="small muted" style="margin-top:12px">Asleep since nobody visited for 30 minutes. Not checked while asleep, so these hours count neither way. The next visit wakes it in about 10 seconds.</p>` : ''
	return `<div class="pdetail" style="margin:2px 0 14px" aria-label="${esc(x.host)}">
		<div class="pdetail-h">${ic(x.state === 'dns' ? 'globe' : 'lock', certWarn(x) || x.state === 'dns' ? 'warn-t' : 'ok-t')}<b class="mono" style="font-weight:600">${esc(x.host)}</b>${stateHTML(st)}<span class="muted small">${esc(a.name)}, ${esc(kindWord(x))}</span><span class="spacer"></span>
			${x.state === 'dns' || x.state === 'asleep' ? '' : `<button class="btn ghost xs" data-act="addrCheck" data-a="${esc(x.host)}" data-tip="Asks it once now. Nobody is alerted, whatever it says.">${ic('refresh')}Check now</button>`}
			<button class="btn ghost xs" data-act="openSite" data-a="${esc(x.host)}">${ic('external')}Open</button>
			<button class="btn ghost icon sm" data-act="addrOpen" data-a="${esc(x.host)}" aria-label="Close" data-tip="Close">${ic('x')}</button></div>
		${top}${asleep}${checks}
	</div>`
}
function addrSet(x, key, label, v, cls, tip) {
	const id = x.host + '|' + key
	const ctl = S.ui.addrEdit === id
		? `<span class="row-flex" style="flex-wrap:nowrap"><input id="addredit" class="input ${cls}" style="width:200px;height:32px" value="${esc(v)}" data-enter="addredit" aria-label="${esc(label)}"><button class="btn sm primary" data-act="addrSave">Save</button><button class="btn sm ghost" data-act="addrEditX">Cancel</button></span>`
		: `<span class="valtxt ${cls} ${v ? '' : 'muted'}">${esc(v || 'Any answer')}</span><button class="link small" data-act="addrEdit" data-a="${esc(id)}">Change</button>`
	return `<div class="sline"><div class="sl"><span>${esc(label)} ${hint(tip)}</span></div><div class="sv">${ctl}</div></div>`
}
ACT.addrEdit = (id) => { S.ui.addrEdit = id; render(); setTimeout(() => { const el = $('#addredit'); if (el) { el.focus(); el.select() } }, 20) }
ACT.addrEditX = () => { S.ui.addrEdit = null; render() }
ACT.addrSave = () => {
	const [h, key] = S.ui.addrEdit.split('|'), x = S.addresses.find((a) => a.host === h), old = x[key]
	x[key] = $('#addredit').value.trim()
	S.ui.addrEdit = null
	toast(key === 'path' ? 'Asks for ' + (x.path || '/') : x.word ? 'The page must hold “' + x.word + '”' : 'Any answer will do', 'From the next check, within a minute.', 'ok', () => { x[key] = old; render() })
	render()
}
ENTER.addredit = () => ACT.addrSave()
ACT.addrSlow = (v) => { const [h, ms] = v.split('|'), x = S.addresses.find((a) => a.host === h), old = x.slowMs; x.slowMs = +ms; toast('Slow after ' + (x.slowMs >= 1000 ? x.slowMs / 1000 + ' s' : x.slowMs + ' ms'), 'Saved. Applies at once.', 'ok', () => { x.slowMs = old; render() }); render() }
ACT.addrCheck = (h) => { const x = S.addresses.find((a) => a.host === h); toast('Checked ' + h, '200 in ' + Math.round(x.ms * (0.9 + Math.random() * 0.3)) + ' ms from control-01. Nobody was alerted.') }
ACT.certFix = (h) => {
	const x = S.addresses.find((a) => a.host === h), old = { cert: x.cert, why: x.certWhy }
	x.cert = 90; x.certWhy = ''
	log(S.me.name, 'let the proxy answer certificate checks for', h, 'renewed, 90 days')
	toast('Renewed ' + h, "Stackstead's proxy now answers /.well-known/acme-challenge/ before Searchtura's nginx. 90 days, renews by itself at 30.", 'ok', () => { x.cert = old.cert; x.certWhy = old.why; render() })
	render()
}

// ---------------------------------------------------------------- jobs that check in
const CI_ST = { ok: { tone: 'ok', word: 'On time' }, late: { tone: 'warn', word: 'Late' }, missed: { tone: 'bad', word: 'Missed' }, failed: { tone: 'bad', word: 'Reported a failure' }, waiting: { tone: 'mute', word: 'Waiting for its first call' } }
function checkinsSection(bad) {
	return `<section class="sec"><div class="sec-h"><h2 class="h2">Jobs that check in ${hint('A job that runs somewhere Stackstead cannot see calls its own URL when it finishes, or with /fail when it fails. Stackstead tells you when a call is late, missing or a failure.')}${bad ? ` <span class="tag bad num">${bad}</span>` : ''}</h2>
		<button class="btn sm" data-act="ciAdd" ${S.ui.ciAdd ? 'disabled' : ''}>${ic('plus')}Add a check-in</button></div>
		${S.ui.ciAdd ? ciAddPanel() : ''}
		<div class="lines">${S.checkins.map((c) => {
			const st = CI_ST[c.state], a = c.app ? appOf(c.app) : null
			return `<div class="line envl" style="align-items:flex-start;padding:12px 0">
				<span class="mono-tile sm" style="--h:${a ? a.hue : 210}">${ic('clock')}</span>
				<span style="flex:1;min-width:0"><span class="row-flex" style="gap:8px"><b style="font-weight:500">${esc(c.name)}</b>${stateHTML(st)}</span>
					<span class="row-flex small muted" style="gap:4px 12px;margin-top:3px"><span>${esc(c.every)}, ${c.grace} min of grace</span><span>${esc(c.where)}${a ? ', for ' + esc(a.name) : ''}</span><span>${c.last ? 'Last call ' + agoText(c.last) : 'No call yet'}</span></span>
					${c.why ? `<span class="small ${st.tone}-t" style="display:block;margin-top:3px">${esc(c.why)}</span>` : ''}</span>
				<span class="row-flex envacts" style="gap:6px"><button class="btn ghost sm" data-act="copy" data-what="Its URL" data-a="https://control.${esc(S.workspace.domain)}/in/${c.id}-7f3a">${ic('copy')}Its URL</button><button class="btn ghost icon sm" data-act="ciDel" data-a="${c.id}" aria-label="Remove ${esc(c.name)}" data-tip="Remove">${ic('trash')}</button></span>
			</div>`
		}).join('')}</div>
	</section>`
}
ACT.ciAdd = () => { S.ui.ciAdd = { name: '', how: 'every', mins: 60, at: '03:00', grace: 15 }; render(); setTimeout(() => $('#ci-name')?.focus(), 30) }
ACT.ciClose = () => { S.ui.ciAdd = null; render() }
INPUT.ciName = (v) => { S.ui.ciAdd.name = v; const b = $('#ci-make'); if (b) b.disabled = !v.trim() }
INPUT.ciAt = (v) => { S.ui.ciAdd.at = v }
ACT.ciHow = (v) => { S.ui.ciAdd.how = v; render() }
ACT.ciMins = (v) => { S.ui.ciAdd.mins = +v; render() }
ACT.ciGrace = (v) => { S.ui.ciAdd.grace = +v; render() }
function ciEvery(n) { return n.how === 'every' ? (n.mins === 60 ? 'Every hour' : n.mins === 1440 ? 'Every day' : 'Every ' + n.mins + ' minutes') : 'Every day at ' + n.at }
function ciAddPanel() {
	const n = S.ui.ciAdd
	return `<div class="pdetail" style="margin:4px 0 12px" aria-label="Add a check-in">
		<div class="pdetail-h">${ic('clock')}<b>Add a check-in</b><span class="spacer"></span><button class="btn ghost icon sm" data-act="ciClose" aria-label="Close" data-tip="Close">${ic('x')}</button></div>
		<div class="ne-grid">
			<label><p class="lbl">What it is</p><input id="ci-name" class="input" value="${esc(n.name)}" data-in="ciName" placeholder="Nightly import" style="margin-top:6px"></label>
			<div><p class="lbl">It runs</p><div style="margin-top:6px">${segHTML('ciHow', [['every', 'Every so often'], ['at', 'At a time each day']], n.how, 'sm')}</div></div>
			<div><p class="lbl">${n.how === 'every' ? 'How often' : 'At'}</p><div style="margin-top:6px">${n.how === 'every' ? segHTML('ciMins', [['15', '15 min'], ['60', '1 hour'], ['360', '6 hours'], ['1440', '1 day']], String(n.mins), 'sm') : `<input class="input mono" type="time" value="${esc(n.at)}" data-in="ciAt" style="width:140px">`}</div>
				<span class="small muted" style="display:block;margin-top:5px">${n.how === 'at' ? 'In ' + esc(tzName()) + ', your time zone.' : ''}</span></div>
			<div><p class="lbl">Late after</p><div style="margin-top:6px">${segHTML('ciGrace', [['5', '5 min'], ['15', '15 min'], ['60', '1 hour']], String(n.grace), 'sm')}</div>
				<span class="small muted" style="display:block;margin-top:5px">How long past its time before you hear.</span></div>
		</div>
		<div class="row-flex" style="margin-top:16px;gap:12px"><button id="ci-make" class="btn primary" data-act="ciMake" ${n.name.trim() ? '' : 'disabled'}>Make its URL</button><span class="small muted">Its first call starts the clock.</span></div>
	</div>`
}
ACT.ciMake = () => {
	const n = S.ui.ciAdd, c = { id: 'ci-' + Math.floor(Math.random() * 900 + 100), name: n.name.trim(), where: 'Wherever you call it from', every: ciEvery(n), grace: n.grace, last: null, state: 'waiting' }
	S.checkins.push(c)
	S.ui.ciAdd = null
	copy('https://control.' + S.workspace.domain + '/in/' + c.id + '-7f3a', 'Its URL')
	toast(c.name + ' is waiting for its first call', 'Its URL is copied. Call it when the job finishes, or add /fail when it fails.', 'ok', () => { S.checkins = S.checkins.filter((x) => x !== c); render() })
	render()
}
ACT.ciDel = (id) => {
	const c = S.checkins.find((x) => x.id === id)
	confirmBox({ title: 'Remove ' + c.name + '?', tone: 'bad', cta: 'Remove', body: 'Its URL stops working, and nobody is told when the job stops running.', run: () => { S.checkins = S.checkins.filter((x) => x !== c); toast(c.name + ' removed'); render() } })
}
