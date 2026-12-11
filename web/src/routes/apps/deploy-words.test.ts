// The plain words of the Deployments tab and a deployment's page (#1794): what a
// part runs, what a deploy changed, its title, what started it, and the step a
// running deploy is at.
import { describe, expect, it } from 'vitest'
import type { Entry, PartResult, PartVersion } from '@/routes/apps/deploy-entries'
import { shortVersion } from '@/routes/apps/deploy-entries'
import {
	arrivalRows,
	byWords,
	changesOf,
	dayName,
	goingSteps,
	joinNames,
	kindOf,
	liveMeta,
	memoryWords,
	runsRows,
	softwareOf,
	softwareWords,
	startedWords,
	titleOf,
	whenAt,
} from '@/routes/apps/deploy-words'

const v = (o: Partial<PartVersion> = {}): PartVersion => ({ image: 'postgres', tag: '18-trixie', ...o })
const part = (id: string, o: Partial<PartResult> = {}): PartResult => ({
	serviceId: id,
	name: id,
	kind: 'app',
	deploymentId: `dep-${id}`,
	state: 'live',
	version: v(),
	before: null,
	...o,
})
const entry = (o: Partial<Entry> = {}): Entry => ({
	id: 'd1',
	deploymentIds: ['dep-1'],
	state: 'succeeded',
	trigger: 'dashboard',
	startedBy: 'Ada',
	startedByUserId: 'u1',
	createdAt: '2026-12-11T04:26:00Z',
	startedAt: '2026-12-11T04:26:00Z',
	finishedAt: '2026-12-11T04:26:43Z',
	tag: 'latest',
	source: 'registry',
	commit: '',
	commitMessage: '',
	label: '',
	rollbackOf: null,
	live: false,
	versionLive: false,
	failedStep: '',
	reason: '',
	parts: [],
	...o,
})
const prior = (version: PartVersion) => ({
	deployId: 'b',
	deploymentId: 'b',
	at: '2026-12-10T10:00:00Z',
	version,
})
const name = (p: PartResult) => p.name

describe('softwareOf', () => {
	it('names the software and its version from the image and tag', () => {
		expect(softwareOf('postgres', '18-trixie')).toEqual({
			name: 'PostgreSQL',
			version: '18',
			image: 'postgres:18-trixie',
		})
		expect(softwareOf('docker.io/library/redis', '8')).toEqual({
			name: 'Redis',
			version: '8',
			image: 'docker.io/library/redis:8',
		})
		expect(softwareOf('redis', '8.12.1-alpine')?.version).toBe('8.12.1')
		expect(softwareOf('postgres', '18@sha256:abc')?.image).toBe('postgres:18')
		expect(softwareOf('pgvector/pgvector', 'pg17')).toMatchObject({
			name: 'PostgreSQL with pgvector',
			version: '17',
		})
	})
	it('has no version for a moving tag, and no name for an unknown image', () => {
		expect(softwareOf('mysql', 'latest')).toEqual({ name: 'MySQL', version: null, image: 'mysql:latest' })
		expect(softwareOf('ghcr.io/org/telema', 'latest')).toBeNull()
	})
	it('writes it as the tab and the page do, and shows an unknown image as it is', () => {
		expect(softwareWords('postgres', '18-trixie')).toEqual({
			text: 'PostgreSQL 18',
			image: 'postgres:18-trixie',
		})
		expect(softwareWords('mysql', 'latest')).toEqual({ text: 'MySQL', image: 'mysql:latest' })
		expect(softwareWords('ghcr.io/org/telema', 'v2')).toEqual({ text: 'ghcr.io/org/telema:v2', image: null })
	})
})

describe('what changed', () => {
	it('says memory and CPU before and after', () => {
		const e = entry({
			parts: [
				part('postgres', {
					version: v({ memoryBytes: 512 << 20, cpu: 1 }),
					before: prior(v({ memoryBytes: 384 << 20, cpu: 0.5 })),
				}),
			],
		})
		expect(changesOf(e)).toEqual([
			{ serviceId: 'postgres', what: 'memory', from: '384 MB', to: '512 MB', up: true },
			{ serviceId: 'postgres', what: 'CPU', from: '0.5', to: '1', up: true },
		])
	})
	it('writes memory in MB or GB', () => {
		expect(memoryWords(384 << 20)).toBe('384 MB')
		expect(memoryWords(1536 << 20)).toBe('1.5 GB')
		expect(memoryWords(2 * 1024 ** 3)).toBe('2 GB')
		expect(memoryWords(0)).toBe('no limit')
	})
	it('finds nothing when nothing changed or nothing was before', () => {
		expect(changesOf(entry({ parts: [part('a', { before: prior(v()) })] }))).toEqual([])
		expect(changesOf(entry({ parts: [part('a')] }))).toEqual([])
	})
})

describe('kindOf', () => {
	it('is settings when the same image only got a new size, else code', () => {
		const same = part('postgres', { version: v({ memoryBytes: 2 }), before: prior(v({ memoryBytes: 1 })) })
		expect(kindOf(entry({ parts: [same] }))).toBe('settings')
		expect(kindOf(entry({ parts: [part('web')] }))).toBe('code')
		expect(kindOf(entry({ commit: 'abc1234', parts: [same] }))).toBe('code')
		expect(kindOf(entry({ label: 'Changed its memory and CPU', parts: [part('x')] }))).toBe('settings')
		expect(
			kindOf(entry({ parts: [part('web', { version: v({ tag: '2' }), before: prior(v({ tag: '1' })) })] })),
		).toBe('code')
	})
})

describe('kindOf, pgvector', () => {
	it('puts turning on pgvector under Code, as it changes the image; starting again stays under Settings', () => {
		expect(kindOf(entry({ label: 'Turned on pgvector', parts: [part('postgres')] }))).toBe('code')
		expect(kindOf(entry({ label: 'Started again', parts: [part('redis')] }))).toBe('settings')
	})
})

describe('titleOf', () => {
	const sized = (id: string, mem: number, cpu?: number) =>
		part(id, { version: v({ memoryBytes: mem, cpu }), before: prior(v({ memoryBytes: mem / 2, cpu })) })
	it('is the commit message for code', () => {
		expect(
			titleOf(
				entry({
					commit: '6045517aa',
					commitMessage: 'fix(move): name it',
					parts: [part('web', { before: prior(v({ tag: '1' })) })],
				}),
				name,
			),
		).toBe('fix(move): name it')
	})
	it('says what a settings deploy changed, for which parts', () => {
		expect(titleOf(entry({ parts: [sized('redis', 2, 1)] }), name)).toBe('New memory for redis')
		const both = part('postgres', {
			version: v({ memoryBytes: 2, cpu: 1 }),
			before: prior(v({ memoryBytes: 1, cpu: 0.5 })),
		})
		expect(titleOf(entry({ parts: [both] }), name)).toBe('New memory and CPU for postgres')
		expect(titleOf(entry({ parts: [sized('postgres', 2), sized('redis', 2)] }), name)).toBe(
			'New memory for postgres and redis',
		)
	})
	it('reads the label when the change is not in the versions', () => {
		const p = [part('redis')]
		expect(titleOf(entry({ label: 'Changed its memory and CPU', parts: p }), name)).toBe(
			'New memory and CPU for redis',
		)
		expect(titleOf(entry({ label: 'Started again', parts: p }), name)).toBe('Started redis again')
		expect(titleOf(entry({ label: 'Update Redis 8.12.1 → 8.12.2', parts: p }), name)).toBe(
			'Updated Redis to 8.12.2',
		)
	})
	it('says new code when a commit has no message', () => {
		expect(
			titleOf(
				entry({
					commit: '6045517aa',
					parts: [part('web', { before: prior(v({ tag: '1' })), version: v({ tag: '2' }) })],
				}),
				name,
			),
		).toBe('New code for web')
		expect(titleOf(entry({ commit: '6045517aa', parts: [part('web')] }), name)).toBe('First deploy of web')
	})

	it('says every part only when every part of the environment was new, and before the commit message', () => {
		const two = [part('a'), part('b')]
		expect(titleOf(entry({ parts: two }), name, 2)).toBe('First deploy of every part')
		expect(titleOf(entry({ parts: two }), name, 3)).toBe('First deploy of a and b')
		expect(
			titleOf(entry({ commit: '6045517aa', commitMessage: 'feat: first', parts: [part('a')] }), name, 1),
		).toBe('First deploy of a')
	})

	it('says first deploy, a rollback, or a new version', () => {
		expect(titleOf(entry({ parts: [part('a'), part('b')] }), name)).toBe('First deploy of every part')
		expect(titleOf(entry({ parts: [part('a')] }), name)).toBe('First deploy of a')
		const next = part('web', { version: v({ tag: '2' }), before: prior(v({ tag: '1' })) })
		expect(titleOf(entry({ parts: [next] }), name)).toBe('New version of web')
		expect(
			titleOf(
				entry({
					rollbackOf: { deployId: 'x', deploymentId: 'x', at: '2026-12-10T21:07:00Z' },
					parts: [next],
				}),
				name,
			),
		).toMatch(/^Rolled back to the .* deploy$/)
	})
})

describe('startedWords', () => {
	const ctx = { me: 'u1', branch: 'main', waitedForChecks: true }
	it('says who pressed Deploy, with the code', () => {
		expect(startedWords(entry({ commit: '6045517aa', parts: [part('web')] }), ctx)).toBe(
			'You pressed Deploy · code 6045517',
		)
		expect(startedWords(entry({ startedByUserId: 'u2', startedBy: 'Bo' }), ctx)).toBe('Bo pressed Deploy')
	})
	it('says a push, after the checks when it waited for them', () => {
		const push = entry({
			trigger: 'git',
			source: 'git',
			commit: '6045517aa',
			branch: 'main',
			startedByUserId: null,
		})
		expect(startedWords(push, ctx)).toBe('A push to main, after GitHub’s checks passed · code 6045517')
		expect(startedWords(push, { ...ctx, waitedForChecks: false })).toBe('A push to main · code 6045517')
		expect(startedWords({ ...push, failedStep: 'checks' }, ctx)).toBe('A push to main · code 6045517')
	})
	it('says a settings change, and the other ways in', () => {
		const sized = part('postgres', {
			version: v({ memoryBytes: 2, cpu: 1 }),
			before: prior(v({ memoryBytes: 1, cpu: 0.5 })),
		})
		expect(startedWords(entry({ parts: [sized] }), ctx)).toBe('You changed its memory and CPU')
		expect(startedWords(entry({ parts: [sized, { ...sized, serviceId: 'r' }] }), ctx)).toBe(
			'You changed their memory and CPU',
		)
		expect(startedWords(entry({ trigger: 'registry', startedBy: '', startedByUserId: null }), ctx)).toBe(
			'Stackstead saw a new image',
		)
		expect(startedWords(entry({ trigger: 'ci', startedBy: '', startedByUserId: null }), ctx)).toBe(
			'CI, with a deploy token',
		)
		expect(startedWords(entry({ trigger: 'rollback' }), ctx)).toBe('You rolled back')
	})
})

describe('small words', () => {
	it('joins names', () => {
		expect(joinNames([])).toBe('')
		expect(joinNames(['web'])).toBe('web')
		expect(joinNames(['web', 'worker'])).toBe('web and worker')
		expect(joinNames(['a', 'b', 'c'])).toBe('a, b and c')
	})
	it('names the day', () => {
		const now = new Date('2026-12-11T12:00:00')
		expect(dayName('2026-12-11T01:00:00', now)).toBe('Today')
		expect(dayName('2026-12-10T23:00:00', now)).toBe('Yesterday')
		expect(dayName('2026-12-03T10:00:00', now)).toBe('Thu 3 Dec')
	})
})

describe('goingSteps', () => {
	const st = (key: string, state: string, serviceId?: string) => ({
		deploymentId: 'dep',
		key,
		state,
		serviceId,
	})
	it('says the step in words, and how far along', () => {
		const e = entry({
			state: 'running',
			parts: [part('postgres', { state: 'started' }), part('redis', { state: 'starting' })],
			steps: [
				st('pull', 'succeeded'),
				st('snapshot:db', 'succeeded'),
				st('start:postgres', 'succeeded', 'postgres'),
				st('start:redis', 'running', 'redis'),
			],
		})
		expect(goingSteps(e, name)).toEqual({
			list: [
				'getting the images',
				'backing up the databases',
				'starting postgres',
				'starting redis',
				'checking they answer',
				'moving visitors over',
			],
			at: 4,
		})
	})
	it('leaves out a backup or release that is not part of the deploy, and starts at the first when nothing ran', () => {
		const e = entry({ state: 'queued', parts: [part('web')], steps: [] })
		expect(goingSteps(e, name)).toEqual({
			list: ['getting the images', 'starting web', 'checking they answer', 'moving visitors over'],
			at: 1,
		})
	})
})

describe('runsRows', () => {
	const svc = (id: string, image: string, tag: string, kind = 'app', git = false) => ({
		id,
		name: id,
		kind,
		image,
		tag,
		git,
	})
	it('says what each part runs, joining parts that run the same', () => {
		const entries = [
			entry({
				parts: [
					part('web', { version: v({ image: 'reg/web', tag: 'x', commit: '6045517aaa' }) }),
					part('worker', { version: v({ image: 'reg/web', tag: 'x', commit: '6045517aaa' }) }),
				],
			}),
		]
		const rows = runsRows(
			[
				svc('web', 'reg/web', 'x', 'app', true),
				svc('worker', 'reg/web', 'x', 'app', true),
				svc('postgres', 'postgres', '18-trixie', 'database'),
				svc('mine', 'ghcr.io/o/mine', 'v2'),
			],
			entries,
		)
		expect(rows).toEqual([
			{ label: 'web and worker run', kind: 'code', code: '6045517' },
			{ label: 'postgres runs', kind: 'software', text: 'PostgreSQL 18', image: 'postgres:18-trixie' },
			{ label: 'mine runs', kind: 'software', text: 'ghcr.io/o/mine:v2', image: null },
		])
	})
})

describe('runsRows, only what is live', () => {
	it('never reads the code from a deploy that failed', () => {
		const failed = entry({
			state: 'failed',
			commit: 'deadbee1234',
			parts: [
				part('web', { state: 'failed', version: v({ image: 'reg/web', tag: 'x', commit: 'deadbee1234' }) }),
			],
		})
		const rows = runsRows(
			[{ id: 'web', name: 'web', kind: 'app', image: 'reg/web', tag: 'x', git: true }],
			[failed],
		)
		expect(rows).toEqual([{ label: 'web runs', kind: 'code', code: '' }])
	})
})

describe('arrivalRows', () => {
	it('says when a push deploys by itself', () => {
		const a = { git: { names: ['web', 'worker'], waitsForChecks: true }, lost: [], registry: [], ci: false }
		expect(arrivalRows(a, 'main')).toEqual([
			{
				label: 'When you push to main',
				text: 'web and worker deploy by themselves, once GitHub’s checks pass',
			},
		])
		expect(arrivalRows({ ...a, git: { names: ['web'], waitsForChecks: false } }, 'main')[0].text).toBe(
			'web deploys by itself',
		)
	})
	it('says where a registry image comes from', () => {
		const a = {
			git: { names: [], waitsForChecks: true },
			lost: [],
			registry: [{ image: 'ghcr.io/o/t', tag: 'latest', everySeconds: 60 }],
			ci: false,
		}
		expect(arrivalRows(a, 'main')).toEqual([
			{ label: 'New versions come from', text: 'ghcr.io/o/t, tag latest, checked every minute' },
		])
	})
})

describe('the live line', () => {
	const now = new Date('2026-12-11T12:00:00')
	it('says when with "at"', () => {
		expect(whenAt('2026-12-11T04:27:00', now)).toBe('today at 04:27')
		expect(whenAt('2026-12-10T20:28:00', now)).toBe('yesterday at 20:28')
	})
	it('says who in the middle of a sentence', () => {
		expect(byWords(entry(), 'u1')).toBe('you')
		expect(byWords(entry({ startedByUserId: null }), 'u1')).toBe('Ada')
		expect(byWords(entry({ trigger: 'git', branch: 'main', startedByUserId: null }), 'u1')).toBe(
			'a push to main',
		)
	})
	it('puts it in one line', () => {
		const e = entry({ commit: '6045517aaa', finishedAt: '2026-12-11T04:27:00' })
		expect(liveMeta(e, 'u1', 'main', '43 s', now)).toBe(
			'Your code at 6045517, deployed today at 04:27 by you · took 43 s',
		)
		expect(liveMeta(entry({ finishedAt: '2026-12-11T04:27:00' }), 'u1', 'main', '', now)).toBe(
			'Deployed today at 04:27 by you',
		)
	})
})

describe('a built part’s tag in words (#1800)', () => {
	const sha = `4f1c2a9${'0'.repeat(33)}`
	it('softwareWords of an image not known shows the sha short, without the digest', () => {
		expect(softwareWords('ghcr.io/acme/telema-web', `${sha}@sha256:${'a'.repeat(64)}`)).toEqual({
			text: 'ghcr.io/acme/telema-web:4f1c2a9',
			image: null,
		})
	})
	it('shortVersion names a built part by its sha, not the digest', () => {
		expect(
			shortVersion(
				v({
					image: 'ghcr.io/acme/web',
					tag: `${sha}@sha256:${'b'.repeat(64)}`,
					digest: `sha256:${'b'.repeat(64)}`,
				}),
			),
		).toBe('4f1c2a9')
	})
})
