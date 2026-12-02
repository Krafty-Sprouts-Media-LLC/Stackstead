// The drawing's lines of Telema (redesign/v7/views/logs2.js l2Lines), as the
// server would send them, so the live Logs page shows the drawing's own lines
// and every word can be compared. Times are today's, in New York, like the
// deploys (./deploys-data.mjs). Lines of a copy that is gone come with that
// copy's container, so the page marks them as the drawing does.
import { at } from './deploys-data.mjs'

const FAIL_WEB = 'ss-telema-web-842'
const FAIL_WORKER = 'ss-telema-worker-842'

/** [time, part, level, message, container of a gone copy]. */
const LINES = [
	['20:43:09', 'web', '', '[telema] entrypoint: starting (TELEMA_PROCESS=web)', FAIL_WEB],
	['20:43:09', 'web', '', '[telema] entrypoint: web path, migrate then Next.js', FAIL_WEB],
	['20:43:12', 'web', 'error', 'Error: P1001: Can’t reach database server at localhost:5432', FAIL_WEB],
	['20:43:13', 'web', 'error', '[telema] migrate failed, exiting', FAIL_WEB],
	...[
		['20:43:33', 'task-trash-purge'],
		['20:43:33', 'notification-email'],
		['20:43:49', 'wp-status-sync'],
		['20:44:05', 'notification-email'],
	].map(([t, q]) => [
		t,
		'worker',
		'error',
		`[worker] error queue=${q}: Error: connect ECONNREFUSED 127.0.0.1:6379`,
		FAIL_WORKER,
	]),
	['20:46:42', 'redis', '', 'Starting Redis Server'],
	[
		'20:46:42',
		'redis',
		'warn',
		'WARNING Memory overcommit must be enabled! Without it, a background save or replication may fail under low memory condition.',
	],
	['20:46:42', 'redis', '', 'Ready to accept connections tcp'],
	['20:46:50', 'pg', '', 'The files belonging to this database system will be owned by user "postgres".'],
	[
		'20:46:52',
		'pg',
		'error',
		'cp: cannot create regular file ‘/var/lib/stackstead/walspool/01a2239b…/.000000010000000000000001.part’: No such file or directory',
	],
	['20:46:52', 'pg', 'warn', 'archive command failed with exit code 1'],
	['20:46:53', 'pg', '', 'database system is ready to accept connections'],
	['21:06:35', 'worker', '', '[telema] entrypoint: starting (TELEMA_PROCESS=worker)'],
	['21:06:35', 'worker', '', '[telema] entrypoint: starting BullMQ worker (no migrate)'],
	['21:06:36', 'web', '', '[telema] entrypoint: web path, migrate then Next.js'],
	['21:06:39', 'web', '', 'Prisma: 14 migrations found, all applied'],
	['21:06:41', 'web', '', '▲ Next.js 16.1.0, ready on http://0.0.0.0:3000'],
	['21:07:02', 'web', '', 'GET /sign-in 200 in 41ms'],
	['21:07:05', 'worker', '', '[worker] job done queue=notification-email id=1873'],
	['21:07:18', 'web', 'warn', 'GOOGLE_CLIENT_ID is empty: Google sign-in is off'],
	['21:07:31', 'web', '', 'GET /api/health 200 in 3ms'],
]

const line = ([t, p, lv, m, c], i) => ({
	at: new Date(at(t.slice(0, 5), t.slice(6))).toISOString(),
	stream: lv ? 'stderr' : 'stdout',
	text: m,
	container: c ?? `ss-telema-${p}-now`,
	level: lv || undefined,
	cursor: `draw.${i}`,
	serviceId: `draw-${p}`,
})

/** The lines of one part (or every part), as GET .../logs sends them. */
export function page(part, q = '', more = 0) {
	// `more`: lines that came after the drawing's last one (Live, while paused: "3 new").
	const after = Array.from({ length: more }, (_, i) => [
		'21:07:4' + i,
		'web',
		'',
		`GET /api/health 200 in ${i + 2}ms`,
	])
	const lines = [...LINES, ...after]
		.map(line)
		.filter((l) => !part || l.serviceId === `draw-${part}`)
		.filter((l) => !q || l.text.toLowerCase().includes(q.toLowerCase()))
	// Thirty two-minute bars from 20:30, as the drawing counts them.
	const start = Date.parse(at('20:30'))
	const buckets = Array.from({ length: 30 }, (_, i) => ({
		at: new Date(start + i * 120_000).toISOString(),
		matches: 0,
		errors: 0,
	}))
	for (const l of lines) {
		const b = buckets[Math.min(29, Math.max(0, Math.floor((Date.parse(l.at) - start) / 120_000)))]
		b.matches++
		if (l.level === 'error') b.errors++
	}
	const counts = ['web', 'worker', 'pg', 'redis'].map((p) => {
		const mine = lines.filter((l) => l.serviceId === `draw-${p}`)
		return {
			serviceId: `draw-${p}`,
			matches: mine.length,
			errors: mine.filter((l) => l.level === 'error').length,
			warnings: mine.filter((l) => l.level === 'warn').length,
		}
	})
	return { lines, buckets, counts, missing: [], next: '' }
}

/** The two copies of the 8:42 PM deploy, gone now; their lines are in the search too. */
export const STOPPED = {
	copies: [
		{
			serviceId: 'draw-web',
			part: 'Web',
			container: FAIL_WEB,
			stoppedAt: new Date(at('20:43', '13')).toISOString(),
			exitCode: 1,
			replaced: false,
			lines: [],
		},
		{
			serviceId: 'draw-worker',
			part: 'Worker',
			container: FAIL_WORKER,
			stoppedAt: new Date(at('21:06')).toISOString(),
			exitCode: null,
			replaced: true,
			lines: [],
		},
	],
}
