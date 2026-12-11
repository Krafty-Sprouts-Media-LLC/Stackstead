// One deployment's page in plain words (#1794, the design the owner approved on
// 2026-12-11): the sentence of what happened and what changed, and "What
// happened" as sentences with their times. All of it comes from what the API
// already gives: the deploy this deployment belongs to, and its recorded steps.

import { clockSeconds, whenIn } from '@/lib/format'
import { shortTag } from '@/lib/version'
import type { Entry, PartResult } from '@/routes/apps/deploy-entries'
import { changedThings, changesOf, joinNames, kindOf, softwareWords } from '@/routes/apps/deploy-words'
import type { Row } from '@/routes/deployments/model'
import { stepWord } from '@/routes/deployments/model'

/** What a deploy changed, as the facts say it: "memory 384 MB → 512 MB, CPU 0.5 → 1". */
export function changesText(e: Entry, nameOf: (p: PartResult) => string): string {
	const changes = changesOf(e)
	const says = (list: typeof changes) => {
		const kinds = ['memory', 'CPU', 'copies'] as const
		return kinds
			.flatMap((k) => list.filter((c) => c.what === k))
			.map((c) => `${c.what} ${c.from} → ${c.to}`)
			.join(', ')
	}
	const ids = [...new Set(changes.map((c) => c.serviceId))]
	if (ids.length < 2) return says(changes)
	return ids
		.map((id) => {
			const p = e.parts.find((x) => x.serviceId === id)
			return `${p ? nameOf(p) : id}: ${says(changes.filter((c) => c.serviceId === id))}`
		})
		.join('; ')
}

/** What a failed or part-failed deploy left running, part by part, from what was live before it. */
function leftWords(e: Entry, nameOf: (p: PartResult) => string): string {
	const failed = e.parts.filter((p) => p.state === 'failed')
	return (failed.length > 0 ? failed : e.parts)
		.map((p) =>
			p.before?.version
				? `${nameOf(p)} kept the ${whenIn(p.before.at)} version.`
				: `Nothing was live for ${nameOf(p)} before, so it is not running.`,
		)
		.join(' ')
}

/** The sentence under the title: what happened, and what changed. */
export function saidOf(
	e: Entry,
	o: { me: string | undefined; nameOf: (p: PartResult) => string; branch?: string },
): string {
	const who = e.startedByUserId && e.startedByUserId === o.me ? 'You' : e.startedBy || 'Someone'
	const names = joinNames(e.parts.map(o.nameOf))
	const many = e.parts.length > 1
	const going = e.state === 'running' || e.state === 'queued' || e.state === 'waiting'
	const ending =
		e.state === 'failed'
			? ` It stopped${e.failedStep ? ` at the ${stepWord(e.failedStep)} step` : ''}. ${leftWords(e, o.nameOf)}`
			: e.state === 'partial'
				? ' Some parts went live; the ones that failed kept the version before.'
				: e.state === 'cancelled'
					? ' It was cancelled before it finished. What was live is still live.'
					: ''
	const stopped = e.state === 'failed' || e.state === 'cancelled'
	const wait =
		e.state === 'queued'
			? ' It is waiting for its turn: another deploy is running.'
			: e.state === 'waiting'
				? ' It is waiting for a go-ahead before it goes on.'
				: ''
	if (e.rollbackOf) {
		const back = `${whenIn(e.rollbackOf.at)} deploy`
		if (going)
			return `${who} is rolling back. Stackstead is putting ${names} back on the version from the ${back}: new copies are started and checked, then visitors are moved over.${wait}`
		if (stopped) return `${who} tried to roll back ${names} to the version from the ${back}.${ending}`
		return `${who} rolled back. Stackstead put ${names} back on the version from the ${back}: new copies were started and checked, then visitors were moved over. Data was not rolled back.${ending}`
	}
	const copy = many ? 'new copies of them' : 'a new copy of it'
	if (e.label === 'Started again')
		return stopped
			? `${who} tried to start ${names} again.${ending}`
			: going
				? `${who} started ${names} again. Stackstead is starting ${copy}; the old ${many ? 'ones keep' : 'one keeps'} serving until ${many ? 'they answer' : 'it answers'}.${wait}`
				: `${who} started ${names} again. Stackstead started ${copy}, checked ${many ? 'they answered' : 'it answered'}, then stopped the old ${many ? 'ones' : 'one'}. Nothing else changed: same image, same data.${ending}`
	if (e.label === 'Turned on pgvector')
		return stopped
			? `${who} tried to turn on pgvector for ${names}.${ending}`
			: going
				? `${who} turned on pgvector for ${names}. Stackstead is starting ${copy} on an image that has it; the old ${many ? 'ones keep' : 'one keeps'} serving until ${many ? 'they answer' : 'it answers'}.${wait}`
				: `${who} turned on pgvector for ${names}. Stackstead started ${copy} on an image that has it, checked ${many ? 'they answered' : 'it answered'}, then stopped the old ${many ? 'ones' : 'one'}. The data stays as it was.${ending}`
	const changes = changesOf(e)
	if (kindOf(e) === 'settings') {
		const things = changes.length > 0 ? changedThings(changes) : 'memory and CPU'
		const dir =
			changes.length === 0
				? ''
				: changes.every((c) => c.up)
					? 'more'
					: changes.every((c) => !c.up)
						? 'less'
						: ''
		const changed = changes.length > 0 ? ` (${changesText(e, o.nameOf)})` : ''
		const head = dir
			? `${who} gave ${names} ${dir} ${things}${changed}.`
			: `${who} changed the ${things} of ${names}${changed}.`
		if (stopped) return `${head}${ending}`
		if (going)
			return `${head} Stackstead is starting ${copy} with the new size; the old ${many ? 'ones keep' : 'one keeps'} serving until ${many ? 'they answer' : 'it answers'}.${wait}`
		return `${head} Stackstead started ${copy} with the new size, checked ${many ? 'they answered' : 'it answered'}, then stopped the old ${many ? 'ones' : 'one'}. Nothing else changed: same image, same data.${ending}`
	}
	const head =
		e.trigger === 'git'
			? `A push to ${e.branch || o.branch || 'its branch'} started this deploy.`
			: e.trigger === 'registry' || e.trigger === 'watch'
				? 'Stackstead saw a new image.'
				: e.trigger === 'ci'
					? 'CI started this deploy with a deploy token.'
					: `${who} pressed Deploy.`
	if (stopped) return `${head}${ending}`
	if (going)
		return `${head} Stackstead is ${e.commit ? `building your code at ${e.commit.slice(0, 7)}` : 'getting the new version'} and starting new copies of ${names}. Visitors keep using what is live until the new copies pass their checks.${wait}`
	const got = e.commit ? `built your code at ${e.commit.slice(0, 7)}` : 'got the new version'
	return `${head} Stackstead ${got}, started new copies of ${names}, checked they answered, then moved visitors over.${ending}`
}

/** One line of "What happened": a step as a sentence, with its time. */
export type Happened = {
	id: string
	name: string
	said: string
	at: string
	state: 'ok' | 'bad' | 'run' | 'wait'
}

/** A step's name and sentence when it went well, by the step's key. */
function worded(key: string, e: Entry | undefined, commit: string): [string, string] | null {
	const short = commit.slice(0, 7)
	const settings = e ? kindOf(e) === 'settings' : false
	const images = [
		...new Set(
			(e?.parts ?? []).flatMap((p) =>
				p.version?.image
					? [
							softwareWords(p.version.image, p.version.tag).image ??
								`${p.version.image}:${shortTag(p.version.tag)}`,
						]
					: [],
			),
		),
	]
	switch (key) {
		case 'clone':
			return [
				'Got your code',
				short ? `Commit ${short} was fetched from GitHub.` : 'Your code was fetched from GitHub.',
			]
		case 'build':
			return ['Built your code', short ? `Commit ${short} was built into an image.` : 'The image was built.']
		case 'checks':
			return ['Waited for GitHub’s checks', 'Every check passed.']
		case 'snapshot':
		case 'backup':
			return ['Backed up the databases', 'A snapshot was taken before anything changed.']
		case 'moment':
			return ['Named a restore point', 'The database can go back to this moment.']
		case 'pull':
			return [
				images.length > 1 ? 'Got the images' : 'Got the image',
				images.length > 0
					? `${joinNames(images)} ${images.length > 1 ? 'were' : 'was'} made ready on the server.`
					: 'The image was made ready on the server.',
			]
		case 'folders':
			return ['Checked the image folders', 'What the image keeps was looked at before any copy started.']
		case 'before':
			return ['Ran the step before the release', 'It finished before the release step.']
		case 'release':
			return ['Ran the release step', 'It finished while the old version kept serving.']
		case 'after':
			return ['Ran the step after the deploy', 'It finished after visitors were moved.']
		case 'start':
		case 'health':
			return settings
				? ['Started a new copy with the new size', 'It started and answered its health check.']
				: ['Started new copies', 'They started and answered their health checks.']
		case 'switch':
			return settings
				? ['Moved over to the new copy', 'The old one is kept for a moment in case you roll back.']
				: [
						'Moved visitors over',
						'Visitors now reach the new copies. The old version is kept for rolling back.',
					]
		case 'stop':
			return ['Stopped the old copies', 'They were given time to finish what they were doing.']
		default:
			return null
	}
}

/** The steps of a deployment as plain sentences with their times; only the steps themselves, never their parts. */
export function happenedOf(list: Row[], e: Entry | undefined, d: { commit: string }): Happened[] {
	const out: Happened[] = []
	for (const r of list) {
		if (r.parent) continue
		const top = r.key.split(':')[0]
		const w = worded(top, e, d.commit)
		if (!w) continue
		const [name, said] = w
		const at = clockSeconds(r.finishedAt ?? r.runAt ?? r.startedAt)
		switch (r.state) {
			case 'succeeded':
				out.push({ id: r.key, name, said, at, state: 'ok' })
				break
			case 'failed':
				out.push({ id: r.key, name, said: `It failed: ${r.message || 'see the log'}`, at, state: 'bad' })
				break
			case 'running':
				out.push({
					id: r.key,
					name,
					said: 'This is happening now.',
					at: clockSeconds(r.runAt ?? r.startedAt),
					state: 'run',
				})
				break
			case 'skipped':
				out.push({ id: r.key, name, said: 'Skipped: there was nothing to do.', at, state: 'wait' })
				break
			case 'cancelled':
				out.push({ id: r.key, name, said: 'It was cancelled.', at, state: 'wait' })
				break
			default:
				out.push({ id: r.key, name, said: 'Not reached.', at: '', state: 'wait' })
		}
	}
	return out
}
