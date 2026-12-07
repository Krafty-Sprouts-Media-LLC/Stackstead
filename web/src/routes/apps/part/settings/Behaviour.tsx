// Deploy behaviour of a service (demo v4 service-settings DeployGroup). The
// release step and registry watching belong to the deploy group: the services
// in it always deploy together.
import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { toast } from 'sonner'
import { projectsQuery, type Service } from '@/api/apps'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { Confirm, Pick } from '@/components/confirm'
import { Section } from '@/components/section'
import { Tag } from '@/components/tag'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Spinner } from '@/components/ui/spinner'
import { clockWhen } from '@/lib/format'
import { couldWords, type GroupValues, readsWords, shareWith, stopsWords } from '@/routes/apps/app-values'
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

/** The release step's part when none is chosen: the first part built from the repository. */
const FIRST = '-'

const EVERY: [string, string][] = [
	['1m', '1 minute'],
	['5m', '5 minutes'],
	['15m', '15 minutes'],
	['30m', '30 minutes'],
	['1h', '1 hour'],
]

/** The deploy group panel (#891), one column so nothing is cut off: the group's name, image repository and parts; its release step and before and after commands; registry watching. */
export function DeployBehaviour({ s }: { s: Service }) {
	const w = useCurrentWorkspace()
	const projects = useQuery(projectsQuery(w.id))
	const refresh = useRefreshService()
	const env = projects.data?.flatMap((p) => p.environments).find((e) => e.id === s.environmentId)
	const peers = env?.services ?? []
	const members = s.groupId ? peers.filter((x) => x.groupId === s.groupId) : []
	// The environment's other groups, by their own names (#115), parts or not.
	const otherGroups = (env?.groups ?? []).filter((g) => g.id !== s.groupId)
	const group = useCall()
	const release = useCall()
	const watch = useCall()
	const [groupName, setGroupName] = useState(s.name)
	const [repo, setRepo] = useState(s.image)
	const [picked, setJoin] = useState('')
	// The first other group until one is picked: the groups may load after the panel.
	const join = picked || (otherGroups[0]?.id ?? '')
	const [leaving, setLeaving] = useState(false)
	// Start from the group's saved values, so saving never blanks them.
	const [cmd, setCmd] = useState(joinCommand(s.group?.releaseCommand ?? []))
	const [before, setBefore] = useState((s.group?.beforeRelease ?? []).join(' '))
	const [after, setAfter] = useState((s.group?.afterDeploy ?? []).join(' '))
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
			<Section
				id="set-deploy"
				title="Deploy group"
				hint="The services in a group deploy together, so they never run different versions. The release step and registry watching belong to the group."
			>
				{s.groupId ? (
					<div className="grid gap-4">
						<Labelled
							label="Name"
							htmlFor="group-name"
							help="The group's name. Its parts are listed below. Importing its Compose file again matches groups by name, so a renamed group is not the one it updates."
						>
							<Input
								id="group-name"
								data-testid="group-name"
								className="h-8 font-mono text-note"
								value={editName}
								onChange={(e) => setEditName(e.target.value)}
							/>
						</Labelled>
						<Labelled
							label="Image repository"
							htmlFor="group-repo"
							help="The image the group's parts run, without a tag, for example ghcr.io/your-org/app. Registry watching looks here."
						>
							<Input
								id="group-repo"
								className="h-8 font-mono text-note"
								value={editRepo}
								onChange={(e) => setEditRepo(e.target.value)}
							/>
						</Labelled>
						<div className="grid gap-2">
							<div>
								<Button
									size="sm"
									variant="outline"
									disabled={
										edit.busy ||
										!editName.trim() ||
										(editName.trim() === (s.group?.name ?? '') &&
											editRepo.trim() === (s.group?.imageRepo ?? ''))
									}
									onClick={() =>
										edit.run(async () => {
											await api(`${wsPath(w.id)}/groups/${s.groupId}`, {
												method: 'PATCH',
												body: { name: editName.trim(), imageRepo: editRepo.trim() },
											})
											await done()
										}, `Saved the deploy group ${editName.trim()}.`)
									}
								>
									{edit.busy && <Spinner data-icon="inline-start" />}
									Save name and repository
								</Button>
							</div>
							<FormError>{edit.error}</FormError>
						</div>
						<Labelled label="Parts" help="Deploys always cover all of them.">
							<div className="flex flex-wrap gap-1">
								{members.map((m) => (
									<Tag key={m.id}>{m.name}</Tag>
								))}
							</div>
						</Labelled>
						<div className="grid gap-2">
							<div>
								<Button size="sm" variant="outline" disabled={group.busy} onClick={() => setLeaving(true)}>
									Leave the group
								</Button>
							</div>
							<FormError>{group.error}</FormError>
						</div>
					</div>
				) : (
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
				)}
			</Section>

			{s.groupId && (
				<>
					<Section
						id="set-release-step"
						title="Release step"
						hint="Runs once, before new copies start, while the old version keeps serving. Migrations must keep working with the previous version."
					>
						<div className="grid gap-3">
							<Labelled
								label="Command"
								htmlFor="set-release"
								help="Leave it empty for none. If it fails, nothing changes for visitors."
							>
								<Input
									id="set-release"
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
							<div>
								<Button
									size="sm"
									variant="outline"
									disabled={release.busy}
									onClick={() =>
										release.run(
											() =>
												api(`${wsPath(w.id)}/groups/${s.groupId}/release`, {
													method: 'PUT',
													body: {
														command: splitCommand(cmd),
														part: releasePart === FIRST ? '' : releasePart,
													},
												}),
											cmd.trim() ? `The release step is now: ${cmd.trim()}` : 'Removed the release step.',
										)
									}
								>
									{release.busy && <Spinner data-icon="inline-start" />}
									{cmd.trim() ? 'Set release step' : 'Remove release step'}
								</Button>
							</div>
							<FormError>{release.error}</FormError>
						</div>
					</Section>

					<Section
						id="set-before-after"
						title="Before and after"
						hint="Before runs once ahead of the release step; After runs once when the deploy ends, whether it worked or not. Both run in a copy of the new version."
					>
						<div className="grid gap-3">
							<Labelled label="Before the release step" htmlFor="set-before" help="Leave it empty for none.">
								<Input
									id="set-before"
									className="h-8 font-mono text-note"
									placeholder="for example: npm run maintenance:on"
									value={before}
									onChange={(e) => setBefore(e.target.value)}
								/>
							</Labelled>
							<Labelled label="After each deploy" htmlFor="set-after" help="Leave it empty for none.">
								<Input
									id="set-after"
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
									variant="outline"
									disabled={hooks.busy}
									onClick={() =>
										hooks.run(
											() =>
												api(`${wsPath(w.id)}/groups/${s.groupId}/release`, {
													method: 'PUT',
													body: {
														command: splitCommand(cmd),
														before: splitCommand(before),
														after: splitCommand(after),
													},
												}),
											'Saved the commands before and after each deploy.',
										)
									}
								>
									{hooks.busy && <Spinner data-icon="inline-start" />}
									Save before and after
								</Button>
							</div>
							<FormError>{hooks.error}</FormError>
						</div>
					</Section>

					<Section
						id="set-watch-registry"
						title="Registry watching"
						hint="Stackstead checks the registry and deploys a new image by itself. Only the image changes; staged changes wait for a deploy from the dashboard."
					>
						<div className="grid gap-3">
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
							<Labelled
								label="Watch for"
								htmlFor="set-watch"
								help="A tag to follow (latest) or a version pattern (v* or v2.*). Tags that do not match are ignored and listed in the trigger log on the Deployments tab."
							>
								<div className="flex flex-wrap items-center gap-2">
									<Input
										id="set-watch"
										className="h-8 w-40 font-mono text-note"
										placeholder="latest, or v2.*"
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
							<div className="flex flex-wrap gap-2">
								<Button
									size="sm"
									variant="outline"
									disabled={watch.busy || !pattern.trim()}
									onClick={() =>
										watch.run(
											() =>
												api(`${wsPath(w.id)}/groups/${s.groupId}/watch`, {
													method: 'PUT',
													body: { pattern: pattern.trim(), every },
												}),
											`Watching for ${pattern.trim()}. New images deploy by themselves.`,
										)
									}
								>
									Watch
								</Button>
								<Button
									size="sm"
									variant="ghost"
									disabled={watch.busy || !s.group?.watchPattern}
									onClick={() =>
										watch.run(
											() =>
												api(`${wsPath(w.id)}/groups/${s.groupId}/watch`, {
													method: 'PUT',
													body: { pattern: '' },
												}),
											'Stopped watching the registry.',
										)
									}
								>
									Stop watching
								</Button>
							</div>
							<FormError>{watch.error}</FormError>
						</div>
					</Section>
				</>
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
