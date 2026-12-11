// A deployment's page in plain words (#1794): the sentence of what happened and
// what changed, the facts, and "What happened" as sentences with their times.
import { describe, expect, it } from 'vitest'
import type { Entry, PartResult, PartVersion } from '@/routes/apps/deploy-entries'
import type { Row } from '@/routes/deployments/model'
import { changesText, happenedOf, saidOf } from '@/routes/deployments/plain'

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
	createdAt: '2026-12-11T05:02:00Z',
	startedAt: '2026-12-11T05:02:00Z',
	finishedAt: '2026-12-11T05:02:09Z',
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
const name = (p: PartResult) => p.name
const prior = (version: PartVersion) => ({
	deployId: 'b',
	deploymentId: 'b',
	at: '2026-12-10T10:00:00Z',
	version,
})
const grown = part('postgres', {
	version: v({ memoryBytes: 512 << 20, cpu: 1 }),
	before: prior(v({ memoryBytes: 384 << 20, cpu: 0.5 })),
})

describe('changesText', () => {
	it('says memory and CPU before and after', () => {
		expect(changesText(entry({ parts: [grown] }), name)).toBe('memory 384 MB → 512 MB, CPU 0.5 → 1')
	})
	it('names the part when several changed', () => {
		const other = { ...grown, serviceId: 'redis', name: 'redis' }
		expect(changesText(entry({ parts: [grown, other] }), name)).toBe(
			'postgres: memory 384 MB → 512 MB, CPU 0.5 → 1; redis: memory 384 MB → 512 MB, CPU 0.5 → 1',
		)
	})
	it('is empty when nothing changed', () => {
		expect(changesText(entry({ parts: [part('web')] }), name)).toBe('')
	})
})

describe('saidOf', () => {
	const o = { me: 'u1', nameOf: name, branch: 'main' }
	it('says what a settings deploy did and changed', () => {
		expect(saidOf(entry({ parts: [grown] }), o)).toBe(
			'You gave postgres more memory and CPU (memory 384 MB → 512 MB, CPU 0.5 → 1). Stackstead started a new copy of it with the new size, checked it answered, then stopped the old one. Nothing else changed: same image, same data.',
		)
	})
	it('says what a code deploy did', () => {
		const e = entry({ commit: '6045517aaa', parts: [part('web'), part('worker')] })
		expect(saidOf(e, o)).toBe(
			'You pressed Deploy. Stackstead built your code at 6045517, started new copies of web and worker, checked they answered, then moved visitors over.',
		)
		expect(saidOf({ ...e, trigger: 'git', branch: 'main' }, o)).toMatch(
			/^A push to main started this deploy\. /,
		)
	})
	it('says when it stopped, and when it was cancelled', () => {
		const e = entry({ state: 'failed', failedStep: 'release', parts: [part('web')] })
		expect(saidOf(e, o)).toMatch(/It stopped at the release step\./)
		expect(saidOf(entry({ state: 'cancelled', parts: [part('web')] }), o)).toMatch(
			/It was cancelled before it finished\./,
		)
	})
	it('a failed code deploy says what failed first, then what each part kept', () => {
		const e = entry({
			state: 'failed',
			failedStep: 'release',
			commit: '6045517aaa',
			parts: [part('web', { state: 'failed', before: prior(v({ tag: '1' })) })],
		})
		const said = saidOf(e, o)
		expect(said).toMatch(/^You pressed Deploy\. It stopped at the release step\. web kept the .+ version\.$/)
		expect(said).not.toMatch(/moved visitors over|still live/)
	})
	it('a failed first deploy says nothing was live before, never that the version before is live', () => {
		const e = entry({ state: 'failed', failedStep: 'build', parts: [part('web', { state: 'failed' })] })
		const said = saidOf(e, o)
		expect(said).toMatch(/Nothing was live for web before, so it is not running\.$/)
		expect(said).not.toMatch(/version before is still live/)
	})
	it('a deploy that is running, queued or waiting is said in the present', () => {
		const run = entry({ state: 'running', commit: '6045517aaa', parts: [part('web')] })
		expect(saidOf(run, o)).toBe(
			'You pressed Deploy. Stackstead is building your code at 6045517 and starting new copies of web. Visitors keep using what is live until the new copies pass their checks.',
		)
		expect(saidOf({ ...run, state: 'queued' }, o)).toMatch(/It is waiting for its turn/)
		expect(saidOf({ ...run, state: 'waiting' }, o)).toMatch(/It is waiting for a go-ahead/)
		expect(saidOf({ ...run, state: 'running' }, o)).not.toMatch(/checked they answered/)
	})
	it('has its own sentence for Started again', () => {
		const e = entry({ label: 'Started again', parts: [part('redis')] })
		expect(saidOf(e, o)).toBe(
			'You started redis again. Stackstead started a new copy of it, checked it answered, then stopped the old one. Nothing else changed: same image, same data.',
		)
		expect(saidOf(e, o)).not.toMatch(/memory|CPU/)
	})
	it('has its own sentence for pgvector, which changes the image', () => {
		const e = entry({ label: 'Turned on pgvector', parts: [part('postgres')] })
		const said = saidOf(e, o)
		expect(said).toBe(
			'You turned on pgvector for postgres. Stackstead started a new copy of it on an image that has it, checked it answered, then stopped the old one. The data stays as it was.',
		)
		expect(said).not.toMatch(/same image|memory|CPU/)
	})
})

describe('happenedOf', () => {
	const row = (
		key: string,
		label: string,
		state: Row['state'],
		end: string | null,
		extra: Partial<Row> = {},
	): Row => ({
		key,
		label,
		sub: '',
		state,
		startedAt: '2026-12-11T05:02:00Z',
		finishedAt: end,
		...extra,
	})
	it('names a built part’s image by its sha, never the digest (#1800)', () => {
		const sha = `4f1c2a9${'0'.repeat(33)}`
		const out = happenedOf(
			[row('pull', 'Download the image', 'succeeded', '2026-12-11T05:02:01Z')],
			entry({
				parts: [
					part('web', {
						version: v({ image: 'ghcr.io/acme/telema-web', tag: `${sha}@sha256:${'a'.repeat(64)}` }),
					}),
				],
			}),
			{ commit: '' },
		)
		expect(out[0].said).toBe('ghcr.io/acme/telema-web:4f1c2a9 was made ready on the server.')
	})
	it('turns each step into a sentence with its time', () => {
		const out = happenedOf(
			[
				row('pull', 'Download the image', 'succeeded', '2026-12-11T05:02:01Z'),
				row('start', 'Start and check', 'succeeded', '2026-12-11T05:02:05Z'),
				row('build:a', 'a', 'succeeded', null, { parent: 'build' }),
			],
			entry({ parts: [part('postgres')] }),
			{ commit: '' },
		)
		expect(out.map((h) => [h.name, h.said, h.state])).toEqual([
			['Got the image', 'postgres:18-trixie was made ready on the server.', 'ok'],
			['Started new copies', 'They started and answered their health checks.', 'ok'],
		])
		expect(out[0].at).toMatch(/^\d{2}:\d{2}:\d{2}$/)
	})
	it('says a failed step with its reason, and a step not reached', () => {
		const out = happenedOf(
			[
				row('release', 'Release step', 'failed', '2026-12-11T05:02:05Z', { message: 'exit code 1' }),
				row('switch', 'Go live', 'idle', null),
			],
			entry(),
			{ commit: '' },
		)
		expect(out[0]).toMatchObject({
			name: 'Ran the release step',
			said: 'It failed: exit code 1',
			state: 'bad',
		})
		expect(out[1]).toMatchObject({ said: 'Not reached.', state: 'wait', at: '' })
	})
})
