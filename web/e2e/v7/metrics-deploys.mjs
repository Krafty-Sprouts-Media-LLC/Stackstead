// The deploys the metrics drawing marks on its charts (redesign/v7/views/
// metrics7.js): Telema's deploys of today, as the server would send them, with
// the drawing's part names. Kept apart from ./deploys-data.mjs, which holds
// the Deployments drawing's own deploys since #1794 (lower-case part names,
// most of them from yesterday), so each page compares against its own drawing.
import { at, NAMES } from './deploys-data.mjs'

const digest = (d) => `sha256:${d}4e1f0c9a2b7d3e8f5a6c1b0d9e2f7a3c8b4d5e6f1a2b3c4d5e6f7a8b9c0d`
const img = (d) => ({ image: 'ghcr.io/krafty-sprouts-media-llc/telema', tag: 'latest', digest: digest(d) })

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
