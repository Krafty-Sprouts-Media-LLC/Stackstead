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
import { Glyph } from '@/components/glyph'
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
import { cn } from '@/lib/utils'
import { ToneWord } from '@/routes/apps/part/tone'
import {
	type DeployUnit,
	deployCheckQuery,
	headProblems,
	type Problem,
	useRefreshService,
	waitsOnGitHub,
	wsPath,
} from '@/routes/services/queries'
import { useCurrentWorkspace } from '@/workspace'

/** Problems that say the same but for the part named first ("web: …") are one, with its parts together. */
export function joinProblems(problems: Problem[]): Problem[] {
	const out: (Problem & { parts: string[]; rest: string })[] = []
	for (const p of problems) {
		const m = /^([\w.-]+(?:, [\w.-]+)*): (.+)$/s.exec(p.what)
		const rest = m ? m[2] : p.what
		const same =
			m &&
			out.find(
				(x) =>
					x.parts.length > 0 &&
					x.rest === rest &&
					x.todo === p.todo &&
					x.matters === p.matters &&
					!!x.warning === !!p.warning,
			)
		if (same) {
			same.parts.push(m[1])
			same.what = `${same.parts.join(', ')}: ${rest}`
		} else out.push({ ...p, parts: m ? [m[1]] : [], rest })
	}
	return out
}

/** The pre-deploy problems, blocking ones first: what, does it matter, what to do. */
export function ProblemRows({ problems }: { problems: Problem[] }) {
	if (problems.length === 0)
		return (
			<p className="flex items-center gap-2.5 rounded-11 bg-ok-soft px-3.25 py-3 text-ui text-ok-ink">
				<Glyph name="okc" size="sm" className="shrink-0" />
				<span>
					<b className="font-name">All checks passed</b>{' '}
					<span className="text-ink-2">Required variables are set and nothing stops the deploy.</span>
				</span>
			</p>
		)
	const sorted = joinProblems(problems).sort((a, b) => Number(!!a.warning) - Number(!!b.warning))
	return (
		<ul className="grid gap-2.5">
			{sorted.map((p) => {
				const amber = p.warning || p.code === 'first_deploy_on_github'
				return (
					<li
						key={p.what}
						className={cn(
							'flex gap-2.75 rounded-11 px-3.25 py-3 text-ui',
							amber ? 'bg-warn-soft' : 'bg-err-soft',
						)}
					>
						<Glyph
							name={amber ? 'warn' : 'alert'}
							size="sm"
							className={cn('mt-0.75 shrink-0', amber ? 'text-warn-ink' : 'text-err-ink')}
						/>
						<div className="min-w-0 wrap-anywhere">
							<b className={cn('block text-note font-name', amber ? 'text-warn-ink' : 'text-err-ink')}>
								{p.warning
									? 'Warning'
									: p.code === 'first_deploy_on_github'
										? 'Comes from GitHub'
										: 'Blocks the deploy'}
							</b>
							<p className="font-medium">{p.what}</p>
							<p className="mt-1 text-note text-ink-2">{p.matters}</p>
							<p className="mt-1 text-note text-ink-2">
								<b className="font-name text-ink">What to do:</b> {p.todo}
							</p>
						</div>
					</li>
				)
			})}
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
	const problems = headProblems(
		checks.map((c) => c.data?.problems ?? []),
		units,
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
					: `Deploying ${count} parts.`,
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
			<DialogContent icon="rocket">
				<DialogHeader>
					<DialogTitle>{one ? `Deploy ${one.name}` : `Deploy ${count} parts`}</DialogTitle>
					<DialogDescription>
						{staged.length
							? `Takes ${staged.length} staged change${staged.length === 1 ? '' : 's'} live. `
							: 'No staged changes; the current settings are used. '}
						{first
							? 'Nothing runs yet, so nothing is interrupted.'
							: 'If anything fails, the version that is running now keeps serving.'}
					</DialogDescription>
				</DialogHeader>
				<div className="space-y-5">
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
					{blocked && !loading && (
						<span className="mr-auto self-center text-note text-ink-3">
							{waitsOnGitHub(problems)
								? 'The first deploy comes from GitHub, not from this button.'
								: 'Fix what blocks the deploy first.'}
						</span>
					)}
					<Button variant="outline" disabled={busy} onClick={() => onOpenChange(false)}>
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

/** Deploys the exact image one part runs to the same-named part of another environment. */
export function PromoteDialog({
	open,
	onOpenChange,
	parts,
	from,
	targets,
	onDone,
}: {
	open: boolean
	onOpenChange: (o: boolean) => void
	/** The parts of this environment that run a version of their own. */
	parts: { id: string; name: string }[]
	from: string
	/** The other environments of the same app, production first. */
	targets: Environment[]
	onDone?: () => void
}) {
	const w = useCurrentWorkspace()
	const refresh = useRefreshService()
	const [part, setPart] = useState(parts[0]?.id ?? '')
	const [to, setTo] = useState(targets[0]?.id ?? '')
	const chosen = parts.find((x) => x.id === part) ?? parts[0]
	const env = targets.find((e) => e.id === to) ?? targets[0]
	const match = env?.services.find((s) => s.name === chosen?.name)
	return (
		<Confirm
			open={open}
			onOpenChange={onOpenChange}
			destructive={false}
			title={`Promote ${chosen?.name} to ${env?.name}?`}
			desc={
				<span className="block space-y-3">
					<span className="block">
						Deploys the exact version {from} runs, so what you tested is what goes live. Only the version
						changes: {env?.name} keeps its own variables, addresses and settings.
					</span>
					<span className="flex flex-wrap items-center gap-2">
						{parts.length > 1 && (
							<Pick
								label="Part to promote"
								value={chosen?.id ?? ''}
								onChange={setPart}
								options={parts.map((x) => [x.id, x.name])}
								className="w-44"
							/>
						)}
						<span className="text-ink">To</span>
						<Pick
							label="Environment to promote to"
							value={env?.id ?? ''}
							onChange={setTo}
							options={targets.map((e) => [e.id, e.name])}
							className="w-44"
						/>
					</span>
					{env && !match && (
						<span className="block text-ink">
							<ToneWord tone="err">Cannot promote</ToneWord> {env.name} has no part called {chosen?.name}. Add
							it there first, then promote.
						</span>
					)}
				</span>
			}
			action={env ? `Promote to ${env.name}` : 'Promote'}
			blocked={!match}
			onConfirm={async () => {
				if (!env || !chosen) return
				await api(`${wsPath(w.id)}/services/${chosen.id}/promote`, {
					method: 'POST',
					body: { toEnvironmentId: env.id },
				})
				toast.success(`Promoting ${chosen.name} to ${env.name}.`)
				await refresh(w.id)
				onDone?.()
			}}
		/>
	)
}
