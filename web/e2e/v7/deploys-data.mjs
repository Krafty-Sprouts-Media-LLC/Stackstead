// The drawing's sample deploys of Telema (redesign/v7/views/deploys7.js
// D7_DEPLOYS and the running strip, #1794), as the server would send them, so
// the live page shows the drawing's own data and every word can be compared.
// Times are today's and yesterday's, in New York (the check's time zone), and
// "now" is 9:25 PM there; the running deploy started 19 s before it.

const zone = { timeZone: 'America/New_York' }
const dayOf = (offset) => new Intl.DateTimeFormat('en-CA', zone).format(new Date(Date.now() - offset * 864e5))
/** A clock time today (or `back` days ago) in New York (December: UTC−5). */
export const at = (hm, s = '00', back = 0) => `${dayOf(back)}T${hm}:${s}-05:00`
export const NOW = () => new Date(at('21:25'))

const COMMIT = '6045517aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa'
const FIRST = '09b93d5aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa'
const code = (commit) => ({ image: 'ghcr.io/krafty-sprouts-media-llc/telema', tag: 'latest', commit })
const MB = 1 << 20

/** The drawing's part names for the seed's parts, as every page but Deployments draws them. */
export const NAMES = { web: 'Web', worker: 'Worker', pg: 'PostgreSQL 18', redis: 'Redis 8' }
/** The Deployments drawing's part names (deploys7.js, #1794): the parts' own names. */
export const DEPLOY_NAMES = { web: 'web', worker: 'worker', pg: 'postgres', redis: 'redis' }

function part(id, kind, state, version, extra = {}) {
	return {
		serviceId: `draw-${id}`,
		name: DEPLOY_NAMES[id],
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
		trigger: o.trigger ?? 'dashboard',
		startedBy: o.startedBy ?? 'Kingsley',
		startedByUserId: o.you === false ? null : '@me',
		createdAt: o.at,
		startedAt: o.start ?? o.at,
		finishedAt: o.end ?? null,
		tag: 'latest',
		source: o.git ? 'git' : 'registry',
		commit: o.commit ?? '',
		commitMessage: o.msg ?? '',
		branch: o.branch ?? '',
		label: o.label ?? '',
		rollbackOf: null,
		live: !!o.live,
		versionLive: false,
		failedStep: '',
		reason: '',
		parts: o.parts,
		...(o.steps ? { steps: o.steps } : {}),
	}
}

const earlier = (version, hm = '03:00') => ({ deployId: 'x0', deploymentId: 'dep-x0', at: at(hm), version })
const pg = (mem, cpu) => ({ image: 'postgres', tag: '18-trixie', memoryBytes: mem * MB, cpu })
const redis = (mem, cpu) => ({ image: 'redis', tag: '8', memoryBytes: mem * MB, cpu })

/** The deploys, newest first. `@me` is replaced by the signed-in person's id. */
export const DEPLOYS = [
	// Deploying now: step 4 of 6, starting redis.
	entry('going', 'running', {
		at: new Date(NOW().getTime() - 19_000).toISOString(),
		label: 'Changed its memory and CPU',
		parts: [
			part('pg', 'database', 'started', pg(512, 1)),
			part('redis', 'database', 'starting', redis(256, 0.5)),
		],
		steps: [
			{ deploymentId: 'dep-pg', key: 'pull', state: 'succeeded' },
			{ deploymentId: 'dep-pg', key: 'snapshot:draw-pg', state: 'succeeded' },
			{ deploymentId: 'dep-pg', key: 'start:draw-pg', state: 'succeeded', serviceId: 'draw-pg' },
			{ deploymentId: 'dep-redis', key: 'start:draw-redis', state: 'running', serviceId: 'draw-redis' },
		],
	}),
	entry('x5', 'succeeded', {
		at: at('05:02', '10'),
		start: at('05:02', '10'),
		end: at('05:02', '16'),
		label: '',
		parts: [part('redis', 'database', 'live', redis(256, 0.5), { before: earlier(redis(192, 0.25)) })],
	}),
	entry('x4', 'succeeded', {
		at: at('05:02', '00'),
		start: at('05:02', '00'),
		end: at('05:02', '09'),
		parts: [part('pg', 'database', 'live', pg(512, 1), { before: earlier(pg(384, 0.5)) })],
	}),
	entry('x3', 'succeeded', {
		at: at('04:26', '10'),
		start: at('04:26', '20'),
		end: at('04:27', '03'),
		live: true,
		git: true,
		commit: COMMIT,
		msg: 'fix(move): name the export where today’s Telema keeps it',
		parts: [
			part('web', 'app', 'live', code(COMMIT), {
				before: earlier(code('0000000aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa')),
			}),
			part('worker', 'app', 'live', code(COMMIT), {
				before: earlier(code('0000000aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa')),
			}),
		],
	}),
	entry('x2', 'succeeded', {
		at: at('20:28', '00', 1),
		start: at('20:28', '00', 1),
		end: at('20:29', '28', 1),
		trigger: 'git',
		startedBy: 'kofi',
		you: false,
		git: true,
		commit: COMMIT,
		branch: 'main',
		msg: 'fix(move): name the export where today’s Telema keeps it',
		parts: [
			part('web', 'app', 'live', code(COMMIT), {
				before: earlier(code('1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa'), '19:00'),
			}),
			part('worker', 'app', 'live', code(COMMIT), {
				before: earlier(code('1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa'), '19:00'),
			}),
		],
	}),
	entry('x1', 'succeeded', {
		at: at('19:52', '00', 1),
		start: at('19:52', '00', 1),
		end: at('19:54', '04', 1),
		git: true,
		commit: FIRST,
		parts: [
			part('pg', 'database', 'live', pg(384, 0.5)),
			part('redis', 'database', 'live', redis(192, 0.25)),
			part('web', 'app', 'live', code(FIRST)),
			part('worker', 'app', 'live', code(FIRST)),
		],
	}),
]

/** What asked for a deploy is no longer drawn; the registry watches are, and the drawing's has none. */
export const TRIGGERS = { triggers: [], registry: [] }

/** The deploys the server would send; the page filters them itself. */
export function filtered(_url, me) {
	return JSON.parse(JSON.stringify(DEPLOYS).replaceAll('"@me"', JSON.stringify(me)))
}
