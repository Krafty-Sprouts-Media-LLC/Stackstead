// The drawing's sample deploys of Telema (redesign/v7/views/deploys2.js
// d2Deploys, deploys7.js D7_TAIL and its trigger log), as the server would
// send them, so the live page shows the drawing's own data and every word can
// be compared. Times are today's, in New York (the check's time zone), and
// "now" is 9:25 PM there, as in the drawing (the running deploy started 40 s ago).

/** Today's date in New York, as YYYY-MM-DD. */
const today = new Intl.DateTimeFormat('en-CA', { timeZone: 'America/New_York' }).format(new Date())
/** A clock time today in New York (December: UTC−5). */
export const at = (hm, s = '00') => `${today}T${hm}:${s}-05:00`
export const NOW = () => new Date(at('21:25'))

const digest = (d) => `sha256:${d}4e1f0c9a2b7d3e8f5a6c1b0d9e2f7a3c8b4d5e6f1a2b3c4d5e6f7a8b9c0d`
const img = (d) => ({ image: 'ghcr.io/krafty-sprouts-media-llc/telema', tag: 'latest', digest: digest(d) })

/** The drawing's part names for the seed's parts. */
export const NAMES = { web: 'Web', worker: 'Worker', pg: 'PostgreSQL 18', redis: 'Redis 8' }

function part(id, kind, state, version, extra = {}) {
	return {
		serviceId: `draw-${id}`,
		name: NAMES[id],
		kind,
		deploymentId: `dep-${id}`,
		state,
		version,
		before: null,
		...extra,
	}
}

function entry(id, state, o) {
	return {
		id,
		deploymentIds: [`dep-${id}`],
		state,
		trigger: o.trigger ?? 'registry',
		startedBy: o.startedBy ?? '',
		startedByUserId: o.you ? '@me' : null,
		createdAt: o.at,
		startedAt: o.at,
		finishedAt: o.end ?? null,
		tag: 'latest',
		source: o.git ? 'git' : 'registry',
		commit: o.commit ?? '',
		commitMessage: o.msg ?? '',
		label: '',
		rollbackOf: o.rollbackOf ?? null,
		live: !!o.live,
		versionLive: !!o.versionLive,
		failedStep: '',
		reason: '',
		parts: o.parts,
	}
}

const before907 = { deployId: 'd4', deploymentId: 'dep-d4', at: at('21:07'), version: img('3a9d0b1') }

/** The deploys, newest first. `@me` is replaced by the signed-in person's id. */
export const DEPLOYS = [
	entry('d7', 'running', {
		at: at('21:24', '20'),
		startedBy: 'Registry',
		parts: [
			part('web', 'app', 'starting', img('7c41f02'), {
				lastLines: [
					'Web   pulled latest (7c41f02), 2 copies',
					'Web   copy 1 starting, waiting for /healthz',
					'Web   copy 1: GET /healthz 200 in 41 ms',
				],
			}),
			part('worker', 'app', 'waiting', img('7c41f02')),
		],
	}),
	entry('d6', 'succeeded', {
		at: at('21:20'),
		end: at('21:20', '06'),
		trigger: 'rollback',
		you: true,
		live: true,
		rollbackOf: { deployId: 'd4', deploymentId: 'dep-d4', at: at('21:07') },
		parts: [
			part('web', 'app', 'live', img('3a9d0b1'), {
				before: { ...before907, version: img('9f2e7aa') },
				lastLines: [
					'Web   switched back to 3a9d0b1',
					'Web   2 of 2 copies answer /healthz',
					'proxy visitors moved to 3a9d0b1',
				],
			}),
			part('worker', 'app', 'live', img('3a9d0b1'), { before: before907 }),
		],
	}),
	entry('d5', 'partial', {
		at: at('21:15'),
		end: at('21:15', '38'),
		startedBy: 'Registry',
		parts: [
			part('web', 'app', 'live', img('9f2e7aa')),
			part('worker', 'app', 'failed', img('9f2e7aa'), {
				before: before907,
				lastLines: [
					'Error: connect ECONNREFUSED 127.0.0.1:6379',
					'    at TCPConnectWrap.afterConnect (node:net:2083)',
				],
			}),
		],
	}),
	entry('d4', 'succeeded', {
		at: at('21:07'),
		end: at('21:07', '42'),
		trigger: 'dashboard',
		you: true,
		versionLive: true,
		parts: [
			part('pg', 'database', 'live', null),
			part('redis', 'database', 'live', null),
			part('web', 'app', 'live', img('3a9d0b1'), {
				lastLines: [
					'pg    PostgreSQL 18 ready, 2.1 GB',
					'redis Redis 8 ready',
					'Web   2 of 2 copies answer /healthz',
					'proxy visitors moved to 3a9d0b1',
				],
			}),
			part('worker', 'app', 'live', img('3a9d0b1')),
		],
	}),
	entry('d3', 'failed', {
		at: at('20:42'),
		end: at('20:42', '37'),
		trigger: 'dashboard',
		you: true,
		versionLive: true,
		parts: [
			part('web', 'app', 'failed', img('3a9d0b1'), {
				lastLines: [
					'Error: P1001: Can’t reach database server at localhost:5432',
					'[telema] migrate failed, exiting',
				],
			}),
			part('worker', 'app', 'live', img('3a9d0b1')),
		],
	}),
	entry('d2', 'failed', {
		at: at('20:05'),
		end: at('20:11', '30'),
		trigger: 'git',
		you: true,
		git: true,
		commit: 'bd2b4b5',
		msg: 'feat(wptsn): auto-link ignores the year (0.1.5)',
		parts: [
			part(
				'web',
				'app',
				'failed',
				{ image: '', tag: '', commit: 'bd2b4b5' },
				{
					lastLines: ['Error: Environment variable not found: DATABASE_URL'],
				},
			),
		],
	}),
]

/** The drawing's trigger log and the registry watch. */
export const TRIGGERS = {
	triggers: [
		['t4', at('21:24'), ['web', 'worker'], 'Registry', 'Started: a new latest (7c41f02)'],
		['t3', at('21:20'), ['web', 'worker'], 'You', 'Rolled back to the 9:07 PM deploy'],
		['t2', at('21:15'), ['web', 'worker'], 'Registry', 'Deployed latest (9f2e7aa); Worker failed'],
		['t1', at('21:07'), [], 'You', 'Deployed, with the new databases'],
	].map(([id, when, parts, by, what]) => ({
		id,
		at: when,
		source: by === 'You' ? 'dashboard' : 'registry',
		outcome: 'deployed',
		reason: what,
		deployId: null,
		parts: parts.map((p) => ({ id: `draw-${p}`, name: NAMES[p] })),
		startedBy: by,
	})),
	registry: [
		{
			groupId: 'g1',
			image: 'ghcr.io/krafty-sprouts-media-llc/telema',
			pattern: 'latest',
			everySeconds: 60,
			checkedAt: at('21:24'),
			parts: [],
		},
	],
}

/** The drawing's filters, as the server applies them (deploys7.js tabDeploys7). */
export function filtered(url, me) {
	const q = new URL(url).searchParams
	const state = q.get('state') ?? 'all'
	const partId = q.get('part')
	const list = DEPLOYS.filter(
		(d) =>
			(!partId || d.parts.some((p) => p.serviceId === partId || p.serviceId === `draw-${partId}`)) &&
			(state === 'all' ||
				(state === 'failed'
					? ['failed', 'partial'].includes(d.state)
					: state === 'done'
						? d.state === 'succeeded' && !d.live
						: true)),
	)
	return JSON.parse(JSON.stringify(list).replaceAll('"@me"', JSON.stringify(me)))
}
