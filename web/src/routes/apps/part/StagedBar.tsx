// The staged-changes bar for an environment, or one service of it (demo v4
// staged.tsx): settings and variables changed in the dashboard wait here
// until a deploy from the dashboard takes them live. Review lists each change
// before and after (secret values never, only whether they are set), with
// Discard per row; Discard all and Deploy sit on the bar. Hidden for viewers.
import { useQuery } from '@tanstack/react-query'
import { ChevronDownIcon, LayersIcon, RocketIcon, Undo2Icon } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'
import { projectsQuery, type StagedChange, stagedQuery, workspaceDeploymentsQuery } from '@/api/apps'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { Go } from '@/components/link'
import { Tag } from '@/components/tag'
import { Button } from '@/components/ui/button'
import {
	Sheet,
	SheetContent,
	SheetDescription,
	SheetFooter,
	SheetHeader,
	SheetTitle,
} from '@/components/ui/sheet'
import { Spinner } from '@/components/ui/spinner'
import { partHref } from '@/routes/apps/PartChoice'
import { DeployDialog } from '@/routes/apps/part/DeployDialog'
import { type DeployUnit, unitsOf, useRefreshService, wsPath } from '@/routes/services/queries'
import { atLeast, useCurrentWorkspace } from '@/workspace'

// Folding the bar into a chip lasts while the same changes wait (this tab
// only): a new change opens the bar again by itself.
const foldKey = (envId: string, serviceId?: string) => `stackstead:staged-folded:${envId}:${serviceId ?? ''}`
// Without session storage (private windows, blocked storage), a fold lasts
// until the page reloads.
const foldMemory = new Map<string, string>()
function readFold(key: string): string {
	try {
		return sessionStorage.getItem(key) ?? ''
	} catch {
		return foldMemory.get(key) ?? ''
	}
}
function writeFold(key: string, sig: string) {
	try {
		if (sig) sessionStorage.setItem(key, sig)
		else sessionStorage.removeItem(key)
	} catch {
		if (sig) foldMemory.set(key, sig)
		else foldMemory.delete(key)
	}
}

// On the dark bar: the outline and ghost buttons' own colours are for a light page (#554).
const ON_DARK = 'border-bg/30 bg-transparent text-bg hover:bg-bg/10 hover:text-bg'

const HINT =
	'Deploys from CI or registry watching change only the image; staged changes wait for a deploy from here.'

/** One staged change in words: what it is, before and after. Secrets: set / changed only. */
export function describeChange(c: StagedChange): { kind: string; before: string; after: string } {
	if (c.kind === 'service') return { kind: 'Service', before: 'not there', after: 'added' }
	if (c.kind === 'waiting') return { kind: 'Values', before: 'as deployed', after: 'changed since' }
	if (c.kind === 'variable') {
		if (c.secret)
			return {
				kind: 'Secret',
				before: c.change === 'added' ? 'not set' : 'set',
				after: c.change === 'deleted' ? 'removed' : c.change === 'added' ? 'set' : 'set, changed',
			}
		return {
			kind: 'Variable',
			before: c.change === 'added' ? 'not set' : (c.before ?? '(empty)'),
			after: c.change === 'deleted' ? 'removed' : (c.after ?? '(empty)'),
		}
	}
	const show = (v: string | undefined, gone: boolean) =>
		gone ? '(not set)' : v === '' || v == null ? '(empty)' : v
	return {
		kind: c.kind === 'image' ? 'Image' : 'Setting',
		before: show(c.before, c.change === 'added'),
		after: show(c.after, c.change === 'deleted'),
	}
}

/** Changes waiting for a deploy, with Review, Discard and Deploy. */
export function StagedBar({ envId, serviceId }: { envId: string; serviceId?: string }) {
	const w = useCurrentWorkspace()
	const can = atLeast(w.role, 'developer')
	const staged = useQuery({ ...stagedQuery(w.id, envId), enabled: can })
	const projects = useQuery({ ...projectsQuery(w.id), enabled: can })
	const deps = useQuery({ ...workspaceDeploymentsQuery(w.id, 'limit=50'), enabled: can })
	const refresh = useRefreshService()
	const [review, setReview] = useState(false)
	const [deploy, setDeploy] = useState(false)
	const [busy, setBusy] = useState<string | null>(null)
	const [error, setError] = useState('')
	const key = foldKey(envId, serviceId)
	// Read on every render, so the right fold follows when the bar switches app.
	const [, setFoldTick] = useState(0)
	if (!can || !staged.data) return null
	const rows = serviceId ? staged.data.filter((c) => c.serviceId === serviceId) : staged.data
	if (rows.length === 0) return null

	const project = projects.data?.find((p) => p.environments.some((e) => e.id === envId))
	const env = project?.environments.find((e) => e.id === envId)
	const n = rows.length
	const count = `${n} change${n === 1 ? '' : 's'} not deployed yet`
	const sig = rows
		.map((r) => r.id)
		.sort()
		.join()
	const isFolded = readFold(key) === sig
	const fold = (on: boolean) => {
		const v = on ? sig : ''
		writeFold(key, v)
		setFoldTick((t) => t + 1)
	}
	const touched = new Set(rows.map((r) => r.serviceId))
	// A change to a shared variable reaches every app part of the environment.
	// A database is deployed (and so restarted) only for a change of its own:
	// not for a shared variable, and not for a value that only changed since
	// its last deploy (#908).
	const targets = (env?.services ?? []).filter((s) =>
		s.kind === 'database'
			? rows.some((r) => r.serviceId === s.id && r.kind !== 'waiting')
			: touched.has(null) || touched.has(s.id),
	)
	const units: DeployUnit[] = unitsOf(targets, env?.services ?? targets)
	// Never two deploys of the same parts at once: the server refuses, and the
	// button waits (#908).
	const targetIds = new Set(targets.map((t) => t.id))
	const running = (deps.data ?? []).some(
		(d) =>
			['queued', 'running', 'waiting'].includes(d.status) &&
			d.environmentId === envId &&
			d.serviceIds.some((id) => targetIds.has(id)),
	)
	// New services are deleted instead; values that changed since a deploy
	// (a shared variable another deploy made live, a new address) cannot be
	// taken back here, only brought in by the service's next deploy.
	const discardable = rows.filter((r) => r.kind !== 'service' && r.kind !== 'waiting')

	const discard = async (ids: string[] | null, what: string) => {
		setBusy(ids ? ids.join() : 'all')
		setError('')
		try {
			await api(`${wsPath(w.id)}/environments/${envId}/staged/discard`, {
				method: 'POST',
				body: ids ? { ids } : {},
			})
			toast(what)
			await refresh(w.id, serviceId, envId)
		} catch (e) {
			setError(e instanceof Error ? e.message : 'Nothing was discarded. Try again.')
		} finally {
			setBusy(null)
		}
	}
	const discardAll = () =>
		discard(
			serviceId ? discardable.map((r) => r.id) : null,
			'Discarded. Settings are back to what is running.',
		)

	const groups = new Map<string, StagedChange[]>()
	for (const r of rows) {
		const k = r.serviceId ?? ''
		groups.set(k, [...(groups.get(k) ?? []), r])
	}

	return (
		<>
			{/* v6's floating bar (app.css .pending): dark, over the page, until it is deployed or discarded.
			    It folds into a chip on request (#712). */}
			{isFolded ? (
				<button
					type="button"
					onClick={() => fold(false)}
					aria-label={`${count}: show`}
					className="fixed bottom-4.5 left-1/2 z-40 flex -translate-x-1/2 items-center gap-1.5 rounded-full bg-ink px-3 py-1.5 text-note text-bg shadow-pop"
				>
					<LayersIcon className="size-3.5 shrink-0" aria-hidden />
					{n} not deployed
				</button>
			) : (
				<div
					role="status"
					className="fixed inset-x-3 bottom-4.5 z-40 mx-auto flex w-fit max-w-190 flex-col gap-0.5 rounded-2xl bg-ink px-4 py-2.5 text-bg shadow-pop"
				>
					<div className="flex flex-wrap items-center gap-3 text-ui">
						<LayersIcon className="size-4 shrink-0" aria-hidden />
						<span className="min-w-0 flex-1">
							<b>{count}</b>
							{!serviceId && project && env && (
								<>
									{' '}
									in {project.name}, {env.name}
								</>
							)}
							. <span className="opacity-70">Nothing changes on the server until you deploy them.</span>
						</span>
						<div className="flex flex-wrap gap-1.5">
							{discardable.length > 0 && (
								<Button size="sm" variant="ghost" className={ON_DARK} disabled={!!busy} onClick={discardAll}>
									{busy === 'all' || (serviceId && busy === discardable.map((r) => r.id).join()) ? (
										<Spinner data-icon="inline-start" />
									) : null}
									Discard all
								</Button>
							)}
							<Button size="sm" variant="outline" className={ON_DARK} onClick={() => setReview(true)}>
								Review
							</Button>
							<Button size="sm" disabled={units.length === 0 || running} onClick={() => setDeploy(true)}>
								<RocketIcon data-icon="inline-start" />
								{running ? 'Deploying' : 'Deploy'}
							</Button>
							<Button
								size="icon-sm"
								variant="ghost"
								className={ON_DARK}
								aria-label="Tuck away"
								title="Tuck away until a new change"
								onClick={() => fold(true)}
							>
								<ChevronDownIcon />
							</Button>
						</div>
					</div>
					<p className="pl-7 text-note opacity-70">
						{running
							? 'A deploy is running. Deploy again when it ends; two at once would restart what is starting.'
							: HINT}
					</p>
					{!review && <FormError>{error}</FormError>}
				</div>
			)}

			<Sheet open={review} onOpenChange={setReview}>
				<SheetContent side="right" className="w-full sm:max-w-lg">
					<SheetHeader>
						<SheetTitle>{count}</SheetTitle>
						<SheetDescription>
							What is running now, and what it becomes after the deploy. Secret values are never shown, only
							whether they are set.
						</SheetDescription>
					</SheetHeader>
					<div className="min-h-0 flex-1 overflow-y-auto px-4">
						{[...groups.entries()].map(([sid, list]) => (
							<section key={sid || 'shared'} className="mb-4">
								<h3 className="mb-1.5 text-ui font-semibold">
									{sid ? (
										<Go href={partHref(projects.data, w.id, sid) ?? `/${w.id}/apps`}>
											{list[0].serviceName ?? 'Service'}
										</Go>
									) : (
										'Shared variables'
									)}{' '}
									{env && <Tag>{env.name}</Tag>}
								</h3>
								<ul className="divide-y divide-line rounded-lg border">
									{list.map((r) => {
										const d = describeChange(r)
										return (
											<li key={r.id} className="flex items-start gap-3 px-3 py-2.5">
												<div className="min-w-0 flex-1">
													<p className="text-ui">
														<span className="text-ink-3">{d.kind}</span>{' '}
														<span className="font-mono text-note">{r.target}</span>
													</p>
													<p className="mt-0.5 text-note break-words">
														{r.kind === 'service' ? (
															<span>
																{r.tried
																	? 'Its first deploy failed, so nothing runs yet. Fix what the deploy log says, then deploy again.'
																	: 'Added. Nothing runs until its first deploy. To drop it, delete the service.'}
															</span>
														) : r.kind === 'waiting' ? (
															<span>
																Changed since this service was deployed, for example by another service's
																deploy or a new address. It keeps running with the values it was deployed with
																until its next deploy.
															</span>
														) : (
															<>
																<span className="font-mono text-ink-3">{d.before}</span>{' '}
																<span aria-hidden>→</span>
																<span className="sr-only">becomes</span>{' '}
																<span className="font-mono">{d.after}</span>
															</>
														)}
													</p>
												</div>
												{r.kind !== 'service' && r.kind !== 'waiting' && (
													<Button
														size="xs"
														variant="ghost"
														disabled={!!busy}
														aria-label={`Discard ${r.target}`}
														onClick={() =>
															discard(
																[r.id],
																`Discarded the change to ${r.target}. It is back to what is running.`,
															)
														}
													>
														{busy === r.id ? (
															<Spinner data-icon="inline-start" />
														) : (
															<Undo2Icon data-icon="inline-start" />
														)}
														Discard
													</Button>
												)}
											</li>
										)
									})}
								</ul>
							</section>
						))}
						<p className="text-note text-ink-3">{HINT}</p>
						<FormError>{error}</FormError>
					</div>
					<SheetFooter className="flex-row justify-end">
						{discardable.length > 0 && (
							<Button variant="ghost" disabled={!!busy} onClick={discardAll}>
								Discard all
							</Button>
						)}
						<Button
							disabled={units.length === 0 || running}
							onClick={() => {
								setReview(false)
								setDeploy(true)
							}}
						>
							<RocketIcon data-icon="inline-start" />
							{running ? 'Deploying' : 'Deploy'}
						</Button>
					</SheetFooter>
				</SheetContent>
			</Sheet>

			<DeployDialog open={deploy} onOpenChange={setDeploy} units={units} staged={rows} />
		</>
	)
}
