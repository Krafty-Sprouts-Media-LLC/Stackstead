// Stackstead redesign, attempt 2.
// Builds the parts every screen shares: the sidebar, the bar on top and the theme.
// A page sets window.PAGE before this file runs:
//   { area: 'projects', thing: 'service', section: 'overview', crumbs: ['Customer Portal', 'production', 'booking-api'] }
// Leave `thing` out on a top-level page (Home, Projects, Servers and so on).
;(() => {
	const P = window.PAGE || {}
	const icon = (name, cls = '') => `<svg class="icon ${cls}" aria-hidden="true"><use href="#i-${name}"/></svg>`

	// The platform's menu: daily links first, then infrastructure, then monitoring.
	const AREAS = [
		{ id: 'home', label: 'Home', icon: 'house', href: 'index.html' },
		{ id: 'activity', label: 'Activity', icon: 'list-checks', href: 'activity.html' },
		{ group: 'Apps' },
		{ id: 'projects', label: 'Projects', icon: 'folders', href: 'projects.html' },
		{ id: 'deployments', label: 'Deployments', icon: 'rocket', count: '1', tone: 'run', title: '1 deployment is running', href: 'deployments.html' },
		{ id: 'templates', label: 'Templates', icon: 'layout-template' },
		{ group: 'Infrastructure' },
		{ id: 'servers', label: 'Servers', icon: 'server', href: 'servers.html' },
		{ id: 'domains', label: 'Domains', icon: 'globe', href: 'domains.html' },
		{ id: 'backups', label: 'Backups', icon: 'shield-check', href: 'backups.html' },
		{ group: 'Monitoring' },
		{ id: 'alerts', label: 'Alerts', icon: 'bell-ring', count: '6', tone: 'warn', title: '6 alerts are open', href: 'alerts.html' },
		{ id: 'metrics', label: 'Metrics', icon: 'chart-line', href: 'metrics.html' },
		{ id: 'logs', label: 'Logs', icon: 'scroll-text', href: 'logs.html' },
		{ id: 'uptime', label: 'Uptime', icon: 'heart-pulse', href: 'uptime.html' },
		{ group: 'Assistant' },
		{ id: 'assistant', label: 'Approvals & AI', icon: 'sparkles', count: '3', tone: 'accent', title: '3 changes wait for your approval', href: 'approvals.html' },
	]

	// What each kind of thing lists when you open one.
	const THINGS = {
		service: {
			back: 'Customer Portal',
			backHref: 'project.html',
			backTitle: 'Back to the project',
			switchTitle: 'Switch to another service in production',
			name: 'booking-api',
			tone: 'warn',
			groups: [
				{
					items: [
						['overview', 'Overview', '', '', 'service.html'],
						['deployments', 'Deployments', '6', '', 'service-deployments.html'],
						['logs', 'Logs', '', '', 'service-logs.html'],
						['metrics', 'Metrics', '', '', 'service-metrics.html'],
						['terminal', 'Terminal', '', '', 'service-terminal.html'],
						['backups', 'Backups', '', '', 'service-backups.html'],
					],
				},
				{
					label: 'Setup',
					items: [
						['source', 'Source & build', '', '', 'service-source.html'],
						['variables', 'Environment variables', '14', '', 'service-variables.html'],
						['domains', 'Domains & routing', '3', '', 'service-domains.html'],
						['storage', 'Storage', '1', '', 'service-storage.html'],
						['health', 'Health check', '', '', 'service-health.html'],
						['resources', 'Resources & scaling', '', '', 'service-resources.html'],
						['workers', 'Workers & scheduled jobs', '', '', 'service-workers.html'],
						['networking', 'Networking', '', '', 'service-networking.html'],
						['deploy', 'Deploy behaviour', '', '', 'service-deploy-behaviour.html'],
						['notifications', 'Notifications', '', '', 'service-notifications.html'],
						['danger', 'Danger zone', '', 'danger', 'service-danger.html'],
					],
				},
			],
			siblings: {
				label: 'Also in production',
				items: [
					['portal-web', 'ok', 'Next.js'],
					['orders-db', 'ok', 'PostgreSQL 18', 'database.html'],
				],
			},
		},
		// A database is a service in its project. Source, domains, workers and deploy behaviour
		// do not apply to it; connecting, its data, its version and its engine settings do.
		database: {
			back: 'Customer Portal',
			backHref: 'project.html',
			backTitle: 'Back to the project',
			switchTitle: 'Switch to another service in production',
			name: 'orders-db',
			tone: 'ok',
			groups: [
				{
					items: [
						['overview', 'Overview', '', '', 'database.html'],
						['connect', 'Connect', '1', '', 'database-connect.html'],
						['data', 'Data', '', '', 'database-data.html'],
						['logs', 'Logs'],
						['metrics', 'Metrics'],
						['backups', 'Backups'],
					],
				},
				{
					label: 'Setup',
					items: [
						['version', 'Version & upgrade', '', '', 'database-version.html'],
						['import', 'Import & export', '', '', 'database-import.html'],
						['settings', 'Settings', '', '', 'database-settings.html'],
						['storage', 'Storage', '1'],
						['resources', 'Resources'],
						['networking', 'Networking'],
						['notifications', 'Notifications'],
						['danger', 'Danger zone', '', 'danger'],
					],
				},
			],
			siblings: {
				label: 'Also in production',
				items: [
					['portal-web', 'ok', 'Next.js'],
					['booking-api', 'warn', 'Laravel', 'service.html'],
				],
			},
		},
		project: {
			back: 'Projects',
			backHref: 'projects.html',
			backTitle: 'Back to all projects',
			switchTitle: 'Switch to another project',
			name: 'Customer Portal',
			tone: 'warn',
			groups: [
				{
					items: [
						['services', 'Services', '3', '', 'project.html'],
						['environments', 'Environments', '', '', 'project-environments.html'],
						['variables', 'Shared variables', '6', '', 'project-variables.html'],
						['previews', 'Preview environments', '1', '', 'project-previews.html'],
						['backups', 'Backups', '', '', 'project-backups.html'],
						['settings', 'Settings', '', '', 'project-settings.html'],
					],
				},
			],
			siblings: {
				label: 'Services in production',
				items: [
					['portal-web', 'ok', 'Next.js'],
					['booking-api', 'warn', 'Laravel', 'service.html'],
					['orders-db', 'ok', 'PostgreSQL 18', 'database.html'],
				],
			},
		},
		server: {
			back: 'Servers',
			backHref: 'servers.html',
			backTitle: 'Back to all servers',
			switchTitle: 'Switch to another server',
			name: 'edge-01',
			tone: 'warn',
			groups: [
				{
					items: [
						['overview', 'Overview', '', '', 'server.html'],
						['services', 'Services', '6', '', 'server-services.html'],
						['docker', 'Docker', '', '', 'server-docker.html'],
						['proxy', 'Proxy & certificates', '5', '', 'server-proxy.html'],
						['security', 'Security', '', '', 'server-security.html'],
						['maintenance', 'Maintenance', '', '', 'server-maintenance.html'],
						['builds', 'Builds', '', '', 'server-builds.html'],
						['terminal', 'Terminal', '', '', 'server-terminal.html'],
						['settings', 'Settings', '', '', 'server-settings.html'],
					],
				},
			],
			siblings: {
				label: 'Other servers',
				items: [
					['main-01', 'ok', 'Apps'],
					['build-01', 'ok', 'Builds'],
					['old-web-02', 'err', 'Offline'],
					['control-01', 'ok', 'Control', 'server-control.html'],
				],
			},
		},
		// An area with sections of its own. It has no way back and nothing to switch to.
		backups: {
			name: 'Backups',
			tone: 'warn',
			groups: [
				{
					items: [
						['coverage', 'Coverage', '', '', 'backups.html'],
						['runs', 'Runs', '', '', 'backup-runs.html'],
						['policies', 'Policies', '3', '', 'backup-policies.html'],
						['storage', 'Storage', '2', '', 'backup-storage.html'],
						['tests', 'Restore tests', '', '', 'backup-tests.html'],
						['key', 'Recovery key', '', '', 'backup-key.html'],
					],
				},
			],
		},
		assistant: {
			name: 'Approvals & AI',
			tone: 'run',
			groups: [
				{
					items: [
						['approvals', 'Waiting for you', '3', '', 'approvals.html'],
						['conversations', 'Conversations', '', '', 'assistant.html'],
						['settings', 'What it may do', '', '', 'ai-settings.html'],
						['clients', 'AI clients', '2', '', 'ai-clients.html'],
					],
				},
			],
		},
		// Settings: the workspace, what it is connected to, the installation, and you.
		// Only the people side is drawn so far; the other sections are named and not linked.
		settings: {
			name: 'Settings',
			tone: 'idle',
			groups: [
				{
					label: 'Workspace',
					items: [
						['general', 'General', '', '', 'workspace-general.html'],
						['members', 'Members & roles', '3', '', 'members.html'],
						['tokens', 'API tokens', '4', '', 'tokens.html'],
						['usage', 'Usage & costs'],
					],
				},
				{
					label: 'Integrations',
					items: [
						['connections', 'All connections', '7', '', 'connections.html'],
						['git', 'Git', '2', '', 'git.html'],
						['registries', 'Registries', '3', '', 'registries.html'],
						['dns', 'DNS', '1', '', 'dns.html'],
						['cloud', 'Cloud providers', '1', '', 'cloud.html'],
						['mail', 'Mail', '1', '', 'mail.html'],
						['notifications', 'Notifications', '3', '', 'alert-channels.html'],
						['ai', 'AI provider', '', '', 'ai-settings.html'],
						['mcp', 'AI clients', '2', '', 'ai-clients.html'],
					],
				},
				{
					label: 'Platform',
					items: [
						['control', 'Control server', '', '', 'server-control.html'],
						['updates', 'Updates', '1', '', 'updates.html'],
						['security', 'Rules & address', '', '', 'platform-rules.html'],
						['retention', 'Retention', '', '', 'retention.html'],
						['health', 'Health & what leaves', '', '', 'health.html'],
						['people', 'People', '6', '', 'installation-people.html'],
						['workspaces', 'Workspaces', '2', '', 'workspaces.html'],
					],
				},
				{
					label: 'You',
					items: [['account', 'Your account', '', '', 'account.html']],
				},
			],
		},
		alerts: {
			name: 'Alerts',
			tone: 'warn',
			groups: [
				{
					items: [
						['open', 'Open', '6', '', 'alerts.html'],
						['history', 'History', '', '', 'alerts-history.html'],
						['rules', 'Rules', '7', '', 'alert-rules.html'],
						['channels', 'Where alerts go', '3', '', 'alert-channels.html'],
					],
				},
			],
		},
		uptime: {
			name: 'Uptime',
			tone: 'warn',
			groups: [
				{
					items: [
						['checks', 'Checks', '9', '', 'uptime.html'],
						['status', 'Status pages', '2', '', 'status-page.html'],
						['planned', 'Planned work', '1', '', 'status-page.html'],
					],
				},
			],
		},
		metrics: {
			name: 'Metrics',
			tone: 'warn',
			groups: [
				{
					items: [
						['use', 'What is in use', '', '', 'metrics.html'],
						['compare', 'Compare', '', '', 'metrics-compare.html'],
						['requests', 'Requests', '', '', 'requests.html'],
					],
				},
				{
					label: 'Saved views',
					items: [
						['v-portal', 'Portal at a glance', '', '', 'metrics-compare.html'],
						['v-memory', 'Memory on main-01'],
					],
				},
			],
		},
		logs: {
			name: 'Logs',
			tone: 'ok',
			groups: [
				{
					items: [['search', 'Search', '', '', 'logs.html']],
				},
				{
					label: 'Saved searches',
					items: [
						['s-errors', 'Errors everywhere'],
						['s-booking', 'Booking timeouts', 'tells you', '', 'logs.html?line=open'],
						['s-signin', 'Failed sign-ins'],
					],
				},
			],
		},
	}

	function plat(current = P.area, cls = '') {
		const links = AREAS.map((a) => {
			if (a.group) return `<div class="nav-label">${a.group}</div>`
			const here = a.id === current ? ' aria-current="page"' : ''
			const dot = a.count ? ` data-dot="${a.tone}" title="${a.title}"` : ''
			const count = a.count ? `<span class="bubble ${a.tone === 'warn' ? '' : a.tone}">${a.count}</span>` : ''
			return `<a class="nav" href="${a.href || '#'}"${here}${dot}>${icon(a.icon)}${a.label}${count}</a>`
		}).join('')
		return `
		<nav class="plat ${cls}" aria-label="Stackstead">
			<button class="ws" title="Switch workspace"><span class="ws-tile">HP</span><span class="ws-text"><b>Harbour &amp; Pine Studio</b><span>Self-hosted</span></span>${icon('chevrons-up-down')}</button>
			<a class="find" href="search.html">${icon('search')}<span>Find anything</span><kbd>Ctrl K</kbd></a>
			<a class="btn btn-primary new" href="new-menu.html">${icon('plus')}New</a>
			<div class="plat-links">${links}</div>
			<div class="plat-foot">
				<span class="state ok">control-01 healthy</span>
				<a class="nav" href="members.html"${current === 'settings' ? ' aria-current="page"' : ''}>${icon('settings')}Settings</a>
				<button class="me" title="Your account, guidance hints and theme"><span class="ws-tile">K</span><span class="ws-text"><b>Kingsley</b><span>Owner</span></span>${icon('chevrons-up-down')}</button>
			</div>
		</nav>`
	}

	function pnav(kind = P.thing, section = P.section) {
		const t = THINGS[kind]
		if (!t) return ''
		const groups = t.groups
			.map((g) => {
				const label = g.label ? `<div class="sec-label">${g.label}</div>` : ''
				const items = g.items
					.map(([id, text, count, cls, href]) => {
						const here = id === section ? ' aria-current="page"' : ''
						return `<a class="sec ${cls || ''}" href="${href || '#'}"${here}>${text}${count ? `<span class="count">${count}</span>` : ''}</a>`
					})
					.join('')
				return label + items
			})
			.join('')
		const sib = t.siblings
			? `<div class="siblings"><div class="sec-label">${t.siblings.label}</div>${t.siblings.items
					.map(([name, tone, kind2, href]) => `<a class="sec" href="${href || '#'}"><span class="state ${tone} plain">${name}</span><span class="count">${kind2}</span></a>`)
					.join('')}</div>`
			: ''
		return `
		<nav class="pnav" aria-label="${t.name}">
			${t.back ? `<a class="back" href="${t.backHref || '#'}" title="${t.backTitle}">${icon('arrow-left')}${t.back}</a>` : ''}
			${
				t.switchTitle
					? `<button class="thing-name" title="${t.switchTitle}"><span class="state ${t.tone}">${t.name}</span>${icon('chevrons-up-down')}</button>`
					: `<div class="thing-name"><span class="state ${t.tone}">${t.name}</span></div>`
			}
			${groups}
			${sib}
		</nav>`
	}

	function bar() {
		// The workspace is named once, in the sidebar, so the path starts below it.
		// Inside a thing each step can switch to its neighbours; a top-level page is just its name.
		const crumbs = (P.crumbs || [])
			.map((c, i, all) => {
				const last = i === all.length - 1
				const step = P.thing && !P.plainPath
					? `<button class="crumb ${last ? 'here' : ''}">${c}${icon('chevrons-up-down')}</button>`
					: `<span class="crumb ${last ? 'here' : ''}">${c}</span>`
				return step + (last ? '' : '<span class="sep">/</span>')
			})
			.join('')
		return `
		<header class="bar">
			<button class="btn btn-ghost btn-icon" id="menu" title="Show or fold the menu" style="margin-left:-8px">${icon('panel-left')}</button>
			<nav class="crumbs" aria-label="Where you are">${crumbs}</nav>
			<span class="bar-spacer"></span>
			<a class="state run pill" href="deployments.html">1 deploying</a>
			<a class="btn btn-icon" href="bell.html" title="6 alerts are open">${icon('bell')}<span class="bubble">6</span></a>
			<button class="btn btn-icon" id="theme" title="Switch between light and dark">${icon('moon', 'when-light')}${icon('sun', 'when-dark')}</button>
			<button class="btn" title="Ask the assistant about this page">${icon('sparkles', 'ai')}Assistant</button>
		</header>`
	}

	// Theme: the button in the bar, remembered on this computer. ?theme=dark forces it.
	const root = document.documentElement
	const asked = new URLSearchParams(location.search).get('theme')
	let saved = null
	try {
		saved = localStorage.getItem('ss-theme')
	} catch {}
	if ((asked || saved) === 'dark') root.dataset.theme = 'dark'

	window.Shell = { plat, pnav, bar, icon }
	if (P.manual) return

	const page = document.querySelector('main.page')
	const app = document.createElement('div')
	app.className = 'app'
	app.innerHTML = `<aside class="side">${plat()}${pnav()}</aside><div class="main">${bar()}</div>`
	document.body.prepend(app)
	app.querySelector('.main').append(page)

	// Inside a thing the menu folds to its icons by itself, and slides out while
	// you point at them. On a top-level page it stays open. The button at the left
	// of the bar slides it out and keeps it there (inside a thing), or folds it
	// (on a top-level page). ?menu=out shows that state straight away.
	const side = app.querySelector('.side')
	let flipped = new URLSearchParams(location.search).get('menu') === 'out'
	const layout = () => {
		side.classList.toggle('rail', Boolean(P.thing) || flipped)
		side.querySelector('.plat').classList.toggle('open', Boolean(P.thing) && flipped)
		app.classList.toggle('folded', !P.thing && flipped)
	}
	layout()
	document.getElementById('menu').addEventListener('click', () => {
		flipped = !flipped
		layout()
	})

	document.getElementById('theme').addEventListener('click', () => {
		const dark = root.dataset.theme !== 'dark'
		if (dark) root.dataset.theme = 'dark'
		else delete root.dataset.theme
		try {
			localStorage.setItem('ss-theme', dark ? 'dark' : 'light')
		} catch {}
	})
})()
