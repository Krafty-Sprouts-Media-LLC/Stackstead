// An app's own alerts, held to the drawing approved for them (redesign/app-alerts, #2530).
// The dev seed has no alert that ended, so a month of them is answered here.
const SAMPLE = "other alerts than the drawing's sample, so their words and number differ"
const GAP = 'the space between the boxes is the grid that holds them, not a margin on each'
const MIN = 'the same size: a box in a grid or flex column has its own least height'
const FADE = "the dashboard's rows fade under the pointer, as every list does"

const MINUTE = 60_000
const DAY = 86_400_000
/** What ended: days ago, minutes it lasted, its kind, its title and its severity. */
const PAST = [
	[0.1, 12, 'site-down', 'telema.app did not answer', 'outage'],
	[0.12, 14, 'oom-kill', 'Out of memory: web', 'outage'],
	[0.2, 46, 'slow', 'Pages answered slowly', 'action'],
	[6, 9, 'oom-kill', 'Out of memory: web', 'outage'],
	[13, 11, 'oom-kill', 'Out of memory: web', 'outage'],
	[30, 130, 'slow', 'Pages answered slowly', 'action'],
	[45, 8, 'site-down', 'telema.app did not answer', 'outage'],
	[62, 25, 'slow', 'Pages answered slowly', 'action'],
]
/** One app's alerts: none open, and those of PAST ended. */
export const ended = async (p) =>
	p.route(/\/alerts\?state=(open|resolved)&project=/, (r) => {
		const url = new URL(r.request().url())
		const at = (ms) => new Date(Date.now() - ms).toISOString()
		const alerts = PAST.map(([days, minutes, kind, title, severity], i) => ({
			id: `past-${i}`,
			kind,
			subjectKind: 'service',
			subjectId: 'web',
			serviceId: null,
			projectId: url.searchParams.get('project'),
			environmentId: url.searchParams.get('env'),
			times: kind === 'oom-kill' ? 4 - Math.min(3, i) : 1,
			name: 'web',
			severity,
			state: 'resolved',
			openedAt: at(days * DAY + minutes * MINUTE),
			resolvedAt: at(days * DAY),
			snoozedUntil: null,
			snoozedTillResolved: false,
			title,
			what: title,
			matters: '',
			todo: '',
			detail: '',
			link: '',
		}))
		return r.fulfill({ json: { alerts: url.searchParams.get('state') === 'open' ? [] : alerts } })
	})

export const appAlerts = {
	name: 'app-alerts',
	drawing: 'app-alerts',
	draw: '#/app/teme/alerts',
	live: '/apps/telema/alerts',
	routes: ended,
	prepareLive: (p) => p.waitForSelector('[data-match="ended-row"]', { timeout: 30000 }),
	elements: [
		{ name: 'cases', draw: '.cases8' },
		{ name: 'cases-head', draw: '.cases8 > header' },
		{ name: 'clear', draw: '.clear60' },
		{ name: 'ended', draw: '.past60' },
		{ name: 'ended-head', draw: '.past60 > header' },
		{ name: 'ended-days', draw: '.strip60' },
		{ name: 'ended-ends', draw: '.ends60' },
		{ name: 'ended-pick', draw: '.pick60' },
		{ name: 'ended-row', draw: '.list60 .row60' },
		{ name: 'again', draw: '.again8' },
		{ name: 'again-row', draw: '.again8 .row60' },
		{ name: 'month', draw: '.sum60' },
		{ name: 'month-row', draw: '.sum60 dl > div' },
	].map((e) => ({ data: SAMPLE, ...e })),
	deliberate: {
		'clear padding-left': "on a phone its words start where the panel's heading does",
		'clear padding-right': "on a phone its words end where the panel's heading does",
		'cases min-height': MIN,
		'ended min-height': MIN,
		'again min-height': MIN,
		'month min-height': MIN,
		'cases margin-bottom': GAP,
		'ended-row transition-duration': FADE,
		'ended-row transition-property': FADE,
		'again-row transition-duration': FADE,
		'again-row transition-property': FADE,
	},
}
