// Stackstead redesign, attempt 2.
// Draws the health charts from made-up numbers, so the file needs no server and
// no library. Point at a chart to read a value; pick a time range to redraw.
// Also streams sample log lines and keeps the range buttons in step.
;(() => {
	const NOW = 22 * 60 + 41 // the demo's clock: 22:41
	const INCIDENT = 80 // minutes since the service got slow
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

	// `bad` runs from 0 to 1 over the first quarter hour of the slow period.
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
	}

	const W = 300
	const H = 84
	const N = 120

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
		const r = rng(c.seed + R.min)
		const y = (v) => H - (Math.max(0, Math.min(c.max, v)) / c.max) * (H - 2) - 1
		const values = Array.from({ length: N }, (_, i) => {
			const t = i / (N - 1)
			const ago = (1 - t) * R.min
			const bad = Math.max(0, Math.min(1, (INCIDENT - ago) / 15))
			return c.at(t, r, bad)
		})
		const pts = values.map((v, i) => [((i / (N - 1)) * W).toFixed(1), y(v).toFixed(1)])
		const line = pts.map((p, i) => (i ? 'L' : 'M') + p.join(' ')).join('')
		const id = `fill-${el.dataset.chart}`
		const grid = [1, H / 2, H - 1].map((gy) => `<line x1="0" x2="${W}" y1="${gy}" y2="${gy}" stroke="var(--line)" vector-effect="non-scaling-stroke"/>`).join('')
		const marks = (c.lines ?? []).map((l) => `<line x1="0" x2="${W}" y1="${y(l.at)}" y2="${y(l.at)}" stroke="${l.color}" stroke-dasharray="${l.dash}" vector-effect="non-scaling-stroke"/>`).join('')
		const flags = (c.lines ?? []).filter((l) => l.flag).map((l) => `<span class="chart-flag ${l.cls}" style="top:${(y(l.at) / H) * 100}%;right:auto;left:0">${l.flag}</span>`).join('')
		el.innerHTML = `
			<div class="chart-y">${c.ticks.map((t) => `<span>${t}</span>`).join('')}</div>
			<div class="chart-plot">
				<svg viewBox="0 0 ${W} ${H}" preserveAspectRatio="none" role="img" aria-label="The last ${range}">
					<defs><linearGradient id="${id}" x1="0" y1="0" x2="0" y2="1"><stop offset="0" style="stop-color:var(--data);stop-opacity:.2"/><stop offset="1" style="stop-color:var(--data);stop-opacity:0"/></linearGradient></defs>
					${grid}
					<path d="${line}L${W} ${H}L0 ${H}Z" fill="url(#${id})"/>
					${marks}
					<path d="${line}" fill="none" stroke="var(--data)" stroke-width="1.5" stroke-linejoin="round" vector-effect="non-scaling-stroke"/>
				</svg>
				${flags}
				<i class="cross"></i><i class="dot"></i><span class="chart-tip"></span>
			</div>
			<div class="chart-x">${R.x.map((t) => `<span>${t}</span>`).join('')}</div>`

		const plot = el.querySelector('.chart-plot')
		const cross = plot.querySelector('.cross')
		const dot = plot.querySelector('.dot')
		const tip = plot.querySelector('.chart-tip')
		plot.addEventListener('mousemove', (e) => {
			const box = plot.getBoundingClientRect()
			const t = Math.max(0, Math.min(1, (e.clientX - box.left) / box.width))
			const i = Math.round(t * (N - 1))
			const left = (i / (N - 1)) * box.width
			cross.style.left = dot.style.left = `${left}px`
			dot.style.top = `${(y(values[i]) / H) * box.height}px`
			tip.style.left = `${Math.max(60, Math.min(box.width - 60, left))}px`
			tip.textContent = `${c.fmt(Math.max(0, values[i]))} · ${clock((1 - i / (N - 1)) * R.min, R.min)}`
			plot.classList.add('on')
		})
		plot.addEventListener('mouseleave', () => plot.classList.remove('on'))
	}

	const charts = [...document.querySelectorAll('[data-chart]')]
	const redraw = (range) => charts.forEach((el) => draw(el, range))
	redraw('24h')

	// A choice of one: pressing a button in a .seg group releases the others.
	for (const seg of document.querySelectorAll('.seg')) {
		seg.addEventListener('click', (e) => {
			const b = e.target.closest('button')
			if (!b) return
			for (const other of seg.querySelectorAll('button')) other.setAttribute('aria-pressed', String(other === b))
			if (seg.dataset.for === 'charts') redraw(b.textContent.trim())
		})
	}

	// Log lines arrive while you watch, as they would from a running service.
	const log = document.querySelector('.log[data-live]')
	const calm = matchMedia('(prefers-reduced-motion: reduce)').matches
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
