// An app's Domains, V7 (#1039). v6 listed addresses under a sentence, with the
// upload limit on each one and the add box at the bottom. V7:
//   - one address is the main one, drawn first and large: where visitors land,
//     its certificate, where its DNS points, and the upload limit;
//   - every other address says what it does, in a table: serves the app, or
//     sends visitors on to the main one (the owner, 2026-11-29: once a domain
//     is added, the Stackstead address should send visitors on, not open on
//     its own). "Make main" swaps them;
//   - adding is the table's first row, as on Variables; the DNS record to add
//     and the check appear in that row until the address is live.
// Opens at #/app/<app>/domains; the first version stays at domains-1.

function dom7List(a) {
	const ds = domainsOf(a)
	// Your own domain is the main one when there is one; the Stackstead address then sends visitors to it.
	if (!ds.some((d) => d.main) && ds.length) { const m = ds.find((d) => d.own) || ds[0]; ds.forEach((d) => { d.main = d === m; d.redirect = d !== m }) }
	return ds
}
ACT.dom7Main = (v) => {
	const [aid, i] = v.split('|'), a = appOf(aid), ds = dom7List(a), m = ds[+i]
	ds.forEach((d) => { d.main = d === m; d.redirect = d !== m })
	toast(m.name + ' is the main address', 'Visitors to ' + ds.filter((d) => d !== m).map((d) => d.name).join(' and ') + ' are sent there, keeping the page they asked for.')
	render()
}
ACT.dom7Serve = (v) => { const [aid, i] = v.split('|'), d = dom7List(appOf(aid))[+i]; d.redirect = !d.redirect; toast(d.name + (d.redirect ? ' sends visitors to the main address' : ' serves the app too'), 'Stackstead’s proxy applies it at once. No deploy.'); render() }
ACT.dom7Remove = (v) => {
	const [aid, i] = v.split('|'), a = appOf(aid), ds = dom7List(a), d = ds[+i]
	confirmBox({ title: 'Remove ' + d.name + '?', body: 'Visitors to it get nothing from ' + esc(a.name) + ' any more. Its DNS record is left as it is; remove it where the domain’s DNS is kept.', cta: 'Remove', tone: 'bad', run: () => { ds.splice(+i, 1); toast(d.name + ' removed', 'Its certificate is no longer renewed.'); render() } })
}
ACT.dom7Add = (aid) => {
	const v = ($('#newdom').value || '').trim().toLowerCase().replace(/^https?:\/\//, '').replace(/\/.*$/, '')
	if (!/^[a-z0-9.-]+\.[a-z]{2,}$/.test(v)) { toast('That does not look like a domain', 'Like app.example.com', 'warn'); $('#newdom').focus(); return }
	const makeMain = $('#dom7-main')?.checked
	S.ui.domCheck = { aid, name: v, state: 'wait', makeMain }
	render()
	setTimeout(() => { if (S.ui.domCheck?.name === v) { S.ui.domCheck.state = 'found'; render() } }, 3200)
	setTimeout(() => {
		if (S.ui.domCheck?.name !== v) return
		const a = appOf(aid), ds = dom7List(a)
		ds.push({ name: v, own: true, renews: 89, upload: 100, redirect: makeMain ? false : true })
		if (makeMain) ACT.dom7Main(aid + '|' + (ds.length - 1))
		S.ui.domCheck = null
		toast(v + ' is live', 'Certificate issued.' + (makeMain ? ' It is the main address now.' : ' It sends visitors to the main address.'))
		render()
	}, 5200)
}
ACT.dom7Cancel = () => { S.ui.domCheck = null; render() }

function tabDomains7(a) {
	const web = a.parts.find((p) => p.public)
	if (!web) return `<div class="dm7-empty">${ic('globe')}<p><b>${esc(a.name)} is not reached from the internet</b>, so it has no address. A part gets one when it listens for visitors: its How it runs settings.</p></div>`
	const ds = dom7List(a)
	const mi = ds.findIndex((d) => d.main), m = ds[mi]
	const dc = S.ui.domCheck && S.ui.domCheck.aid === a.id ? S.ui.domCheck : null
	const srv = srvOf(a.server)
	const ip = srv.ip || '144.202.67.223'
	const kind = (d) => (d.own ? 'Your domain' : 'Stackstead address')
	const dns = (d) => (d.own ? `${ic('check', 'sm ok-t')}Points to ${esc(a.server)}` : `${ic('check', 'sm ok-t')}Made by Stackstead`)
	const others = ds.map((d, i) => [d, i]).filter(([d]) => !d.main)
	const ownMain = m && m.own

	const hero = m ? `<section class="dm7-main" aria-label="Main address">
		<div class="dm7-main-l">
			<p class="k">Main address</p>
			<p class="v">${ic('lock', 'ok-t')}<span>${esc(m.name)}</span><button class="btn ghost icon sm" data-act="openSite" data-a="${esc(m.name)}" aria-label="Open" data-tip="Open in a new tab">${ic('external', 'sm')}</button><button class="btn ghost icon sm" data-act="copy" data-what="Address" data-a="https://${esc(m.name)}" aria-label="Copy" data-tip="Copy the address">${ic('copy', 'sm')}</button></p>
			<p class="s">Visitors land here, on ${esc(web.name)}.${others.length ? ` ${others.filter(([d]) => d.redirect).length ? 'The other addresses send them here, keeping the page they asked for.' : ''}` : ''}</p>
		</div>
		<dl class="dm7-facts">
			<div><dt>HTTPS</dt><dd>${ic('check', 'sm ok-t')}Renews by itself in ${m.renews} days</dd></div>
			<div><dt>DNS</dt><dd>${dns(m)}</dd></div>
			<div><dt>Largest upload ${hint('The largest request a visitor can send. Stackstead’s proxy enforces it, so the app needs no nginx for it. Applies to every address that serves ' + web.name + '.')}</dt><dd>${segHTML('domUpload', [[a.id + '|' + mi + '|10', '10 MB'], [a.id + '|' + mi + '|40', '40 MB'], [a.id + '|' + mi + '|100', '100 MB'], [a.id + '|' + mi + '|1024', '1 GB']], a.id + '|' + mi + '|' + m.upload, 'sm')}</dd></div>
		</dl>
	</section>` : ''

	const pending = dc ? `<div class="dm7-wait">
		<div class="dm7-a"><span class="spin" style="display:inline-flex;color:var(--brand)">${dc.state === 'wait' ? ic('spin', 'sm') : ic('check', 'sm ok-t')}</span><b>${esc(dc.name)}</b></div>
		<div class="dm7-rec">
			<p>Add this record where <b>${esc(dc.name)}</b>’s DNS is kept${/^[^.]+\.[^.]+$/.test(dc.name) ? ' (a bare domain takes an A record)' : ''}:</p>
			<div class="cmd"><span>${/^[^.]+\.[^.]+$/.test(dc.name) ? `${esc(dc.name)}  A  ${esc(ip)}` : `${esc(dc.name)}  CNAME  ${esc(m ? m.name : a.address)}`}</span><button class="btn xs" data-act="copy" data-what="DNS record" data-a="${esc(/^[^.]+\.[^.]+$/.test(dc.name) ? ip : m ? m.name : a.address)}">${ic('copy')}Copy</button></div>
			<p class="small ${dc.state === 'wait' ? 'muted' : 'ok-t'}">${dc.state === 'wait' ? 'Checking every few seconds. It usually takes a minute or two; it can take an hour.' : 'Found it. Issuing the certificate…'}</p>
		</div>
		<button class="btn ghost sm" data-act="dom7Cancel">Cancel</button>
	</div>` : ''

	const addRow = dc ? '' : `<div class="dm7-add">
		<input id="newdom" class="input" placeholder="Add a domain: app.example.com" data-enter="newdom" autocomplete="off" spellcheck="false">
		<label class="dm7-chk"><input type="checkbox" id="dom7-main" ${ownMain ? '' : 'checked'}>Make it the main address</label>
		<button class="btn primary sm" data-act="dom7Add" data-a="${a.id}">${ic('plus', 'sm')}Add</button>
	</div>`

	return `<div class="dm7">
		${hero}
		<section class="dm7-sec">
			<div class="sec-h"><h2 class="h2">Every address <span class="sub num">${ds.length}</span></h2></div>
			<div class="dm7-table">
				<div class="dm7-head" aria-hidden="true"><span>Address</span><span>What it does</span><span>HTTPS</span><span>DNS</span><span></span></div>
				${addRow}${pending}
				${ds.map((d, i) => `<div class="dm7-row ${d.main ? 'is-main' : ''}">
					<div class="dm7-a">${ic('lock', 'sm ok-t')}<span><b>${esc(d.name)}</b><span class="kind">${kind(d)}</span></span></div>
					<div class="dm7-do">${d.main ? '<span class="tag brand">Main</span>Serves ' + esc(web.name) : d.redirect ? `Sends visitors to <b>${esc(m.name)}</b>` : 'Serves ' + esc(web.name) + ' too'}</div>
					<div class="dm7-c">${d.renews} days left</div>
					<div class="dm7-c">${dns(d)}</div>
					<div class="dm7-acts">${d.main ? '' : `<button class="btn ghost sm" data-act="dom7Main" data-a="${a.id}|${i}">Make main</button>`}
						${d.main ? '' : `<div class="rel"><button class="btn ghost icon sm" data-act="menu" data-a="dom-${i}" aria-label="More">${ic('more')}</button>${S.ui.menu === 'dom-' + i ? `<div class="menu" style="right:0;top:34px">
							<button data-act="dom7Serve" data-a="${a.id}|${i}">${ic('arrow')}${d.redirect ? 'Serve the app here too' : 'Send visitors to the main address'}</button>
							${d.own ? `<div class="sep"></div><button class="bad-t" data-act="dom7Remove" data-a="${a.id}|${i}">${ic('trash')}Remove</button>` : ''}
						</div>` : ''}</div>`}
					</div>
				</div>`).join('')}
			</div>
			<p class="small muted" style="margin-top:10px">${ds.some((d) => !d.own) ? `The Stackstead address cannot be removed: it keeps working if your domain’s DNS breaks. ` : ''}Certificates come from Let’s Encrypt and renew 30 days before they run out.</p>
		</section>
	</div>`
}
ENTER.newdom = () => (R.tab === 'domains' ? ACT.dom7Add(R.id) : ACT.domAdd(R.id))

// ---------------------------------------------------------------- version b
// The owner on version a (2026-11-30): "seems big and expanded, but does the
// domains also include internal address??", then "do version b and call it
// Addresses". So:
//   - no large card: the main address is the table's first address, marked
//     Main; the upload limit is one line under the table;
//   - "Inside the server": each part's private address, who reaches it, and
//     that the internet cannot; a part outside the server says where it is.
// The tab is called Addresses. Version a stays at #/app/<app>/domains-7a.

const dom7Private = (a, p) => `${a.id}-${p.id}`
function tabDomains7b(a) {
	const web = a.parts.find((p) => p.public)
	const ds = web ? dom7List(a) : []
	const mi = ds.findIndex((d) => d.main), m = ds[mi]
	const dc = S.ui.domCheck && S.ui.domCheck.aid === a.id ? S.ui.domCheck : null
	const ip = srvOf(a.server).ip || '203.0.113.24'
	const bare = (n) => /^[^.]+\.[^.]+$/.test(n)
	const dns = (d) => (d.own ? `${ic('check', 'sm ok-t')}Points to ${esc(a.server)}` : `${ic('check', 'sm ok-t')}Made by Stackstead`)
	const name = (id) => a.parts.find((p) => p.id === id)?.name || id

	const pending = dc ? `<div class="dm7-wait">
		<div class="dm7-a"><span class="spin" style="display:inline-flex;color:var(--brand)">${dc.state === 'wait' ? ic('spin', 'sm') : ic('check', 'sm ok-t')}</span><b>${esc(dc.name)}</b></div>
		<div class="dm7-rec">
			<p>Add this record where <b>${esc(dc.name)}</b>’s DNS is kept${bare(dc.name) ? ' (a bare domain takes an A record)' : ''}:</p>
			<div class="cmd"><span>${bare(dc.name) ? `${esc(dc.name)}  A  ${esc(ip)}` : `${esc(dc.name)}  CNAME  ${esc(m ? m.name : a.address)}`}</span><button class="btn xs" data-act="copy" data-what="DNS record" data-a="${esc(bare(dc.name) ? ip : m ? m.name : a.address)}">${ic('copy')}Copy</button></div>
			<p class="small ${dc.state === 'wait' ? 'muted' : 'ok-t'}">${dc.state === 'wait' ? 'Checking every few seconds. It usually takes a minute or two; it can take an hour.' : 'Found it. Issuing the certificate…'}</p>
		</div>
		<button class="btn ghost sm" data-act="dom7Cancel">Cancel</button>
	</div>` : ''
	const addRow = dc ? '' : `<div class="dm7-add">
		<input id="newdom" class="input" placeholder="Add a domain: app.example.com" data-enter="newdom" autocomplete="off" spellcheck="false">
		<label class="dm7-chk"><input type="checkbox" id="dom7-main" ${m && m.own ? '' : 'checked'}>Make it the main address</label>
		<button class="btn ghost sm" data-act="dom7More" aria-expanded="false">More options</button>
		<button class="btn primary sm" data-act="dom7Add" data-a="${a.id}">${ic('plus', 'sm')}Add</button>
	</div>`

	const outside = web ? `<section class="dm7-sec">
		<div class="sec-h"><h2 class="h2">From the internet <span class="sub num">${ds.length}</span></h2><span class="small muted">Reach ${esc(web.name)} over HTTPS</span></div>
		<div class="dm7-table">
			<div class="dm7-head" aria-hidden="true"><span>Address</span><span>What it does</span><span>HTTPS</span><span>DNS</span><span></span></div>
			${addRow}${pending}
			${[mi, ...ds.map((_, i) => i).filter((i) => i !== mi)].map((i) => { const d = ds[i]; return `<div class="dm7-row ${d.main ? 'is-main' : ''}">
				<div class="dm7-a">${ic('lock', 'sm ok-t')}<span><b>${esc(d.name)}</b><span class="kind">${d.own ? 'Your domain' : 'Stackstead address'}</span></span></div>
				<div class="dm7-do">${d.main ? `<span class="tag brand">Main</span>Visitors land here` : d.redirect ? `Sends visitors to <b>${esc(m.name)}</b>` : 'Serves ' + esc(web.name) + ' too'}</div>
				<div class="dm7-c">${d.renews} days left</div>
				<div class="dm7-c">${dns(d)}</div>
				<div class="dm7-acts">
					${d.main ? `<button class="btn ghost icon sm" data-act="openSite" data-a="${esc(d.name)}" aria-label="Open" data-tip="Open in a new tab">${ic('external', 'sm')}</button><button class="btn ghost icon sm" data-act="copy" data-what="Address" data-a="https://${esc(d.name)}" aria-label="Copy" data-tip="Copy the address">${ic('copy', 'sm')}</button>`
						: `<button class="btn ghost sm" data-act="dom7Main" data-a="${a.id}|${i}">Make main</button>
						<div class="rel"><button class="btn ghost icon sm" data-act="menu" data-a="dom-${i}" aria-label="More">${ic('more')}</button>${S.ui.menu === 'dom-' + i ? `<div class="menu" style="right:0;top:34px">
							<button data-act="dom7Serve" data-a="${a.id}|${i}">${ic('arrow')}${d.redirect ? 'Serve the app here too' : 'Send visitors to the main address'}</button>
							${d.own ? `<div class="sep"></div><button class="bad-t" data-act="dom7Remove" data-a="${a.id}|${i}">${ic('trash')}Remove</button>` : ''}
						</div>` : ''}</div>`}
				</div>
			</div>` }).join('')}
			<div class="dm7-foot">
				<span class="small muted">Largest upload ${hint('The largest request a visitor can send. Stackstead’s proxy enforces it, so the app needs no nginx for it. Applies to every address.')}</span>
				${segHTML('domUpload', [[a.id + '|' + mi + '|10', '10 MB'], [a.id + '|' + mi + '|40', '40 MB'], [a.id + '|' + mi + '|100', '100 MB'], [a.id + '|' + mi + '|1024', '1 GB']], a.id + '|' + mi + '|' + m.upload, 'sm')}
				<span class="spacer"></span>
				<span class="small muted">${ds.some((d) => !d.own) ? 'The Stackstead address stays as a backup if your DNS breaks. ' : ''}Certificates from Let’s Encrypt, renewed 30 days early.</span>
			</div>
		</div>
	</section>` : `<div class="dm7-empty">${ic('globe')}<p><b>${esc(a.name)} is not reached from the internet</b>, so it has no address there. A part gets one when it listens for visitors: its How it runs settings.</p></div>`

	const inside = `<section class="dm7-sec">
		<div class="sec-h"><h2 class="h2">Inside the server <span class="sub num">${a.parts.length}</span></h2><span class="small muted">How ${esc(a.name)}’s parts reach each other, by name, on ${esc(a.server)}</span></div>
		<div class="dm7-table">
			<div class="dm7-head dm7-in" aria-hidden="true"><span>Part</span><span>Private address</span><span>Reached by</span><span>From the internet</span></div>
			${a.parts.map((p) => {
				const by = a.parts.filter((q) => (q.reaches || []).includes(p.id)).map((q) => q.name)
				const addr = p.external ? '' : p.port ? `${dom7Private(a, p)}:${p.port}` : ''
				return `<div class="dm7-row dm7-in">
					<div class="dm7-a">${ic(partIcon(p), 'sm')}<span><b>${esc(p.name)}</b><span class="kind">${esc(p.tech)}</span></span></div>
					<div class="dm7-c">${p.external ? `<span class="muted">Not on the server: ${esc(p.tech.split(',')[0])}</span>` : addr ? `<code class="mono dm7-pa">${esc(addr)}</code><button class="btn ghost icon sm" data-act="copy" data-what="Address" data-a="${esc(addr)}" aria-label="Copy" data-tip="Copy">${ic('copy', 'sm')}</button>` : `<span class="muted">Listens on nothing; it only reaches others</span>`}</div>
					<div class="dm7-c">${p.public ? `Visitors, through Stackstead’s proxy${by.length ? ', and ' + esc(by.join(', ')) : ''}` : by.length ? esc(by.join(", ")) : `<span class="muted">${addr ? "Nothing yet" : "No one: it reaches out, nothing reaches it"}</span>`}</div>
					<div class="dm7-c">${p.external ? '<span class="muted">Its own service</span>' : p.public ? `${ic('globe', 'sm')}Only through ${m ? esc(m.name) : 'its address'}` : `${ic('lock', 'sm ok-t')}Closed`}</div>
				</div>`
			}).join('')}
		</div>
		<p class="small muted" style="margin-top:10px">These names work only between ${esc(a.name)}’s own parts. Stackstead writes them into variables for you, like DATABASE_URL, and they follow if a part moves.</p>
	</section>`

	return `<div class="dm7">${outside}${inside}</div>`
}
// #2093: only a path of the host, a password, www, http and Cloudflare's proxy (AppDomains.tsx).
ACT.dom7More = () => toast('More options', 'Only this path, a password, www, http to https, and Cloudflare’s proxy.', 'brand')
