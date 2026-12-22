// Add an app from an image or a Compose file (#192, piece 1; drawn 2026-12-12).
// Only the first step is new: the image's name, or the pasted file and any
// files it mounts. After "Read it" the page is Add an app's own proposal, as
// for a repository, less what only a repository has (where it builds, a
// push that deploys).

window.SOURCES = {
	'uptime-kuma': { name: 'Uptime Kuma', what: 'Uptime monitor', full: 'louislam/uptime-kuma:1', kind: 'image' },
	plausible: { name: 'Plausible', what: 'Web analytics', full: 'Pasted Compose file, 3 services', kind: 'compose' },
}

Object.assign(READS, {
	'uptime-kuma': {
		port: 3001,
		found: [
			['The image <code>louislam/uptime-kuma:1</code> on Docker Hub, public'],
			['Version <code>1.23.16</code> today; <code>:1</code> follows new 1.x versions'],
			['It answers on port <code>3001</code> (<code>EXPOSE</code> in the image) and checks itself (<code>HEALTHCHECK</code>)'],
			['It keeps its data in <code>/app/data</code> (<code>VOLUME</code> in the image)'],
			['Built for amd64 and arm64'],
		],
		parts: [
			{ id: 'web', name: 'Uptime Kuma', kind: 'web', line: '<code>louislam/uptime-kuma:1</code>, answers on port 3001; <code>/app/data</code> is a volume, backed up', mem: 256, public: true },
		],
		leftOut: [],
		vars: [],
		data: true,
	},
	plausible: {
		port: 8000,
		found: [
			['A Compose file with 3 services: <code>plausible</code>, <code>plausible_db</code>, <code>plausible_events_db</code>'],
			['Every service uses a ready image, so nothing is built'],
			['<code>ghcr.io/plausible/community-edition:v3.0.1</code>, answering on port <code>8000</code>'],
			['<code>postgres:16-alpine</code> and <code>clickhouse/clickhouse-server:24.12-alpine</code>'],
			['3 files mounted from the folder beside it: pasted below'],
			['<code>plausible-conf.env</code> is not read; its 3 variables are listed under What it needs'],
		],
		parts: [
			{ id: 'web', name: 'Plausible', kind: 'web', line: '<code>community-edition:v3.0.1</code>, answers on port 8000', mem: 512, public: true },
			{ id: 'pg', name: 'PostgreSQL 16', kind: 'db', line: 'Run by Stackstead: backed up nightly, upgrades offered when safe', mem: 256, managed: true },
			{ id: 'ch', name: 'ClickHouse', kind: 'db', line: 'A plain part: <code>event-data</code> and <code>event-logs</code> are volumes, backed up; reads the 3 files below', mem: 1024 },
		],
		leftOut: [],
		vars: [
			{ k: 'BASE_URL', to: 'set', note: 'Its address' },
			{ k: 'SECRET_KEY_BASE', to: 'set', note: 'Made for it, 64 characters' },
			{ k: 'TOTP_VAULT_KEY', to: 'set', note: 'Made for it, 32 bytes' },
			{ k: 'DATABASE_URL', to: 'set', note: 'From PostgreSQL 16' },
			{ k: 'CLICKHOUSE_DATABASE_URL', to: 'set', note: 'From ClickHouse, as the file writes it' },
			{ k: 'MAILER_EMAIL', to: 'empty', note: 'No mail until it has a value, or turn on Mail' },
		],
		mounts: [
			['clickhouse/logs.xml', '/etc/clickhouse-server/config.d/logs.xml'],
			['clickhouse/ipv4-only.xml', '/etc/clickhouse-server/config.d/ipv4-only.xml'],
			['clickhouse/low-resources.xml', '/etc/clickhouse-server/config.d/low-resources.xml'],
		],
		data: true,
	},
})

const PLAUSIBLE_YAML = `services:
  plausible_db:
    image: postgres:16-alpine
    restart: always
    volumes:
      - db-data:/var/lib/postgresql/data
    environment:
      - POSTGRES_PASSWORD=postgres

  plausible_events_db:
    image: clickhouse/clickhouse-server:24.12-alpine
    restart: always
    volumes:
      - event-data:/var/lib/clickhouse
      - event-logs:/var/log/clickhouse-server
      - ./clickhouse/logs.xml:/etc/clickhouse-server/config.d/logs.xml:ro
      - ./clickhouse/ipv4-only.xml:/etc/clickhouse-server/config.d/ipv4-only.xml:ro
      - ./clickhouse/low-resources.xml:/etc/clickhouse-server/config.d/low-resources.xml:ro

  plausible:
    image: ghcr.io/plausible/community-edition:v3.0.1
    restart: always
    command: sh -c "/entrypoint.sh db createdb && /entrypoint.sh db migrate && /entrypoint.sh run"
    depends_on: [plausible_db, plausible_events_db]
    ports:
      - 80:8000
    env_file: plausible-conf.env

volumes:
  db-data:
  event-data:
  event-logs:`

const isSrc = () => S.add.code === 'image' || S.add.code === 'compose'
const srcSeg = () => segHTML('codeFrom', [['gh', ic('github', 'sm') + 'GitHub'], ['image', 'An image'], ['compose', 'A Compose file'], ['dokploy', 'From Dokploy']], S.add.code, 'sm')

ACT.codeFrom = (v) => {
	if (v === 'dokploy') return go('moves')
	const keep = S.add.from
	resetAdd()
	S.add.from = keep
	S.add.code = v
	render()
	setTimeout(() => $(v === 'image' ? '#addimg' : v === 'compose' ? '#addyaml' : '#addq')?.focus(), 30)
}
INPUT.addImg = (v) => { S.add.img = v; S.add.srcName = ''; drawLook() }
INPUT.addYaml = (v) => { S.add.yaml = v; const el = $('#yaml-count'); if (el) el.innerHTML = yamlCount() }
INPUT.addSrcName = (v) => { S.add.srcName = v }
INPUT.addMount = (v, el) => { S.add.mounts[el.dataset.k] = v; const row = el.closest('.mnt'); if (row) row.querySelector('.mnt-state').innerHTML = mountState(el.dataset.k) }
ACT.addTryImage = () => { S.add.img = 'louislam/uptime-kuma:1'; render(); const el = $('#addimg'); if (el) el.value = S.add.img; drawLook() }
ACT.addTryYaml = () => { S.add.yaml = PLAUSIBLE_YAML; render(); const el = $('#addyaml'); if (el) el.value = S.add.yaml }
ACT.addPasteAll = () => { for (const [f] of READS.plausible.mounts) S.add.mounts[f] = '<clickhouse>…</clickhouse>'; render(); for (const el of $$('[data-in="addMount"]')) el.value = S.add.mounts[el.dataset.k] || '' }

/** What the image's name finds, read from its registry as you type. */
function imageLook() {
	const v = S.add.img.trim()
	if (!v) return ''
	if (/uptime-kuma/.test(v)) return `${ic('check', 'sm ok-t')} <span><b>Public on Docker Hub.</b> Uptime Kuma 1.23.16, answers on port 3001, keeps its data in <code>/app/data</code>. amd64 and arm64.</span>`
	if (!v.includes(':')) return `${ic('check', 'sm ok-t')} <span><b>Found.</b> No tag given, so <code>:latest</code>, which changes under you. Name a version, such as <code>${esc(v)}:1</code>.</span>`
	return `${ic('spin', 'spin sm muted')} <span class="muted">Looking for <code>${esc(v)}</code>…</span>`
}
function drawLook() { const el = $('#img-look'); if (el) el.innerHTML = imageLook() }
function yamlCount() {
	const y = S.add.yaml.trim()
	if (!y) return 'Paste the whole file, as the project publishes it.'
	// Services are the keys two spaces in, under services: only (volumes: has keys too).
	const block = (y.split(/^services:\s*$/m)[1] || '').split(/^\S/m)[0]
	const svcs = (block.match(/^ {2}[a-z0-9_.-]+:\s*$/gim) || []).length
	return `${y.split('\n').length} lines${svcs ? `, ${svcs} ${svcs === 1 ? 'service' : 'services'}` : ''}. Nothing runs until you choose Deploy.`
}
function mountState(f) { return (S.add.mounts[f] || '').trim() ? `${ic('check', 'sm ok-t')}<span class="small">Pasted</span>` : `<span class="small warn-t">Needed</span>` }

ACT.readSource = () => {
	const A = S.add
	const id = A.code === 'image' ? (/uptime-kuma/.test(A.img) ? 'uptime-kuma' : null) : (/plausible/.test(A.yaml) ? 'plausible' : null)
	if (!id) { toast('Drawn for two examples', A.code === 'image' ? 'Try louislam/uptime-kuma:1.' : "Use Plausible's file.", 'brand'); return }
	A.repo = id; A.shown = 0; A.phase = 'reading'; A.keep = {}; A.mem = {}; A.vals = {}; A.showAll = false; A.where = 'server'
	A.auto = A.code === 'image'
	render()
	const step = () => {
		if (S.add.repo !== id || S.add.phase !== 'reading') return
		S.add.shown++
		if (S.add.shown >= READS[id].found.length) {
			S.add.phase = 'ready'
			const fit = bestServer()
			S.add.server = S.add.from && freeMb(srvOf(S.add.from)) >= addBooked() ? S.add.from : fit ? fit.id : null
			S.add.backup = READS[id].data
			render()
			setTimeout(() => $('#add-proposal')?.scrollIntoView({ behavior: 'smooth', block: 'start' }), 60)
			return
		}
		render()
		setTimeout(step, 380)
	}
	setTimeout(step, 380)
}
ACT.addChangeSrc = () => { const A = S.add; A.repo = null; A.phase = 'pick'; render({ top: true }) }

/** "Where its code is" for an image or a Compose file. */
function sourcePickHTML() {
	const A = S.add, src = SOURCES[A.repo]
	const chosen = A.repo && src
		? `<div class="line" style="margin-top:12px;border-radius:12px;background:var(--fill);padding:10px 14px">${ic(A.code === 'image' ? 'box' : 'list')}<span style="flex:1;min-width:0"><b>${esc(nameOf())}</b> <span class="mono small muted">${esc(src.full)}</span></span><button class="ulink small" data-act="addChangeSrc">Change</button></div>`
		: ''
	if (chosen) return `<section><h2 class="h2">Where its code is</h2><div style="margin-top:10px">${srcSeg()}</div>${chosen}</section>`
	const nameRow = `<label class="field" style="display:block;margin-top:16px;max-width:320px"><span class="small muted">Its name</span><input class="input" style="margin-top:4px" placeholder="${A.code === 'image' ? 'Taken from the image' : 'Taken from the file'}" value="${esc(A.srcName)}" data-in="addSrcName"></label>`
	const body = A.code === 'image'
		? `<label class="searchbox" style="margin-top:14px;display:block;max-width:520px">${ic('box', 'sm')}<input id="addimg" class="input mono" placeholder="An image and its version, such as louislam/uptime-kuma:1" value="${esc(A.img)}" data-in="addImg" autocomplete="off" spellcheck="false"></label>
			<p class="small" id="img-look" style="margin-top:8px;display:flex;gap:6px;align-items:baseline;min-height:20px">${imageLook()}</p>
			<p class="small muted" style="margin-top:4px">Docker Hub, GitHub's registry or another. A private one asks for its login next. <button class="ulink small" data-act="addTryImage">Try louislam/uptime-kuma:1</button></p>`
		: `<div style="margin-top:14px;max-width:760px"><textarea id="addyaml" class="input mono" rows="${A.yaml ? 16 : 9}" style="width:100%;height:auto;min-height:${A.yaml ? 340 : 200}px;resize:vertical;line-height:1.5;padding:10px 12px" placeholder="services:&#10;  app:&#10;    image: …" data-in="addYaml" spellcheck="false">${esc(A.yaml)}</textarea></div>
			<p class="small muted" id="yaml-count" style="margin-top:6px">${yamlCount()}</p>
			<p class="small muted" style="margin-top:4px">Ready images only: a service that builds from source needs its repository, so choose GitHub for it. <button class="ulink small" data-act="addTryYaml">Use Plausible's file</button></p>`
	const ready = A.code === 'image' ? A.img.trim() : A.yaml.trim()
	return `<section><h2 class="h2">Where its code is</h2><div style="margin-top:10px">${srcSeg()}</div>${body}${nameRow}
		<p style="margin-top:16px"><button class="btn primary" data-act="readSource" ${ready ? '' : 'disabled'}>Read it</button></p></section>`
}

/** Files the pasted Compose file mounts from beside it: each pasted becomes a file the part reads. */
function mountsHTML(rd) {
	if (!rd.mounts || !rd.mounts.length) return ''
	const left = rd.mounts.filter(([f]) => !(S.add.mounts[f] || '').trim()).length
	return `<section class="sec"><h2 class="h2">Files it reads <span class="sub">${left ? left + ' to paste' : 'all pasted'}</span></h2>
		<p class="small muted" style="margin-top:6px">The file mounts these from the folder beside it on a computer; Stackstead has no such folder, and ClickHouse does not start without them. Paste each as the project publishes it; each becomes a file the part reads. ${left ? `<button class="ulink small" data-act="addPasteAll">Paste the three from Plausible's repository</button>` : ''}</p>
		${rd.mounts.map(([f, to]) => `<div class="mnt" style="margin-top:12px"><div class="row-flex" style="justify-content:space-between;gap:8px;flex-wrap:wrap"><span><code>${esc(f)}</code> <span class="small muted">read at <code>${esc(to)}</code></span></span><span class="mnt-state row-flex" style="gap:6px">${mountState(f)}</span></div>
			<textarea class="input mono" rows="${(S.add.mounts[f] || '').trim() ? 2 : 3}" style="width:100%;height:auto;min-height:64px;margin-top:6px;resize:vertical;padding:8px 12px" placeholder="Paste ${esc(f.split('/').pop())}" data-in="addMount" data-k="${esc(f)}" spellcheck="false">${esc(S.add.mounts[f] || '')}</textarea></div>`).join('')}
	</section>`
}
