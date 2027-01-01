// Deploy behaviour of a service: the deploy group panel (#891, redesigned in
// #1805 to the v7 drawing, views/group7.js). Three sections in the order of what a
// person wants: how new versions arrive (a push, a new image, or CI), what
// deploys together (the parts, the name, leaving), and the commands around a
// deploy. Each section has one Save that says what it saved. The services in a
// group always deploy together.
import { useQuery } from '@tanstack/react-query'
import { type ReactNode, useState } from 'react'
import { toast } from 'sonner'
import { projectsQuery, type Service } from '@/api/apps'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { Confirm, Pick } from '@/components/confirm'
import { Go } from '@/components/link'
import { Section } from '@/components/section'
import { Tag } from '@/components/tag'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Spinner } from '@/components/ui/spinner'
import { clockWhen } from '@/lib/format'
import { couldWords, type GroupValues, readsWords, shareWith, stopsWords } from '@/routes/apps/app-values'
import { useAppKey, usePartHref } from '@/routes/apps/PartChoice'
import { Labelled } from '@/routes/apps/part/settings/words'
import { useRefreshService, wsPath } from '@/routes/services/queries'
import { useCurrentWorkspace } from '@/workspace'

/** Splits a command line into words, keeping quoted parts together. */
export function splitCommand(line: string): string[] {
	// As a shell splits: '…' as written, "…" with \" and \\, \ before any
	// other character outside quotes, and quoted pieces joined to their word.
	const out: string[] = []
	let word: string | null = null
	for (let i = 0; i < line.length; i++) {
		const c = line[i]
		if (/\s/.test(c)) {
			if (word !== null) out.push(word)
			word = null
			continue
		}
		word ??= ''
		if (c === "'") {
			const end = line.indexOf("'", i + 1)
			const stop = end < 0 ? line.length : end
			word += line.slice(i + 1, stop)
			i = stop
		} else if (c === '"') {
			for (i++; i < line.length && line[i] !== '"'; i++) {
				if (line[i] === '\\' && (line[i + 1] === '"' || line[i + 1] === '\\')) i++
				word += line[i]
			}
		} else if (c === '\\' && i + 1 < line.length) {
			word += line[++i]
		} else {
			word += c
		}
	}
	if (word !== null) out.push(word)
	return out
}

/** Joins words into a command line that splitCommand reads back the same: a word with a space or a quote is quoted (#1195). */
export function joinCommand(words: string[]): string {
	return words
		.map((w) => {
			if (w !== '' && !/[\s"'\\]/.test(w)) return w
			if (!w.includes("'")) return `'${w}'`
			return `"${w.replace(/[\\"]/g, '\\$&')}"`
		})
		.join(' ')
}

/** Runs an API call with a busy flag, an error message and a toast. */
function useCall() {
	const [busy, setBusy] = useState(false)
	const [error, setError] = useState('')
	const run = async <T,>(fn: () => Promise<T>, ok: string | ((r: T) => string), undo?: () => void) => {
		setBusy(true)
		setError('')
		try {
			const r = await fn()
			toast.success(
				typeof ok === 'function' ? ok(r) : ok,
				undo ? { action: { label: 'Undo', onClick: undo } } : undefined,
			)
			return true
		} catch (e) {
			setError(e instanceof Error ? e.message : 'Nothing was changed. Try again.')
			return false
		} finally {
			setBusy(false)
		}
	}
	return { busy, error, run }
}

/** A Go duration ("5m0s", "1h0m0s") as one of the EVERY keys; 1m when unknown. */
function goEvery(d: string | undefined): string {
	const short = (d ?? '').replace(/(\d)m0s$/, '$1m').replace(/(\d)h0m$/, '$1h')
	return EVERY.some(([k]) => k === short) ? short : '1m'
}

/** A pattern that follows the running tag's major version: 1.2.0 gives 1.*, v2.4.0 gives v2.*; none for a tag that is not a version. */
export function suggestPattern(tag: string): string {
	const m = /^(v?)(\d+)\.\d+/.exec(tag)
	return m ? `${m[1]}${m[2]}.*` : ''
}

/** What happens now, in words, for a repository, a pattern and a check interval (#1805). */
export function arrivalWords(repo: string, pattern: string, everyKey: string): string {
	const p = pattern.trim()
	const r = repo.trim()
	if (!p || !r) return 'Nothing deploys by itself. New images wait for a deploy from here.'
	const major = /^(v?\d+)\.\*$/.exec(p)
	const what = major ? `New ${major[1]}.x images of ${r}` : `New images of ${r} matching ${p}`
	const every = (EVERY.find(([k]) => k === everyKey)?.[1] ?? '1 minute').toLowerCase()
	return `${what} deploy by themselves, checked every ${every === '1 minute' ? 'minute' : every}.`
}

/** Whether Go's path.Match takes the glob, which is the server's own test (group.set_watch). A class needs a first item that is not ] or -, no - before ], and no range followed by -. */
function globOk(p: string): boolean {
	let i = 0
	// One character of a class, as Go's getEsc reads it: not - or ], \ takes the next one, and the pattern goes on after it.
	const item = (): boolean => {
		if (i >= p.length || p[i] === '-' || p[i] === ']') return false
		if (p[i] === '\\' && ++i >= p.length) return false
		i++
		return i < p.length
	}
	while (i < p.length) {
		if (p[i] === '\\') {
			if (++i >= p.length) return false
			i++
		} else if (p[i] === '[') {
			i++
			if (p[i] === '^') i++
			for (let n = 0; ; n++) {
				if (p[i] === ']' && n > 0) {
					i++
					break
				}
				if (!item()) return false
				if (p[i] === '-') {
					i++
					if (!item()) return false
				}
			}
		} else i++
	}
	return true
}

/** Why the server would refuse a watch pattern (group.set_watch), or '' when it would take it: no space, slash, colon or at sign, and a glob that path.Match takes. */
export function patternProblem(pattern: string): string {
	const p = pattern.trim()
	if (!p) return ''
	if (/[ /:@]/.test(p) || !globOk(p)) return 'Follow a tag (latest) or a version pattern such as v* or v2.*.'
	return ''
}

/** Words joined as a sentence: "web", "web and worker", "web, worker and cron". */
export function joinWords(words: string[]): string {
	if (words.length < 2) return words[0] ?? ''
	return `${words.slice(0, -1).join(', ')} and ${words.at(-1)}`
}

/** One way new versions arrive: a radio card that opens its own words or controls when chosen. */
function ArriveOption({
	value,
	on,
	title,
	pick,
	children,
}: {
	value: 'push' | 'image' | 'ci'
	on: boolean
	title: string
	pick: (v: 'push' | 'image' | 'ci') => void
	children: ReactNode
}) {
	return (
		<div className={`rounded-lg border p-3 ${on ? 'border-brand' : 'border-line'}`}>
			<label className="flex w-full cursor-pointer items-center gap-2 text-ui font-medium">
				<input
					type="radio"
					name="arrive"
					className="peer sr-only"
					checked={on}
					onChange={() => pick(value)}
				/>
				<span
					aria-hidden="true"
					className={`size-3.5 shrink-0 rounded-full border peer-focus-visible:ring-2 peer-focus-visible:ring-brand ${on ? 'border-brand bg-brand' : 'border-line-strong'}`}
				/>
				{title}
			</label>
			{on && <div className="mt-3 ml-5.5 grid gap-3 text-ui text-ink-2">{children}</div>}
		</div>
	)
}

/** The release step's part when none is chosen: the first part built from the repository. */
const FIRST = '-'

const EVERY: [string, string][] = [
	['1m', '1 minute'],
	['5m', '5 minutes'],
	['15m', '15 minutes'],
	['30m', '30 minutes'],
	['1h', '1 hour'],
]

/** The deploy group panel (#891, #1805): three sections, how new versions arrive (a push, a new image or CI), what deploys together (the parts, the name, leaving), and the commands around a deploy. Each section has one Save that sends only what it owns. `onClose` shuts the sheet when a link inside it leaves for another page. */
export function DeployBehaviour({ s, onClose }: { s: Service; onClose?: () => void }) {
	const w = useCurrentWorkspace()
	const projects = useQuery(projectsQuery(w.id))
	const refresh = useRefreshService()
	const appKey = useAppKey()
	const settings = usePartHref(s.id)
	const env = projects.data?.flatMap((p) => p.environments).find((e) => e.id === s.environmentId)
	const peers = env?.services ?? []
	const members = s.groupId ? peers.filter((x) => x.groupId === s.groupId) : []
	// The environment's other groups, by their own names (#115), parts or not.
	const otherGroups = (env?.groups ?? []).filter((g) => g.id !== s.groupId)
	const group = useCall()
	const watch = useCall()
	const [groupName, setGroupName] = useState(s.name)
	const [repo, setRepo] = useState(s.image)
	const [picked, setJoin] = useState('')
	// The first other group until one is picked: the groups may load after the panel.
	const join = picked || (otherGroups[0]?.id ?? '')
	const [leaving, setLeaving] = useState(false)
	// Start from the group's saved values, so saving never blanks them.
	const [cmd, setCmd] = useState(joinCommand(s.group?.releaseCommand ?? []))
	// Quoted as they were given: saving any one of them sends all three (#2320).
	const [before, setBefore] = useState(joinCommand(s.group?.beforeRelease ?? []))
	const [after, setAfter] = useState(joinCommand(s.group?.afterDeploy ?? []))
	const hooks = useCall()
	// The group's own name and repository, edited in place (#947).
	const edit = useCall()
	const [editName, setEditName] = useState(s.group?.name ?? '')
	const [editRepo, setEditRepo] = useState(s.group?.imageRepo ?? '')
	// The part the release step runs in; FIRST is the first part built from the repository.
	// A part that has since left the group or was deleted starts as the first one, so saving clears it.
	const [releasePart, setReleasePart] = useState(
		members.some((m) => m.name === s.group?.releasePart) ? (s.group?.releasePart ?? FIRST) : FIRST,
	)
	const [pattern, setPattern] = useState(s.group?.watchPattern ?? '')
	const [every, setEvery] = useState(goEvery(s.group?.watchEvery))
	const arrive = useCall()
	// Commands around a deploy are folded away until the group has one.
	const hasCommands = !!(
		s.group?.releaseCommand?.length ||
		s.group?.beforeRelease?.length ||
		s.group?.afterDeploy?.length
	)
	const [foldOpen, setFoldOpen] = useState(hasCommands)
	const [picked2, setMode] = useState<'push' | 'image' | 'ci' | ''>('')
	// What the data says: a watch means a new image; else a build from Git means a push; else an image.
	const mode = picked2 || (s.group?.watchPattern ? 'image' : s.source?.active === 'git' ? 'push' : 'image')
	const suggested = suggestPattern(s.tag)
	const savedRepo = s.group?.imageRepo ?? ''
	const savedPattern = s.group?.watchPattern ?? ''
	const watching = !!savedPattern
	const repoChanged = editRepo.trim() !== savedRepo
	// The sentence is a promise only once saved, so it says so while the form differs.
	const differs = repoChanged || pattern.trim() !== savedPattern || every !== goEvery(s.group?.watchEvery)
	const problem = patternProblem(pattern)
	const tokensHref = `/${w.id}/settings/account`
	const codeHref = `${settings ?? `/${w.id}/apps/${appKey(s.projectId)}/settings?part=${encodeURIComponent(s.name)}`}&sec=code`
	const stopWatching = (
		<Button
			size="sm"
			variant="ghost"
			disabled={watch.busy || arrive.busy || !watching}
			onClick={() =>
				watch.run(async () => {
					await api(`${wsPath(w.id)}/groups/${s.groupId}/watch`, { method: 'PUT', body: { pattern: '' } })
					await done()
					setPattern('')
				}, 'Stopped watching the registry.')
			}
		>
			Stop watching
		</Button>
	)
	// Under the push and CI cards while a watch is set: watching goes on until it is stopped.
	const stillWatching = watching && (
		<div className="grid gap-2">
			<p>Registry watching is still on (Watching {savedPattern}). New images still deploy by themselves.</p>
			<div>{stopWatching}</div>
			<FormError>{watch.error}</FormError>
		</div>
	)
	const done = () => refresh(w.id, s.id, s.environmentId)
	// A part that joins an app's group reads the app's shared values; one that
	// leaves stops. A value limited to other parts by hand is only offered (#1244).
	const putGroup = async (groupId: string | null) => {
		const r = await api<GroupValues>(`${wsPath(w.id)}/services/${s.id}/group`, {
			method: 'PUT',
			body: { groupId },
		})
		await done()
		// One choice for each value: any of them may be a secret.
		for (const n of r?.could ?? [])
			toast.message(couldWords(s.name, [n]), {
				action: {
					label: `Let it read ${n}`,
					onClick: () =>
						void shareWith(w.id, s.id, [n]).then(
							() => toast.success(`${s.name} reads ${n} from its next deploy.`),
							(e) => toast.error(e instanceof Error ? e.message : 'Nothing was changed. Try again.'),
						),
				},
			})
		return r ?? {}
	}

	const setGroup = (groupId: string | null, ok: string) =>
		group.run(
			() => putGroup(groupId),
			(g) => ok + readsWords(g),
		)

	// Leaving is one click away from losing the release step, so it asks first, and its toast can undo it.
	const leave = async () => {
		const was = s.groupId
		const name = s.group?.name ?? 'the group'
		setLeaving(false)
		if (!was) return
		await group.run(
			() => putGroup(null),
			(g) => `${s.name} left ${name}. Its release step no longer runs for it.${stopsWords(g)}`,
			() => {
				void group.run(
					() => putGroup(was),
					(g) => `${s.name} is back in ${name}.${readsWords(g)}`,
				)
			},
		)
	}

	const everyWords = EVERY.find(([k]) => k === goEvery(s.group?.watchEvery))?.[1] ?? '1 minute'

	return (
		<div className="grid gap-6">
			{s.groupId ? (
				<>
					<Section
						id="set-arrive"
						title="How new versions arrive"
						note="Choose what starts a deploy of this group."
						hint="Only the image changes when a new image arrives; staged changes wait for a deploy from the dashboard."
					>
						<div role="radiogroup" aria-label="How new versions arrive" className="grid gap-2">
							<ArriveOption value="push" on={mode === 'push'} title="When I push to GitHub" pick={setMode}>
								<p>
									{s.source?.active === 'git'
										? `${s.name} is built from its repository, and a push to its branch deploys by itself. Change the branch or turn it off under `
										: `Stackstead builds from Git when ${s.name} comes from a repository, and a push to its branch deploys by itself. Choose where it comes from under `}
									<Go href={codeHref} onClick={onClose} className="text-brand">
										Code &amp; build
									</Go>
									.
								</p>
								{stillWatching}
							</ArriveOption>
							<ArriveOption
								value="image"
								on={mode === 'image'}
								title="When a new image is published"
								pick={setMode}
							>
								<Labelled
									label="Image repository"
									htmlFor="group-repo"
									help="The image the group's parts run, without a tag, for example ghcr.io/your-org/app."
								>
									<Input
										id="group-repo"
										className="h-8 font-mono text-note"
										value={editRepo}
										onChange={(e) => setEditRepo(e.target.value)}
									/>
								</Labelled>
								<Labelled
									label="Watch for"
									htmlFor="group-watch"
									help={
										<>
											A tag to follow (latest) or a version pattern such as 1.* or v2.*. A new major version
											is skipped and listed in the trigger log on the Deployments tab, as is any tag that does
											not match.
										</>
									}
								>
									<div className="flex flex-wrap items-center gap-2">
										<Input
											id="group-watch"
											className="h-8 w-40 font-mono text-note"
											placeholder={suggested || 'latest'}
											value={pattern}
											onChange={(e) => setPattern(e.target.value)}
										/>
										<span className="text-ui text-ink-3">check every</span>
										<Pick
											label="Check every"
											value={every}
											onChange={setEvery}
											options={EVERY}
											className="w-32"
										/>
									</div>
								</Labelled>
								{suggested && (
									<p className="text-note text-ink-3">
										It runs {s.tag} now.{' '}
										{pattern.trim() === suggested ? (
											<>
												{suggested} follows every {suggested.replace('.*', '')}.x release.
											</>
										) : (
											<>
												<Button size="xs" variant="outline" onClick={() => setPattern(suggested)}>
													Use {suggested}
												</Button>{' '}
												to follow every {suggested.replace('.*', '')}.x release.
											</>
										)}
									</p>
								)}
								{/* No aria-live on purpose: it changes with every keystroke, and a screen reader would read each one out. */}
								<p className="rounded-md bg-fill px-3 py-2 text-ui">
									{differs ? 'After you save: ' : ''}
									{arrivalWords(editRepo, pattern, every)}
								</p>
								{s.group?.watchPattern ? (
									<p className="text-ui" role="status">
										Watching {s.group.watchPattern}, every {everyWords.toLowerCase()}.{' '}
										{s.group.watchChecked
											? `Last checked ${clockWhen(s.group.watchChecked)}.`
											: 'Not checked yet.'}
									</p>
								) : (
									<p className="text-ui text-ink-3">Not watching the registry.</p>
								)}
								<div className="flex flex-wrap gap-2">
									<Button
										size="sm"
										disabled={
											arrive.busy ||
											watch.busy ||
											(pattern.trim() ? !editRepo.trim() : !repoChanged && !watching)
										}
										onClick={() =>
											arrive.run(
												async () => {
													if (problem) throw new Error(problem)
													let repoSaved = false
													try {
														// The repository is saved first, on its own: watching looks there.
														if (repoChanged) {
															await api(`${wsPath(w.id)}/groups/${s.groupId}`, {
																method: 'PATCH',
																body: { imageRepo: editRepo.trim() },
															})
															repoSaved = true
														}
														// Cleared, a watch that is on stops: the words say nothing deploys by itself (#2321).
														if (pattern.trim() || watching)
															await api(`${wsPath(w.id)}/groups/${s.groupId}/watch`, {
																method: 'PUT',
																body: pattern.trim() ? { pattern: pattern.trim(), every } : { pattern: '' },
															})
													} catch (e) {
														if (!repoSaved) throw e
														await done()
														throw new Error(
															`Saved the image repository, but not the watch: ${e instanceof Error ? e.message : 'try again.'}`,
														)
													}
													await done()
												},
												`Saved how new versions arrive. ${arrivalWords(editRepo, pattern, every)}`,
											)
										}
									>
										{arrive.busy && <Spinner data-icon="inline-start" />}
										Save how new versions arrive
									</Button>
									{stopWatching}
								</div>
								<FormError>{arrive.error || watch.error}</FormError>
							</ArriveOption>
							<ArriveOption value="ci" on={mode === 'ci'} title="When my CI says so" pick={setMode}>
								<p>
									Your CI asks Stackstead to deploy the tag it just pushed, with a deploy token for this
									group. The step waits for the deploy, so a deploy that fails also fails the CI run.
								</p>
								<p>
									Make the token in{' '}
									<Go href={tokensHref} onClick={onClose} className="text-brand">
										Settings, API tokens
									</Go>
									.
								</p>
								{stillWatching}
							</ArriveOption>
						</div>
					</Section>

					<Section
						id="set-deploy"
						title="Deploys together"
						hint="The services in a group deploy together, so they never run different versions."
					>
						<div className="grid gap-4">
							<p className="text-ui">{joinWords(members.map((m) => m.name))} always deploy together.</p>
							<div className="flex flex-wrap gap-1">
								{members.map((m) => (
									<Tag key={m.id}>{m.name}</Tag>
								))}
							</div>
							<Labelled
								label="Name"
								htmlFor="group-name"
								help="The group's name. Importing its Compose file again matches groups by name, so a renamed group is not the one it updates."
							>
								<Input
									id="group-name"
									data-testid="group-name"
									className="h-8 font-mono text-note"
									value={editName}
									onChange={(e) => setEditName(e.target.value)}
								/>
							</Labelled>
							<div className="flex flex-wrap gap-2">
								<Button
									size="sm"
									disabled={edit.busy || !editName.trim() || editName.trim() === (s.group?.name ?? '')}
									onClick={() =>
										edit.run(async () => {
											await api(`${wsPath(w.id)}/groups/${s.groupId}`, {
												method: 'PATCH',
												body: { name: editName.trim() },
											})
											await done()
										}, `Saved the name: the deploy group is now ${editName.trim()}.`)
									}
								>
									{edit.busy && <Spinner data-icon="inline-start" />}
									Save the name
								</Button>
								<Button size="sm" variant="ghost" disabled={group.busy} onClick={() => setLeaving(true)}>
									Leave the group
								</Button>
							</div>
							<FormError>{edit.error || group.error}</FormError>
						</div>
					</Section>

					<details id="set-commands" className="rounded-lg border border-line bg-surface p-4" open={foldOpen}>
						{/* biome-ignore lint/a11y/noStaticElementInteractions: a summary is the details element's own button */}
						<summary
							onClick={(e) => {
								// The fold follows its state, so it opens the same way everywhere.
								e.preventDefault()
								setFoldOpen(!foldOpen)
							}}
							className="flex cursor-pointer items-center justify-between gap-3 text-h2 font-semibold tracking-h2"
						>
							<span>Commands around a deploy</span>
							<span className="text-ui font-normal text-ink-3">{hasCommands ? 'Set' : 'None set'}</span>
						</summary>
						<div className="mt-3 grid gap-3">
							<p className="text-note text-ink-3">
								The release step runs once, before new copies start, while the old version keeps serving.
								Migrations must keep working with the previous version. Before runs ahead of it; After runs
								once when the deploy ends, whether it worked or not.
							</p>
							<Labelled
								label="Before the release step"
								htmlFor="group-before"
								help="Leave it empty for none."
							>
								<Input
									id="group-before"
									className="h-8 font-mono text-note"
									placeholder="for example: npm run maintenance:on"
									value={before}
									onChange={(e) => setBefore(e.target.value)}
								/>
							</Labelled>
							<Labelled
								label="Release step"
								htmlFor="group-release"
								help="Leave it empty for none. If it fails, nothing changes for visitors."
							>
								<Input
									id="group-release"
									className="h-8 font-mono text-note"
									placeholder="for example: npm run migrate"
									value={cmd}
									onChange={(e) => setCmd(e.target.value)}
								/>
							</Labelled>
							<Labelled
								label="Runs in"
								help="The part whose image runs the step: the one that holds the migrations. A ready-made image, such as nginx, cannot run it."
							>
								<Pick
									label="Runs in"
									value={releasePart}
									onChange={setReleasePart}
									options={[
										[FIRST, 'The first part built from the repository'],
										...members.map((m): [string, string] => [m.name, m.name]),
									]}
									className="w-72"
								/>
							</Labelled>
							<Labelled label="After each deploy" htmlFor="group-after" help="Leave it empty for none.">
								<Input
									id="group-after"
									className="h-8 font-mono text-note"
									placeholder="for example: npm run maintenance:off"
									value={after}
									onChange={(e) => setAfter(e.target.value)}
								/>
							</Labelled>
							<p className="text-note text-ink-3">
								For maintenance mode across copies, keep its flag in the cache or the database, not on one
								copy's disk.
							</p>
							<div>
								<Button
									size="sm"
									disabled={hooks.busy}
									onClick={() =>
										hooks.run(async () => {
											await api(`${wsPath(w.id)}/groups/${s.groupId}/release`, {
												method: 'PUT',
												body: {
													command: splitCommand(cmd),
													part: releasePart === FIRST ? '' : releasePart,
													before: splitCommand(before),
													after: splitCommand(after),
												},
											})
											await done()
										}, 'Saved the commands around a deploy.')
									}
								>
									{hooks.busy && <Spinner data-icon="inline-start" />}
									Save the commands
								</Button>
							</div>
							<FormError>{hooks.error}</FormError>
						</div>
					</details>
				</>
			) : (
				<Section
					id="set-deploy"
					title="Deploy group"
					hint="The services in a group deploy together, so they never run different versions. The release step and registry watching belong to the group."
				>
					<div className="grid gap-4">
						<p className="text-ui text-ink-3">
							Deploys on its own. A release step and registry watching need a deploy group.
						</p>
						<Labelled
							label="Group name"
							htmlFor="group-name-new"
							help="Its name, for example the app's name."
						>
							<Input
								id="group-name-new"
								className="h-8 font-mono text-note"
								value={groupName}
								onChange={(e) => setGroupName(e.target.value)}
							/>
						</Labelled>
						<Labelled
							label="Image repository of the group"
							htmlFor="group-repo-new"
							help="Without a tag, for example ghcr.io/your-org/app."
						>
							<Input
								id="group-repo-new"
								className="h-8 font-mono text-note"
								value={repo}
								onChange={(e) => setRepo(e.target.value)}
							/>
						</Labelled>
						<div>
							<Button
								size="sm"
								variant="outline"
								disabled={group.busy || !groupName.trim()}
								onClick={() =>
									group.run(async () => {
										const g = await api<{ id: string }>(
											`${wsPath(w.id)}/environments/${s.environmentId}/groups`,
											{
												method: 'POST',
												body: { name: groupName.trim(), imageRepo: repo.trim() },
											},
										)
										await api(`${wsPath(w.id)}/services/${s.id}/group`, {
											method: 'PUT',
											body: { groupId: g.id },
										})
										await done()
									}, `Made the deploy group ${groupName.trim()} with ${s.name} in it.`)
								}
							>
								{group.busy && <Spinner data-icon="inline-start" />}
								Make a group
							</Button>
						</div>
						{otherGroups.length > 0 && (
							<div className="grid gap-2">
								<span className="text-ui text-ink-3">or join a group</span>
								<div className="flex flex-wrap items-center gap-2">
									<Pick
										label="Group to join"
										value={join}
										onChange={setJoin}
										options={otherGroups.map((g) => [g.id, g.name])}
										className="w-56"
									/>
									<Button
										size="sm"
										variant="outline"
										disabled={group.busy || !join}
										onClick={() => setGroup(join, `${s.name} now deploys with its group.`)}
									>
										Join
									</Button>
								</div>
							</div>
						)}
						<FormError>{group.error}</FormError>
					</div>
				</Section>
			)}

			<Confirm
				open={leaving}
				onOpenChange={setLeaving}
				title={`Leave the group ${s.group?.name ?? ''}?`}
				desc={`${s.name} stops deploying with its group. The group's release step and before and after commands no longer run for it, and registry watching stops for it. Undo is in the notice after you leave.`}
				action="Leave the group"
				onConfirm={leave}
			/>
		</div>
	)
}
