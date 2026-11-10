// Stackstead redesign, attempt 2.
// Draws the charts and small trend lines from made-up numbers, so the files need
// no server and no library. Point at a chart to read a value; pick a time range
// to redraw. Also streams sample log lines and keeps running times ticking.
;(() => {
	const NOW = 22 * 60 + 41 // the demo's clock: 22:41
	const INCIDENT = 80 // minutes since booking-api got slow
	const RANGES = {
		'1h': { min: 60, x: ['21:41', '22:11', 'now'] },
		'6h': { min: 360, x: ['16:41', '19:41', 'now'] },
		'24h': { min: 1440, x: ['22:41', '10:41', 'now'] },
		'7d': { min: 10080, x: ['3 Nov', '7 Nov', 'now'] },
		'30d': { min: 43200, x: ['11 Oct', '26 Oct', 'now'] },
	}

	function rng(seed) {
		return () => {
			seed = (seed + 0x6d2b79f5) | 0
			let t = Math.imul(seed ^ (seed >>> 15), 1 | seed)
			t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t
			return ((t ^ (t >>> 14)) >>> 0) / 4294967296
		}
	}
	const bump = (t, at, wide) => Math.exp(-(((t - at) / wide) ** 2))

	// A chart has one line, or several under `series`. `bad` runs from 0 to 1 over
	// the first quarter hour of the slow period.
	const CHARTS = {
		rps: {
			max: 16, ticks: ['16', '8', '0'], seed: 7,
			at: (t, r) => 5.2 + 7.5 * bump(t, 0.74, 0.17) + 1.6 * bump(t, 0.05, 0.08) + (r() - 0.5) * 1.8 - 2.2 * bump(t, 1, 0.07),
			fmt: (v) => `${v.toFixed(1)} requests per second`,
		},
		p95: {
			max: 2200, ticks: ['2.2 s', '1.1 s', '0'], seed: 21,
			at: (t, r, bad) => 400 + (r() - 0.5) * 150 + 160 * bump(t, 0.62, 0.02) + bad * (1400 + (r() - 0.5) * 120),
			lines: [
				{ at: 410, dash: '4 4', color: 'var(--ink-3)' },
				{ at: 1000, dash: '2 3', color: 'var(--err)', flag: 'alert at 1 s', cls: 'err' },
			],
			fmt: (v) => `${Math.round(v).toLocaleString('en')} ms`,
		},
		cpu: {
			max: 100, ticks: ['100%', '50%', '0%'], seed: 3,
			at: (t, r, bad) => 26 + 16 * t + 22 * bump(t, 0.74, 0.16) + (r() - 0.5) * 14 + bad * 24,
			fmt: (v) => `${Math.round(v)}% of 1 core`,
		},
		mem: {
			max: 1024, ticks: ['1024', '512', '0'], seed: 11,
			at: (t, r, bad) => 640 + 180 * t ** 1.4 + (r() - 0.5) * 16 + bad * 105,
			lines: [{ at: 1024, dash: '2 3', color: 'var(--ink-3)' }],
			fmt: (v) => `${Math.round(v)} MB`,
		},
		traffic: {
			max: 60, ticks: ['60', '45', '30', '15', '0'],
			series: [
				{
					seed: 31, color: 'var(--data)',
					at: (t, r) => 22 + 17 * bump(t, 0.66, 0.28) + 5 * t + (r() - 0.5) * 4.5,
					fmt: (v) => `${v.toFixed(1)} requests a second`,
				},
				{
					seed: 47, color: 'var(--err)',
					at: (t, r, bad) => 3.4 + (r() - 0.5) * 2.4 + 1.5 * bump(t, 0.3, 0.02) + bad * (9 + (r() - 0.5) * 3),
					fmt: (v) => `${v.toFixed(1)} errors per 1,000`,
				},
			],
		},
		// One service (booking-api), on its Metrics page. `usual` is what the same hours
		// looked like a week before; `events` are marked on the time axis.
		'm-rps': {
			max: 16, ticks: ['16', '8', '0'], seed: 7, events: true,
			at: (t, r) => 5.2 + 7.5 * bump(t, 0.74, 0.17) + 1.6 * bump(t, 0.05, 0.08) + (r() - 0.5) * 1.8 - 2.2 * bump(t, 1, 0.07),
			usual: (t, r) => 5 + 7 * bump(t, 0.73, 0.18) + 1.4 * bump(t, 0.05, 0.08) + (r() - 0.5) * 1.2,
			fmt: (v) => `${v.toFixed(1)} requests per second`,
		},
		'm-lat': {
			max: 2600, ticks: ['2.6 s', '1.3 s', '0'], events: true,
			lines: [{ at: 1000, dash: '2 3', color: 'var(--err)', flag: 'alert at 1 s', cls: 'err' }],
			usual: (t, r) => 400 + (r() - 0.5) * 120,
			series: [
				{ seed: 21, color: 'var(--data)', at: (t, r, bad) => 400 + (r() - 0.5) * 150 + 160 * bump(t, 0.62, 0.02) + bad * (1400 + (r() - 0.5) * 120), fmt: (v) => `p95 ${Math.round(v).toLocaleString('en')} ms` },
				{ seed: 22, color: 'var(--ink-3)', at: (t, r, bad) => 150 + (r() - 0.5) * 50 + bad * (620 + (r() - 0.5) * 60), fmt: (v) => `p50 ${Math.round(v)} ms` },
				{ seed: 23, color: 'var(--warn)', at: (t, r, bad) => 690 + (r() - 0.5) * 220 + 260 * bump(t, 0.62, 0.02) + bad * (1650 + (r() - 0.5) * 240), fmt: (v) => `p99 ${Math.round(v).toLocaleString('en')} ms` },
			],
		},
		'm-err': {
			max: 30, ticks: ['30', '15', '0'], events: true,
			series: [
				{ seed: 47, color: 'var(--err)', at: (t, r, bad) => 1.2 + (r() - 0.5) * 1.2 + 1.5 * bump(t, 0.3, 0.02) + bad * (15 + (r() - 0.5) * 4), fmt: (v) => `${v.toFixed(1)} server errors per 1,000` },
				{ seed: 48, color: 'var(--ink-3)', at: (t, r) => 4.2 + (r() - 0.5) * 2.6, fmt: (v) => `${v.toFixed(1)} refused requests` },
			],
		},
		'm-cpu': {
			max: 120, ticks: ['120%', '60%', '0%'], seed: 3, events: true,
			at: (t, r, bad) => Math.min(100, 26 + 16 * t + 22 * bump(t, 0.74, 0.16) + (r() - 0.5) * 14 + bad * 42),
			usual: (t, r) => 24 + 14 * t + 20 * bump(t, 0.73, 0.17) + (r() - 0.5) * 9,
			lines: [{ at: 100, dash: '2 3', color: 'var(--ink-2)', flag: 'limit, 1 core' }],
			fmt: (v) => `${Math.round(v)}% of 1 core`,
		},
		'm-mem': {
			max: 1200, ticks: ['1.2 GB', '600 MB', '0'], seed: 11, events: true,
			at: (t, r, bad) => 640 + 180 * t ** 1.4 + (r() - 0.5) * 16 + bad * 105,
			usual: (t, r) => 610 + 60 * t + (r() - 0.5) * 14,
			lines: [{ at: 1024, dash: '2 3', color: 'var(--ink-2)', flag: 'limit, 1 GB' }],
			fmt: (v) => `${Math.round(v)} MB`,
		},
		'm-net': {
			max: 8, ticks: ['8', '4', '0'], events: true,
			series: [
				{ seed: 71, color: 'var(--data)', at: (t, r) => 1.6 + 2.6 * bump(t, 0.74, 0.17) + (r() - 0.5) * 0.7, fmt: (v) => `${v.toFixed(1)} Mbit/s in` },
				{ seed: 72, color: 'var(--ink-3)', at: (t, r) => 2.4 + 3.6 * bump(t, 0.74, 0.17) + (r() - 0.5) * 0.9, fmt: (v) => `${v.toFixed(1)} out` },
			],
		},
		'm-io': {
			max: 4, ticks: ['4', '2', '0'], events: true,
			series: [
				{ seed: 73, color: 'var(--data)', at: (t, r) => 0.5 + 0.5 * t + (r() - 0.5) * 0.4, fmt: (v) => `${v.toFixed(1)} MB/s written` },
				{ seed: 74, color: 'var(--ink-3)', at: (t, r) => 0.9 + 0.7 * bump(t, 0.74, 0.17) + (r() - 0.5) * 0.4, fmt: (v) => `${v.toFixed(1)} read` },
			],
		},
		// Several services on one chart, each as a share of its own memory limit (the Compare page).
		'cmp-mem': {
			max: 100, ticks: ['100%', '50%', '0%'], events: true,
			lines: [{ at: 100, dash: '2 3', color: 'var(--ink-2)', flag: 'its limit' }],
			usual: (t, r) => 60 + 6 * t + (r() - 0.5) * 1.4,
			series: [
				{ seed: 11, color: 'var(--warn)', at: (t, r, bad) => 62 + 17 * t ** 1.4 + (r() - 0.5) * 1.6 + bad * 10, fmt: (v) => `booking-api ${Math.round(v)}%` },
				{ seed: 81, color: 'var(--data)', at: (t, r) => 52 + 5 * bump(t, 0.7, 0.2) + (r() - 0.5) * 2, fmt: (v) => `bakery-shop ${Math.round(v)}%` },
				{ seed: 82, color: 'var(--ok)', at: (t, r) => 40 + 2 * t + (r() - 0.5) * 1.5, fmt: (v) => `orders-db ${Math.round(v)}%` },
				{ seed: 83, color: 'var(--ink-3)', at: (t, r) => 21 + 1.5 * bump(t, 0.3, 0.1) + (r() - 0.5) * 1.2, fmt: (v) => `analytics ${Math.round(v)}%` },
			],
		},
		// One database (orders-db). Its numbers come from PostgreSQL itself, not from its container.
		'db-conn': {
			max: 110, ticks: ['100', '50', '0'], seed: 91, events: true,
			at: (t, r, bad) => 12 + 4 * bump(t, 0.74, 0.17) + (r() - 0.5) * 3 + bad * (16 + (r() - 0.5) * 3),
			lines: [{ at: 100, dash: '2 3', color: 'var(--ink-2)', flag: 'the most allowed' }],
			fmt: (v) => `${Math.round(v)} of 100 connections`,
		},
		'db-qps': {
			max: 200, ticks: ['200', '100', '0'], seed: 92, events: true,
			at: (t, r) => 62 + 90 * bump(t, 0.74, 0.17) + 18 * bump(t, 0.05, 0.08) + (r() - 0.5) * 20 - 26 * bump(t, 1, 0.07),
			fmt: (v) => `${Math.round(v)} queries a second`,
		},
		'db-size': {
			max: 2.4, ticks: ['2.4 GB', '1.2 GB', '0'], seed: 93,
			at: (t, r) => 1.94 + 0.16 * t + (r() - 0.5) * 0.004,
			fmt: (v) => `${v.toFixed(2)} GB`,
		},
		'db-mem': {
			max: 1100, ticks: ['1 GB', '512 MB', '0'], seed: 94,
			at: (t, r) => 396 + 14 * t + (r() - 0.5) * 10,
			lines: [{ at: 1024, dash: '2 3', color: 'var(--ink-2)', flag: 'limit, 1 GB' }],
			fmt: (v) => `${Math.round(v)} MB`,
		},
		// One server (edge-01). Its helper lost contact from 12:25 to 13:10, so every chart has that gap.
		'srv-cpu': {
			max: 100, ticks: ['100%', '50%', '0%'], seed: 61, gapAgo: [571, 616],
			at: (t, r) => 28 + 12 * t + 9 * bump(t, 0.6, 0.2) + (r() - 0.5) * 9,
			fmt: (v) => `${Math.round(v)}% of 4 cores`,
		},
		'srv-mem': {
			max: 8, ticks: ['8 GB', '4 GB', '0'], seed: 62, gapAgo: [571, 616],
			at: (t, r) => 5.35 + 0.35 * t + (r() - 0.5) * 0.12,
			fmt: (v) => `${v.toFixed(1)} GB`,
		},
		'srv-disk': {
			max: 160, ticks: ['160 GB', '80 GB', '0'], seed: 63, gapAgo: [571, 616],
			at: (t, r) => 126 + 4 * t + (r() - 0.5) * 0.3,
			lines: [{ at: 144, dash: '2 3', color: 'var(--err)', flag: 'alert at 90%', cls: 'err' }],
			fmt: (v) => `${Math.round(v)} GB`,
		},
		'srv-net': {
			max: 40, ticks: ['40', '20', '0'], gapAgo: [571, 616],
			series: [
				{ seed: 64, color: 'var(--data)', at: (t, r) => 9 + 9 * bump(t, 0.7, 0.2) + (r() - 0.5) * 5, fmt: (v) => `${v.toFixed(1)} Mbit/s in` },
				{ seed: 65, color: 'var(--ink-3)', at: (t, r) => 5 + 3 * bump(t, 0.7, 0.2) + (r() - 0.5) * 2, fmt: (v) => `${v.toFixed(1)} out` },
			],
		},
		'srv-load': {
			max: 4, ticks: ['4', '2', '0'], seed: 66, gapAgo: [571, 616],
			at: (t, r) => 1 + 0.5 * t + (r() - 0.5) * 0.7 + 0.4 * bump(t, 0.75, 0.1),
			fmt: (v) => `load ${v.toFixed(1)}`,
		},
		'srv-io': {
			max: 10, ticks: ['10', '5', '0'], gapAgo: [571, 616],
			series: [
				{ seed: 67, color: 'var(--data)', at: (t, r) => 3.6 + 2 * t + (r() - 0.5) * 1.6, fmt: (v) => `${v.toFixed(1)} MB/s written` },
				{ seed: 68, color: 'var(--ink-3)', at: (t, r) => 1.6 + 0.8 * t + (r() - 0.5) * 0.9, fmt: (v) => `${v.toFixed(1)} read` },
			],
		},
	}

	const W = 300
	const H = 84
	const N = 120
	// What happened to booking-api, in minutes before the demo's clock.
	const EVENTS = [
		{ ago: 813, what: 'Deployed "Cache availability lookups" today at 09:08' },
		{ ago: 7403, what: 'Deployed "Update payment library" last Thursday at 11:18' },
	]

	function clock(minutesAgo, rangeMin) {
		if (rangeMin > 1440) {
			const days = Math.round(minutesAgo / 1440)
			return days === 0 ? 'today' : `${days} day${days === 1 ? '' : 's'} ago`
		}
		const m = (((NOW - Math.round(minutesAgo)) % 1440) + 1440) % 1440
		return `${String(Math.floor(m / 60)).padStart(2, '0')}:${String(m % 60).padStart(2, '0')}`
	}

	function draw(el, range) {
		const c = CHARTS[el.dataset.chart]
		const R = RANGES[range]
		const y = (v) => H - (Math.max(0, Math.min(c.max, v)) / c.max) * (H - 2) - 1
		const compared = document.documentElement.dataset.compare === 'on' && c.usual
		const all = [...(c.series ?? [{ ...c, color: 'var(--data)' }])]
		if (compared) all.push({ seed: 900 + (c.seed ?? 0), color: 'var(--ink-3)', dash: '3 3', at: c.usual, fmt: (v) => `a week before ${Math.round(v).toLocaleString('en')}` })
		const series = all.map((s) => {
			const r = rng(s.seed + R.min)
			const values = Array.from({ length: N }, (_, i) => {
				const t = i / (N - 1)
				const ago = (1 - t) * R.min
				const v = s.at(t, r, Math.max(0, Math.min(1, (INCIDENT - ago) / 15)))
				// A stretch with no samples is left empty, never guessed.
				return c.gapAgo && ago >= c.gapAgo[0] && ago <= c.gapAgo[1] ? null : v
			})
			let line = ''
			let area = ''
			let open = null
			values.forEach((v, i) => {
				const px = ((i / (N - 1)) * W).toFixed(1)
				if (v == null) {
					if (open) area += `L${open.last} ${H}L${open.first} ${H}Z`
					open = null
					return
				}
				const point = `${px} ${y(v).toFixed(1)}`
				line += (open ? 'L' : 'M') + point
				area += (open ? 'L' : 'M') + point
				open = open ? { ...open, last: px } : { first: px, last: px }
			})
			if (open) area += `L${open.last} ${H}L${open.first} ${H}Z`
			return { ...s, values, line, area }
		})
		const id = `fill-${el.dataset.chart}`
		const rows = c.ticks.length - 1
		const grid = c.ticks.map((_, i) => {
			const gy = Math.min(H - 1, Math.max(1, (i / rows) * H))
			return `<line x1="0" x2="${W}" y1="${gy}" y2="${gy}" stroke="var(--line)" vector-effect="non-scaling-stroke"/>`
		}).join('')
		const marks = (c.lines ?? []).map((l) => `<line x1="0" x2="${W}" y1="${y(l.at)}" y2="${y(l.at)}" stroke="${l.color}" stroke-dasharray="${l.dash}" vector-effect="non-scaling-stroke"/>`).join('')
		const flags = (c.lines ?? []).filter((l) => l.flag).map((l) => `<span class="chart-flag ${l.cls}" style="top:${(y(l.at) / H) * 100}%;right:auto;left:0">${l.flag}</span>`).join('')
		const paths = series.map((s) => `<path d="${s.line}" fill="none" stroke="${s.color}" stroke-width="1.5" stroke-linejoin="round"${s.dash ? ` stroke-dasharray="${s.dash}"` : ''} vector-effect="non-scaling-stroke"/>`).join('')
		// Deployments in this range, as a mark on the time axis.
		const happened = c.events ? EVENTS.filter((e) => e.ago < R.min) : []
		const events = happened.map((e) => `<i class="chart-mark" style="left:${(1 - e.ago / R.min) * 100}%" title="${e.what}"></i>`).join('')
		el.innerHTML = `
			<div class="chart-y">${c.ticks.map((t) => `<span>${t}</span>`).join('')}</div>
			<div class="chart-plot">
				<svg viewBox="0 0 ${W} ${H}" preserveAspectRatio="none" role="img" aria-label="The last ${range}">
					<defs><linearGradient id="${id}" x1="0" y1="0" x2="0" y2="1"><stop offset="0" style="stop-color:var(--data);stop-opacity:.2"/><stop offset="1" style="stop-color:var(--data);stop-opacity:0"/></linearGradient></defs>
					${grid}
					<path d="${series[0].area}" fill="url(#${id})"/>
					${marks}
					${paths}
				</svg>
				${flags}${events}
				<i class="cross"></i>${series.map((s) => `<i class="dot" style="background:${s.color}"></i>`).join('')}<span class="chart-tip"></span>
			</div>
			<div class="chart-x">${R.x.map((t) => `<span>${t}</span>`).join('')}</div>`

		const plot = el.querySelector('.chart-plot')
		const cross = plot.querySelector('.cross')
		const dots = [...plot.querySelectorAll('.dot')]
		const tip = plot.querySelector('.chart-tip')
		plot.addEventListener('mousemove', (e) => {
			const box = plot.getBoundingClientRect()
			const i = Math.round(Math.max(0, Math.min(1, (e.clientX - box.left) / box.width)) * (N - 1))
			const left = (i / (N - 1)) * box.width
			cross.style.left = `${left}px`
			dots.forEach((d, k) => {
				const v = series[k].values[i]
				d.style.visibility = v == null ? 'hidden' : 'visible'
				d.style.left = `${left}px`
				if (v != null) d.style.top = `${(y(v) / H) * box.height}px`
			})
			const half = tip.offsetWidth / 2 || 90
			tip.style.left = `${Math.max(half, Math.min(box.width - half, left))}px`
			const said = series[0].values[i] == null ? 'No samples' : series.map((s) => s.fmt(Math.max(0, s.values[i]))).join(' · ')
			tip.textContent = `${said} · ${clock((1 - i / (N - 1)) * R.min, R.min)}`
			plot.classList.add('on')
		})
		plot.addEventListener('mouseleave', () => plot.classList.remove('on'))
	}

	const charts = [...document.querySelectorAll('[data-chart]')]
	let shown = '24h'
	const redraw = (range = shown) => {
		shown = range
		charts.forEach((el) => draw(el, range))
	}
	redraw('24h')
	window.redrawCharts = redraw

	// A choice of one: pressing a button in a .seg group releases the others.
	for (const seg of document.querySelectorAll('.seg')) {
		seg.addEventListener('click', (e) => {
			const b = e.target.closest('button')
			if (!b) return
			for (const other of seg.querySelectorAll('button')) other.setAttribute('aria-pressed', String(other === b))
			if (seg.dataset.for === 'charts') redraw(b.textContent.trim())
		})
	}

	// Small trend lines: <span class="spark" data-spark="seed:shape">. Shapes: flat, up, bump, spike, none.
	const SHAPES = {
		flat: (t, r) => 0.45 + (r() - 0.5) * 0.3,
		up: (t, r) => 0.2 + 0.5 * t + (r() - 0.5) * 0.22,
		bump: (t, r) => 0.25 + 0.5 * bump(t, 0.68, 0.22) + (r() - 0.5) * 0.18,
		spike: (t, r) => 0.2 + (r() - 0.5) * 0.14 + (t > 0.9 ? 0.6 * ((t - 0.9) / 0.1) : 0),
		none: (t, r) => (t < 0.55 ? 0.3 + (r() - 0.5) * 0.2 + 0.2 * bump(t, 0.4, 0.1) : null),
	}
	for (const el of document.querySelectorAll('[data-spark]')) {
		const [seed, shape] = el.dataset.spark.split(':')
		const r = rng(Number(seed))
		const n = 44
		let d = ''
		for (let i = 0; i < n; i++) {
			const v = SHAPES[shape](i / (n - 1), r)
			if (v == null) continue
			d += `${d ? 'L' : 'M'}${((i / (n - 1)) * 72).toFixed(1)} ${(21 - Math.max(0, Math.min(1, v)) * 20).toFixed(1)}`
		}
		el.innerHTML = `<svg viewBox="0 0 72 22" preserveAspectRatio="none" aria-hidden="true"><path d="${d}" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linejoin="round" vector-effect="non-scaling-stroke"/></svg>`
	}

	// A running time keeps counting: <span data-elapsed="62">1m 02s</span>.
	const calm = matchMedia('(prefers-reduced-motion: reduce)').matches
	const running = [...document.querySelectorAll('[data-elapsed]')]
	if (running.length && !calm) {
		setInterval(() => {
			for (const el of running) {
				const s = Number(el.dataset.elapsed) + 1
				el.dataset.elapsed = s
				el.textContent = `${Math.floor(s / 60)}m ${String(s % 60).padStart(2, '0')}s`
			}
		}, 1000)
	}

	// Log lines arrive while you watch, as they would from a running service.
	const log = document.querySelector('.log[data-live]')
	if (log && !calm) {
		const NEXT = [
			['info', 'GET /api/health 200 1304ms'],
			['info', 'GET /api/bookings 200 1189ms'],
			['warn', 'slow request /api/availability took 1.62s (query: select * from slots where day = ?)'],
			['info', 'POST /api/bookings 201 1511ms'],
			['info', 'GET /api/slots?day=2026-11-09 200 1277ms'],
			['err', 'upstream timed out (30 s) while reading /api/slots'],
			['info', 'GET /api/health 200 1090ms'],
		]
		let s = 22 * 3600 + 40 * 60 + 41
		let n = 0
		setInterval(() => {
			s += 3 + (n % 4)
			const [level, text] = NEXT[n++ % NEXT.length]
			const at = [Math.floor(s / 3600), Math.floor((s % 3600) / 60), s % 60].map((v) => String(v).padStart(2, '0')).join(':')
			const row = document.createElement('div')
			row.className = 'fresh'
			const cells = [['t', at], [level, level === 'err' ? 'ERROR' : level.toUpperCase()], ['r', 'booking-api-1'], [level === 'info' ? '' : level, text]]
			for (const [cls, value] of cells) {
				const cell = document.createElement('span')
				if (cls) cell.className = cls
				cell.textContent = value
				row.append(cell)
			}
			log.append(row)
			log.firstElementChild.remove()
		}, 5200)
	}

	document.documentElement.dataset.h = document.documentElement.scrollHeight
})()
