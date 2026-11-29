// Deploy behaviour and the danger zone of a service (demo v4 service-settings
// DeployGroup and DangerZone). The release step and registry watching belong
// to the deploy group: the services in it always deploy together. Rename
// and delete are for owners and admins.
import { useQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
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
import { Field, Labelled, Rows } from '@/routes/apps/part/settings/words'
import { useRefreshService, wsPath } from '@/routes/services/queries'
import { atLeast, useCurrentWorkspace } from '@/workspace'

/** Splits a command line into words, keeping quoted parts together. */
export function splitCommand(line: string): string[] {
	const out: string[] = []
	for (const m of line.matchAll(/"([^"]*)"|'([^']*)'|(\S+)/g)) out.push(m[1] ?? m[2] ?? m[3])
	return out
}

/** Runs an API call with a busy flag, an error message and a toast. */
function useCall() {
	const [busy, setBusy] = useState(false)
	const [error, setError] = useState('')
	const run = async (fn: () => Promise<unknown>, ok: string, undo?: () => void) => {
		setBusy(true)
		setError('')
		try {
			await fn()
			toast.success(ok, undo ? { action: { label: 'Undo', onClick: undo } } : undefined)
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
	const otherGroups = [
		...new Set(peers.filter((x) => x.groupId && x.groupId !== s.groupId).map((x) => x.groupId as string)),
	]
	const group = useCall()
	const release = useCall()
	const watch = useCall()
	const [groupName, setGroupName] = useState(s.name)
	const [repo, setRepo] = useState(s.image)
	const [join, setJoin] = useState(otherGroups[0] ?? '')
	const [leaving, setLeaving] = useState(false)
	// Start from the group's saved values, so saving never blanks them.
	const [cmd, setCmd] = useState((s.group?.releaseCommand ?? []).join(' '))
	const [before, setBefore] = useState((s.group?.beforeRelease ?? []).join(' '))
	const [after, setAfter] = useState((s.group?.afterDeploy ?? []).join(' '))
	const hooks = useCall()
	const [pattern, setPattern] = useState(s.group?.watchPattern ?? '')
	const [every, setEvery] = useState(goEvery(s.group?.watchEvery))
	const done = () => refresh(w.id, s.id, s.environmentId)
	const putGroup = (groupId: string | null) =>
		api(`${wsPath(w.id)}/services/${s.id}/group`, { method: 'PUT', body: { groupId } }).then(done)

	const setGroup = (groupId: string | null, ok: string) => group.run(() => putGroup(groupId), ok)

	// Leaving is one click away from losing the release step, so it asks first, and its toast can undo it.
	const leave = async () => {
		const was = s.groupId
		const name = s.group?.name ?? 'the group'
		setLeaving(false)
		if (!was) return
		await group.run(
			() => putGroup(null),
			`${s.name} left ${name}. Its release step no longer runs for it.`,
			() => {
				void group.run(() => putGroup(was), `${s.name} is back in ${name}.`)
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
						<Labelled label="Name" help="The group's name. Its parts are listed below.">
							<p className="text-ui font-medium" data-testid="group-name">
								{s.group?.name ?? ''}
							</p>
						</Labelled>
						<Labelled
							label="Image repository"
							help="The image the group's parts run, without a tag. Registry watching looks here."
						>
							{s.group?.imageRepo ? (
								<p className="break-all font-mono text-note">{s.group.imageRepo}</p>
							) : (
								<p className="text-ui text-ink-3">Not set yet. It is set when the group is made.</p>
							)}
						</Labelled>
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
								<span className="text-ui text-ink-3">or join the group of</span>
								<div className="flex flex-wrap items-center gap-2">
									<Pick
										label="Group to join"
										value={join}
										onChange={setJoin}
										options={otherGroups.map((g) => [
											g,
											peers
												.filter((x) => x.groupId === g)
												.map((x) => x.name)
												.join(', '),
										])}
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
													body: { command: splitCommand(cmd) },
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
									Watching {s.group.watchPattern}, every {everyWords.toLowerCase()}.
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

/** Rename and delete, for owners and admins. */
export function DangerZone({ s }: { s: Service }) {
	const w = useCurrentWorkspace()
	const navigate = useNavigate()
	const refresh = useRefreshService()
	const admin = atLeast(w.role, 'admin')
	const [name, setName] = useState(s.name)
	const [deleting, setDeleting] = useState(false)
	const rename = useCall()
	return (
		<Section id="set-danger" title="Danger zone" className="ring-destructive/30">
			{admin ? (
				<Rows>
					<Field
						label="Name"
						htmlFor="set-name"
						help="Other services reach it by this name on the environment's private network, after its next deploy."
					>
						<div className="flex flex-wrap gap-2">
							<Input
								id="set-name"
								className="h-8 w-60 font-mono text-note"
								value={name}
								onChange={(e) => setName(e.target.value.toLowerCase().replace(/\s+/g, '-'))}
							/>
							<Button
								size="sm"
								variant="outline"
								disabled={rename.busy || !name.trim() || name === s.name}
								onClick={() =>
									rename.run(async () => {
										await api(`${wsPath(w.id)}/services/${s.id}`, {
											method: 'PATCH',
											body: { name: name.trim() },
										})
										await refresh(w.id, s.id, s.environmentId)
									}, `Renamed ${s.name} to ${name.trim()}.`)
								}
							>
								Rename
							</Button>
						</div>
						<FormError>{rename.error}</FormError>
					</Field>
					<Field label={`Delete ${s.name}`} help="Its copies stop on the server. Its volumes are kept.">
						<Button size="sm" variant="destructive" onClick={() => setDeleting(true)}>
							Delete service
						</Button>
					</Field>
				</Rows>
			) : (
				<p className="text-ui text-ink-3">Only owners and admins rename or delete services.</p>
			)}
			<Confirm
				open={deleting}
				onOpenChange={setDeleting}
				title={`Delete ${s.name}?`}
				desc="Its copies stop on the server and its addresses stop answering. Its volumes are kept, and Activity keeps the record of what happened."
				typed={s.name}
				action={`Delete ${s.name}`}
				onConfirm={async () => {
					await api(`${wsPath(w.id)}/services/${s.id}`, { method: 'DELETE' })
					toast.success(`Deleted ${s.name}. Its volumes are kept.`)
					await refresh(w.id)
					navigate({ to: '/$ws/apps/$id', params: { ws: w.id, id: s.projectId } })
				}}
			/>
		</Section>
	)
}
