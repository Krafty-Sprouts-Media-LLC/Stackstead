// Deploy from the dashboard (demo v4 deploy-dialog.tsx): choose the current
// tag or another one, see the staged changes it takes live, and the
// pre-deploy checks in the what / does it matter / what to do form before
// confirming. A blocking problem stops the deploy; a warning does not.
// Also Rollback and Promote, which change only the image.
import { useQueries } from '@tanstack/react-query'
import { RocketIcon } from 'lucide-react'
import { useEffect, useState } from 'react'
import { toast } from 'sonner'
import type { Environment, StagedChange } from '@/api/apps'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { Confirm, Pick } from '@/components/confirm'
import { Button } from '@/components/ui/button'
import {
	Dialog,
	DialogContent,
	DialogDescription,
	DialogFooter,
	DialogHeader,
	DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import { Spinner } from '@/components/ui/spinner'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import { when } from '@/lib/format'
import { versionLabel } from '@/lib/version'
import { ToneWord } from '@/routes/apps/part/tone'
import {
	type Deployment,
	type DeployUnit,
	deployCheckQuery,
	type Problem,
	useRefreshService,
	wsPath,
} from '@/routes/services/queries'
import { useCurrentWorkspace } from '@/workspace'

/** The pre-deploy problems, blocking ones first: what, does it matter, what to do. */
export function ProblemRows({ problems }: { problems: Problem[] }) {
	if (problems.length === 0)
		return (
			<p className="text-ui">
				<ToneWord tone="ok">All checks passed</ToneWord>{' '}
				<span className="text-ink-3">Required variables are set and nothing stops the deploy.</span>
			</p>
		)
	const sorted = [...problems].sort((a, b) => Number(!!a.warning) - Number(!!b.warning))
	return (
		<ul className="space-y-2">
			{sorted.map((p) => (
				<li key={p.what} className="rounded-lg border px-3 py-2.5 text-ui">
					<div className="flex flex-wrap items-center justify-between gap-2">
						<span className="font-medium">{p.what}</span>
						{p.warning ? (
							<ToneWord tone="warn">Warning</ToneWord>
						) : (
							<ToneWord tone="err">Blocks the deploy</ToneWord>
						)}
					</div>
					<p className="mt-1 text-ink-3">{p.matters}</p>
					<p className="mt-1">
						<span className="font-medium">What to do:</span> {p.todo}
					</p>
				</li>
			))}
		</ul>
	)
}

/** A value that settles 400 ms after the last change, so typing a tag checks once. */
function useSettled<T>(value: T): T {
	const [v, setV] = useState(value)
	useEffect(() => {
		const t = setTimeout(() => setV(value), 400)
		return () => clearTimeout(t)
	}, [value])
	return v
}

/** Changes in words for the deploy dialog: "replicas, STRIPE_SECRET_KEY". */
const changeNames = (rows: StagedChange[]) =>
	rows.map((r) => (r.kind === 'service' ? `${r.serviceName ?? r.target} (added)` : r.target)).join(', ')

/**
 * Deploys one or more services (or their deploy groups) from the dashboard,
 * with their staged changes. onDeployed gets the new deployment ids.
 */
export function DeployDialog({
	open,
	onOpenChange,
	units,
	staged = [],
	tagFirst = false,
	currentTag,
	onDeployed,
}: {
	open: boolean
	onOpenChange: (o: boolean) => void
	units: DeployUnit[]
	staged?: StagedChange[]
	tagFirst?: boolean
	/** The tag one service runs now, shown for "the current tag again". */
	currentTag?: string
	onDeployed?: (ids: string[]) => void
}) {
	const w = useCurrentWorkspace()
	const refresh = useRefreshService()
	const [what, setWhat] = useState<'current' | 'tag'>(tagFirst ? 'tag' : 'current')
	const [tag, setTag] = useState('')
	const [busy, setBusy] = useState(false)
	const [error, setError] = useState('')
	const one = units.length === 1 ? units[0] : undefined
	const useTag = !!one && what === 'tag'
	const checkTag = useSettled(useTag ? tag.trim() : '')
	const checks = useQueries({
		queries: units.map((u) => ({ ...deployCheckQuery(w.id, u, checkTag), enabled: open })),
	})
	const loading = checks.some((c) => c.isPending)
	const failed = checks.find((c) => c.isError)
	// Databases linked to these parts that were added and never deployed: the
	// deploy starts them first and waits for them (#902).
	const also = [...new Set(checks.flatMap((c) => c.data?.also ?? []))]
	const problems = checks.flatMap((c, i) =>
		(c.data?.problems ?? []).map((p) =>
			units.length > 1 ? { ...p, what: `${units[i].name}: ${p.what}` } : p,
		),
	)
	const blocked = problems.some((p) => !p.warning)
	// Every service here is being added: nothing runs yet, so nothing is
	// interrupted. A deploy group counts by its parts (#130).
	const partIds = units.flatMap((u) => u.serviceIds ?? [u.id])
	const first =
		partIds.length > 0 &&
		partIds.every((id) =>
			staged.some((c) => c.kind === 'service' && c.change === 'added' && c.serviceId === id),
		)
	const count = partIds.length

	useEffect(() => {
		if (open) {
			setWhat(tagFirst ? 'tag' : 'current')
			setTag('')
			setError('')
		}
	}, [open, tagFirst])

	const deploy = async () => {
		setBusy(true)
		setError('')
		const ids: string[] = []
		try {
			for (const u of units) {
				const r = await api<{ deploymentId: string }>(`${wsPath(w.id)}/${u.kind}/${u.id}/deploy`, {
					method: 'POST',
					body: useTag ? { tag: tag.trim() } : {},
				})
				ids.push(r.deploymentId)
			}
			toast.success(
				units.length === 1
					? `Deploying ${units[0].name}.${first ? '' : ' If anything fails, the version running now keeps serving.'}`
					: `Deploying ${count} services.`,
			)
			onOpenChange(false)
			onDeployed?.(ids)
		} catch (e) {
			setError(e instanceof Error ? e.message : 'The deploy did not start. Try again.')
		} finally {
			setBusy(false)
			await refresh(w.id)
		}
	}

	return (
		<Dialog open={open} onOpenChange={(o) => !busy && onOpenChange(o)}>
			<DialogContent className="sm:max-w-xl">
				<DialogHeader>
					<DialogTitle>{one ? `Deploy ${one.name}` : `Deploy ${count} services`}</DialogTitle>
					<DialogDescription>
						{staged.length
							? `Takes ${staged.length} staged change${staged.length === 1 ? '' : 's'} live. `
							: 'No staged changes; the current settings are used. '}
						{first
							? 'Nothing runs yet, so nothing is interrupted.'
							: 'If anything fails, the version that is running now keeps serving.'}
					</DialogDescription>
				</DialogHeader>
				<div className="max-h-150 space-y-4 overflow-y-auto">
					{one && (
						<div className="space-y-2">
							<p className="text-ui font-medium">What to deploy</p>
							<ToggleGroup
								variant="outline"
								size="sm"
								spacing={0}
								value={[what]}
								onValueChange={(v: string[]) => v[0] && setWhat(v[0] as 'current' | 'tag')}
								aria-label="What to deploy"
							>
								<ToggleGroupItem value="current" className="h-7 px-2.5 text-note">
									The current tag again
								</ToggleGroupItem>
								<ToggleGroupItem value="tag" className="h-7 px-2.5 text-note">
									Deploy a tag
								</ToggleGroupItem>
							</ToggleGroup>
							{useTag ? (
								<Input
									aria-label="Tag"
									className="h-8 max-w-xs font-mono text-ui"
									placeholder="v2.4.1"
									value={tag}
									onChange={(e) => setTag(e.target.value.trim())}
								/>
							) : (
								<p className="text-note text-ink-3">
									Pulls{currentTag ? <span className="font-mono"> {currentTag} </span> : ' the current tag '}
									again and runs what it points at now.
								</p>
							)}
						</div>
					)}
					{also.length > 0 && (
						<div>
							<p className="mb-1 text-ui font-medium">Also deployed, first</p>
							<p className="text-note text-ink-3">
								{also.join(', ')} {also.length === 1 ? 'is' : 'are'} linked to what you are deploying and{' '}
								{also.length === 1 ? 'has' : 'have'} not been deployed yet.{' '}
								{also.length === 1 ? 'It starts' : 'They start'} first, and the deploy waits until{' '}
								{also.length === 1 ? 'it is' : 'they are'} healthy.
							</p>
						</div>
					)}
					{staged.length > 0 && (
						<div>
							<p className="mb-1 text-ui font-medium">Staged changes it takes live</p>
							<p className="text-note text-ink-3">{changeNames(staged)}</p>
						</div>
					)}
					<div>
						<p className="mb-1.5 text-ui font-medium">Before deploying</p>
						{loading ? (
							<Skeleton className="h-14 w-full" role="status" aria-label="Checking the deploy" />
						) : failed ? (
							<FormError>
								The pre-deploy checks could not run: {failed.error?.message} The deploy still runs them before
								it changes anything.
							</FormError>
						) : (
							<ProblemRows problems={problems} />
						)}
					</div>
					<div>
						<p className="mb-1.5 text-ui font-medium">What happens</p>
						<ul className="list-disc space-y-0.5 pl-5 text-ui text-ink-3">
							{first ? (
								<>
									<li>The image is downloaded and the service starts for the first time</li>
									<li>The release step, if there is one, runs once before it starts</li>
									<li>Visitors reach it only after its health check passes</li>
									<li>If anything fails, nothing else changes: fix it and deploy again</li>
								</>
							) : (
								<>
									<li>The release step, if there is one, runs once while the old version keeps serving</li>
									<li>
										New copies start next to the old ones (services set to one copy at a time stop first)
									</li>
									<li>Visitors switch only after the health check passes</li>
									<li>If anything fails, the current version keeps running</li>
								</>
							)}
						</ul>
					</div>
					<FormError>{error}</FormError>
				</div>
				<DialogFooter>
					{blocked && (
						<span className="mr-auto self-center text-note text-ink-3">
							Fix what blocks the deploy first.
						</span>
					)}
					<Button variant="ghost" disabled={busy} onClick={() => onOpenChange(false)}>
						Cancel
					</Button>
					<Button disabled={blocked || loading || busy || (useTag && !tag.trim())} onClick={deploy}>
						{busy ? <Spinner data-icon="inline-start" /> : <RocketIcon data-icon="inline-start" />}
						{useTag ? `Deploy ${tag.trim() || 'tag'}` : 'Deploy now'}
					</Button>
				</DialogFooter>
			</DialogContent>
		</Dialog>
	)
}

/** Rolls back to a deployment that succeeded: its image and settings, not variables or data. */
export function RollbackDialog({
	deployment,
	serviceName,
	onOpenChange,
	onDone,
}: {
	deployment: Deployment | null
	serviceName: string
	onOpenChange: (o: boolean) => void
	onDone?: (id: string) => void
}) {
	const w = useCurrentWorkspace()
	const refresh = useRefreshService()
	const d = deployment
	return (
		<Confirm
			open={!!d}
			onOpenChange={onOpenChange}
			destructive={false}
			title={d ? `Roll ${serviceName} back to ${versionLabel(d.tag)}?` : 'Roll back?'}
			desc={
				<>
					Runs the image and settings of the deployment from {d ? when(d.createdAt) : ''} again. Database
					changes are not undone, and variables keep their current values. The version running now is kept, so
					you can deploy it again.
				</>
			}
			action="Roll back"
			onConfirm={async () => {
				if (!d) return
				const r = await api<{ deploymentId: string }>(`${wsPath(w.id)}/deployments/${d.id}/rollback`, {
					method: 'POST',
				})
				toast.success(`Rolling ${serviceName} back to ${versionLabel(d.tag)}.`)
				await refresh(w.id)
				onDone?.(r.deploymentId)
			}}
		/>
	)
}

/** Deploys the exact image this service runs to the same-named service of another environment. */
export function PromoteDialog({
	open,
	onOpenChange,
	serviceId,
	serviceName,
	from,
	targets,
	onDone,
}: {
	open: boolean
	onOpenChange: (o: boolean) => void
	serviceId: string
	serviceName: string
	from: string
	/** The other environments of the same project. */
	targets: Environment[]
	onDone?: () => void
}) {
	const w = useCurrentWorkspace()
	const refresh = useRefreshService()
	const [to, setTo] = useState(targets[0]?.id ?? '')
	const env = targets.find((e) => e.id === to)
	const match = env?.services.find((s) => s.name === serviceName)
	return (
		<Confirm
			open={open}
			onOpenChange={onOpenChange}
			destructive={false}
			title={`Promote ${serviceName} to another environment`}
			desc={
				<span className="block space-y-3">
					<span className="block">
						Deploys the exact image {from} runs, so what you tested is what goes live. Only the image changes:
						the other environment keeps its own variables, domains and settings, and its release step runs
						first while its old version keeps serving.
					</span>
					<span className="flex flex-wrap items-center gap-2">
						<span className="text-ink">To</span>
						<Pick
							label="Environment to promote to"
							value={to}
							onChange={setTo}
							options={targets.map((e) => [e.id, e.name])}
							className="w-48"
						/>
					</span>
					{env && !match && (
						<span className="block text-ink">
							<ToneWord tone="err">Cannot promote</ToneWord> {env.name} has no service called {serviceName}.
							Add it there first, then promote.
						</span>
					)}
				</span>
			}
			action={env ? `Promote to ${env.name}` : 'Promote'}
			onConfirm={async () => {
				if (!env) return
				await api(`${wsPath(w.id)}/services/${serviceId}/promote`, {
					method: 'POST',
					body: { toEnvironmentId: env.id },
				})
				toast.success(`Promoting ${serviceName} to ${env.name}.`)
				await refresh(w.id)
				onDone?.()
			}}
		/>
	)
}
