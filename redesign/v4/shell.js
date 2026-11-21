// The frame of version 4: version 3's sidebar structure (workspace, Find
// anything, New, the areas in groups, the control server's health, Settings,
// you) in the new look, and the bar above the page. A page says where it is:
//   window.PAGE = { area: 'home', crumbs: ['Home'] }
// The workspace and the names are the owner's own (redesign/real-inventory.md).
;(() => {
	const P = window.PAGE || {}
	const icon = (name, cls = '') => `<svg class="icon ${cls}"><use href="#i-${name}"/></svg>`

	const AREAS = [
		{ id: 'home', label: 'Home', icon: 'house', href: 'home.html' },
		{ id: 'activity', label: 'Activity', icon: 'list-checks' },
		{ group: 'Apps' },
		{ id: 'projects', label: 'Projects', icon: 'folders' },
		{ id: 'deployments', label: 'Deployments', icon: 'rocket', count: '1', tone: 'run', title: '1 deployment is running' },
		{ group: 'Infrastructure' },
		{ id: 'servers', label: 'Servers', icon: 'server' },
		{ id: 'domains', label: 'Domains', icon: 'globe' },
		{ id: 'backups', label: 'Backups', icon: 'shield-check' },
		{ group: 'Monitoring' },
		{ id: 'alerts', label: 'Alerts', icon: 'bell-ring', count: '1', tone: 'warn', title: '1 alert is open' },
		{ id: 'metrics', label: 'Metrics', icon: 'chart-line' },
		{ id: 'logs', label: 'Logs', icon: 'scroll-text' },
		{ id: 'uptime', label: 'Uptime', icon: 'heart-pulse' },
	]

	const links = AREAS.map((a) => {
		if (a.group) return `<div class="nav-label">${a.group}</div>`
		const here = a.id === P.area ? ' aria-current="page"' : ''
		const count = a.count ? `<span class="bubble ${a.tone}" title="${a.title}">${a.count}</span>` : ''
		return `<a class="nav" href="${a.href || '#'}"${here}>${icon(a.icon)}${a.label}${count}</a>`
	}).join('')

	const side = `
	<aside class="side" aria-label="Stackstead">
		<button class="ws" title="Switch workspace"><span class="tile">KS</span><span class="who"><b>Krafty Sprouts Media</b><span>16 apps, 2 servers</span></span>${icon('chevrons-up-down')}</button>
		<a class="find" href="#">${icon('search')}<span>Find anything</span><kbd>Ctrl K</kbd></a>
		<a class="new" href="#">${icon('plus')}New</a>
		<nav class="links">${links}</nav>
		<div class="foot">
			<span class="health"><span class="pill ok" style="height:20px;padding:0 8px;font-size:11.5px">Healthy</span>Control server, v0.4.0</span>
			<a class="nav" href="#">${icon('settings')}Settings</a>
			<button class="me" title="Your account"><span class="tile">K</span><span class="who"><b>Kingsley</b><span>Owner</span></span>${icon('chevrons-up-down')}</button>
		</div>
	</aside>`

	const crumbs = (P.crumbs || []).map((c, i, all) => (i === all.length - 1 ? `<b>${c}</b>` : `${c} / `)).join('')
	const bar = `
	<header class="bar">
		<button class="btn icon-only ghost menu-btn" id="menu" title="Show the menu">${icon('menu')}</button>
		<nav class="crumbs" aria-label="Where you are">${crumbs}</nav>
		<span class="spacer"></span>
		<a class="pill run wide-only" href="#">1 deploying</a>
		<a class="btn icon-only" href="#" title="1 alert is open">${icon('bell')}<span class="pip">1</span></a>
		<button class="btn" title="Ask the assistant about this page">${icon('sparkles', 'ai')}<span class="wide-only">Assistant</span></button>
	</header>`

	const page = document.querySelector('main.page')
	const app = document.createElement('div')
	app.className = 'app'
	app.innerHTML = `${side}<div class="main">${bar}</div>`
	document.body.prepend(app)
	app.querySelector('.main').append(page)
	document.getElementById('menu').addEventListener('click', () => app.classList.toggle('menu-open'))
	page.addEventListener('click', () => app.classList.remove('menu-open'))

	// The two tones to choose from. ?tone=mist or the switch on the page;
	// remembered on this computer.
	const root = document.documentElement
	const asked = new URLSearchParams(location.search).get('tone')
	let saved = null
	try {
		saved = localStorage.getItem('ss-v4-tone')
	} catch {}
	const setTone = (t) => {
		if (t === 'mist') root.dataset.tone = 'mist'
		else delete root.dataset.tone
		document.querySelectorAll('[data-tone-pick]').forEach((b) => b.setAttribute('aria-pressed', String(b.dataset.tonePick === (t || 'paper'))))
		try {
			localStorage.setItem('ss-v4-tone', t || 'paper')
		} catch {}
	}
	setTone(asked || saved || 'paper')
	document.querySelectorAll('[data-tone-pick]').forEach((b) => b.addEventListener('click', () => setTone(b.dataset.tonePick)))
	// ?shot hides the drawing's own controls, for pictures.
	if (new URLSearchParams(location.search).has('shot')) document.querySelectorAll('.demo').forEach((d) => d.remove())
	window.Shell = { icon }
})()
