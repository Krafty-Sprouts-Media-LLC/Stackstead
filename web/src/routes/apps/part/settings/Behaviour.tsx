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
import { Field, Rows } from '@/routes/apps/part/settings/words'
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
	const run = async (fn: () => Promise<unknown>, ok: string) => {
		setBusy(true)
		setError('')
		try {
			await fn()
			toast.success(ok)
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

/** The deploy behaviour section: deploy group, release step, registry watching. */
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
	// Start from the group's saved values, so saving never blanks them.
	const [cmd, setCmd] = useState((s.group?.releaseCommand ?? []).join(' '))
	const [before, setBefore] = useState((s.group?.beforeRelease ?? []).join(' '))
	const [after, setAfter] = useState((s.group?.afterDeploy ?? []).join(' '))
	const hooks = useCall()
	const [pattern, setPattern] = useState(s.group?.watchPattern ?? '')
	const [every, setEvery] = useState(goEvery(s.group?.watchEvery))
	const done = () => refresh(w.id, s.id, s.environmentId)

	const setGroup = (groupId: string | null, ok: string) =>
		group.run(async () => {
			await api(`${wsPath(w.id)}/services/${s.id}/group`, { method: 'PUT', body: { groupId } })
			await done()
		}, ok)

	return (
		<Section
			id="set-deploy"
			title="Deploy behaviour"
			hint="The release step and registry watching belong to the deploy group: the services in it deploy together, so they never run different versions."
		>
			<Rows>
				<Field
					label="Deploy group"
					help="Deploys always cover the whole group. Put an app and the workers that run its image in one group."
				>
					{s.groupId ? (
						<div className="space-y-2">
							<div className="flex flex-wrap gap-1">
								{members.map((m) => (
									<Tag key={m.id}>{m.name}</Tag>
								))}
							</div>
							<Button
								size="sm"
								variant="outline"
								disabled={group.busy}
								onClick={() => setGroup(null, `${s.name} now deploys on its own.`)}
							>
								Leave the group
							</Button>
						</div>
					) : (
						<div className="space-y-2">
							<p className="text-ui text-ink-3">
								Deploys on its own. A release step and registry watching need a deploy group.
							</p>
							<div className="flex flex-wrap items-center gap-2">
								<Input
									aria-label="Group name"
									className="h-8 w-40 font-mono text-note"
									value={groupName}
									onChange={(e) => setGroupName(e.target.value)}
								/>
								<Input
									aria-label="Image repository of the group"
									className="h-8 w-72 font-mono text-note"
									value={repo}
									onChange={(e) => setRepo(e.target.value)}
								/>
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
								<div className="flex flex-wrap items-center gap-2">
									<span className="text-ui text-ink-3">or join the group of</span>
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
							)}
						</div>
					)}
					<FormError>{group.error}</FormError>
				</Field>

				{s.groupId && (
					<>
						<Field
							label="Release step"
							htmlFor="set-release"
							help="Runs once, before new copies start, while the old version keeps serving. Migrations must keep working with the previous version."
						>
							<div className="flex flex-wrap gap-2">
								<Input
									id="set-release"
									className="h-8 w-80 font-mono text-note"
									placeholder="php artisan migrate --force"
									value={cmd}
									onChange={(e) => setCmd(e.target.value)}
								/>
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
							<p className="mt-1 text-note text-ink-3">
								Leave it empty for none. If it fails, nothing changes for visitors.
							</p>
							<FormError>{release.error}</FormError>
						</Field>
						<Field
							label="Before and after"
							htmlFor="set-before"
							help="Before runs once ahead of the release step; After runs once when the deploy ends, whether it worked or not, so maintenance mode always ends. Both run in a copy of the new version."
						>
							<div className="grid gap-2">
								<Input
									id="set-before"
									aria-label="Before the release step"
									className="h-8 w-80 font-mono text-note"
									placeholder="php artisan down"
									value={before}
									onChange={(e) => setBefore(e.target.value)}
								/>
								<Input
									aria-label="After each deploy"
									className="h-8 w-80 font-mono text-note"
									placeholder="php artisan up"
									value={after}
									onChange={(e) => setAfter(e.target.value)}
								/>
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
							</div>
							<p className="mt-1 text-note text-ink-3">
								For maintenance mode across copies, keep its flag in the cache or database (Laravel:
								MAINTENANCE_MODE_DRIVER=cache).
							</p>
							<FormError>{hooks.error}</FormError>
						</Field>
						<Field
							label="Registry watching"
							htmlFor="set-watch"
							help="Stackstead checks the registry and deploys a new image by itself. Only the image changes; staged changes wait for a deploy from the dashboard."
						>
							<div className="flex flex-wrap items-center gap-2">
								<Input
									id="set-watch"
									className="h-8 w-40 font-mono text-note"
									placeholder="v2.*"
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
									disabled={watch.busy}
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
							<p className="mt-1 text-note text-ink-3">
								Follow a tag (latest) or a version pattern (v* or v2.*). Tags that do not match are ignored
								and listed in the trigger log on the Deployments tab.
							</p>
							<FormError>{watch.error}</FormError>
						</Field>
					</>
				)}
			</Rows>
		</Section>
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
