// Deploy from the dashboard: choose the latest image or a tag, see the staged
// changes it takes live, and the pre-deploy checks in the what / does it
// matter / what to do form. A blocking problem stops the deploy; a warning
// does not. Also Promote: deploy the exact image a staging service runs to the
// production service with the same name, changing only the image.
import { RocketIcon } from 'lucide-react'
import { type ReactNode, useRef, useState } from 'react'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { A, Status } from '../../components/kit'
import { StepRunner } from '../../components/steps'
import type { Service, WorkspaceData } from '../../data/types'
import { onApplied, type Pending, useApp } from '../../state'
import { CheckList, nextDepId, recordDeploy, Segmented } from './common'
import { addTrigger, allKeys, getShip, markFresh, requiredOf, SCHEDULED_ID, useShip } from './store'

/* ---------- Pre-deploy checks ---------- */

export interface Check {
	level: 'block' | 'warn'
	svc: string
	what: string
	matters: string
	todo: ReactNode
}

/** What a staged or default setting is for a service. */
export function settingOf(pending: Pending[], s: Service, field: string, fallback: string) {
	return pending.find((p) => p.svc === s.id && p.field === field)?.to ?? fallback
}

export const defaultRelease = (s: Service) => (s.type === 'laravel' && s.id !== SCHEDULED_ID ? 'php artisan migrate --force' : '')

/** The problems a deploy would run into, worst first. */
export function preDeployChecks(targets: Service[], ws: WorkspaceData, wsId: string, pending: Pending[], ip: (s: Service) => string): Check[] {
	const st = getShip()
	const out: Check[] = []
	for (const s of targets) {
		const have = allKeys(st, wsId, s, ws)
		for (const p of pending) if (p.svc === s.id && p.field.startsWith('Variable ') && p.to !== '(removed)') have.add(p.field.slice(9))
		const missing = requiredOf(st, wsId, s).filter((k) => !have.has(k))
		if (missing.length)
			out.push({
				level: 'block',
				svc: s.id,
				what: `${s.name} is missing ${missing.join(', ')}`,
				matters: 'The app reads these when it starts; without them it usually fails to start or misbehaves.',
				todo: (
					<>
						Set them in <A to={`#/service/${s.id}?tab=settings&section=env`}>{s.name}'s variables</A>, or as <A to={`#/project/${s.project}?env=${s.env}&tab=variables`}>shared variables of the environment</A>, then deploy again.
					</>
				),
			})
		for (const d of ws.domains.filter((x) => x.svc === s.id && x.dns !== 'ok'))
			out.push({
				level: 'warn',
				svc: s.id,
				what: `${d.host} does not point to this server yet`,
				matters: 'The deploy works, but visitors using that address do not reach it, and HTTPS waits until it does.',
				todo: `Add an A record for ${d.host} pointing to ${ip(s)}. Stackstead checks again on its own.`,
			})
		if (/10 seconds/.test(settingOf(pending, s, 'Health check type', '')))
			out.push({
				level: 'warn',
				svc: s.id,
				what: `${s.name} only has to stay up for 10 seconds to count as healthy`,
				matters: 'A new version that starts but cannot answer requests still goes live.',
				todo: 'Use an http, tcp or command check in Health check if the app can answer one.',
			})
		if (settingOf(pending, s, 'One copy at a time', 'Off') === 'On')
			out.push({
				level: 'warn',
				svc: s.id,
				what: `${s.name} runs one copy at a time`,
				matters: 'The old copy stops before the new one starts: a few seconds of downtime on this deploy.',
				todo: 'Nothing to do if the app must never run twice. Otherwise turn it off in Copies & stopping.',
			})
	}
	return out.sort((a, b) => (a.level === b.level ? 0 : a.level === 'block' ? -1 : 1))
}

/** The checks as a list: what, does it matter, what to do. */
export function CheckRows({ checks }: { checks: Check[] }) {
	if (!checks.length)
		return (
			<p className="text-[13px]">
				<Status tone="ok">All checks passed</Status> <span className="text-muted-foreground">Required variables are set and every address points here.</span>
			</p>
		)
	return (
		<ul className="space-y-2">
			{checks.map((c, i) => (
				<li key={i} className="rounded-lg border px-3 py-2.5 text-[13px]">
					<div className="flex flex-wrap items-center justify-between gap-2">
						<span className="font-medium">{c.what}</span>
						{c.level === 'block' ? <Status tone="err">Blocks the deploy</Status> : <Status tone="warn">Warning</Status>}
					</div>
					<p className="mt-1 text-muted-foreground">{c.matters}</p>
					<p className="mt-1">
						<span className="font-medium">What to do:</span> {c.todo}
					</p>
				</li>
			))}
		</ul>
	)
}

/* ---------- Versions and digests ---------- */

const TAGS: Record<string, string> = { 'booking-api': 'v2.3.1', 'portal-web': 'v1.8.0', 'status-page': 'v0.9.2' }

/** The version a service runs: its image tag, or its release tag. */
export function versionOf(s: Service) {
	const img = s.source?.image
	if (img && img.includes(':')) return img.slice(img.lastIndexOf(':') + 1)
	return TAGS[s.name] ?? 'latest'
}

/** A short, stable image digest for the demo. */
export function digestOf(s: Pick<Service, 'id' | 'source'>) {
	let a = 2166136261
	for (const c of `${s.id}${s.source?.image ?? ''}`) a = Math.imul(a ^ c.charCodeAt(0), 16777619) >>> 0
	const h = a.toString(16).padStart(8, '0')
	return `sha256:${h.slice(0, 4)}…${h.slice(4, 8)}`
}

/* ---------- Deploy dialog ---------- */

/** Takes a set of staged rows live for the stores and removes them from the bar. */
export function useApplyRows() {
	const { stage, wsId, ws } = useApp()
	return (rows: Pending[]) => {
		onApplied.forEach((f) => f(rows, wsId, ws))
		for (const r of rows) stage({ ...r, to: r.from })
	}
}

export function DeployDialog({ open, onClose, targets, tagFirst }: { open: boolean; onClose: () => void; targets: Service[]; tagFirst?: boolean }) {
	const { ws, wsId, pending, update, server } = useApp()
	useShip()
	const apply = useApplyRows()
	const [what, setWhat] = useState(tagFirst ? 'tag' : 'latest')
	const [tag, setTag] = useState('')
	const [phase, setPhase] = useState<'ask' | 'run' | 'done'>('ask')
	const done = useRef(false)
	const one = targets.length === 1 ? targets[0] : undefined
	const rows = pending.filter((p) => targets.some((s) => s.id === p.svc))
	const checks = preDeployChecks(targets, ws, wsId, pending, (s) => server(s.server)?.ip ?? 'the server')
	const blocked = checks.some((c) => c.level === 'block')
	const useTag = !!one && what === 'tag'
	const close = () => {
		if (phase === 'run') return
		onClose()
		setTimeout(() => {
			setPhase('ask')
			setWhat(tagFirst ? 'tag' : 'latest')
			setTag('')
			done.current = false
		}, 200)
	}
	const release = (s: Service) => settingOf(pending, s, 'Release command', defaultRelease(s))
	const oneCopy = (s: Service) => settingOf(pending, s, 'One copy at a time', 'Off') === 'On'

	const steps = targets.flatMap((s) => {
		const pre = targets.length > 1 ? `${s.name}: ` : ''
		const img = s.source?.image ? s.source.image.replace(/:[^:]*$/, '') : `registry.local/${s.name}`
		return [
			`${pre}${useTag ? `Pulled ${img}:${tag}` : s.source?.type === 'git' ? 'Built 8c41f0e on build-01 (cache hit 91%)' : `Pulled ${s.source?.image ?? 'the image'}`}`,
			...(release(s) ? [`${pre}Release step ran once: ${release(s)} (old version kept serving)`] : []),
			oneCopy(s) ? `${pre}Stopped the old copy, then started the new one` : `${pre}Started new copies next to the old ones`,
			`${pre}Health check passed 3 of 3`,
			`${pre}Traffic switched, old version kept for rollback`,
		]
	})

	const finish = () => {
		if (done.current) return
		done.current = true
		setPhase('done')
		apply(rows)
		const ids = targets.map(() => nextDepId())
		update((w) => {
			targets.forEach((s, i) => {
				const mine = rows.filter((r) => r.svc === s.id)
				const msg = useTag ? `Deploy ${tag}` : mine.some((r) => r.field === 'Service') ? 'First deploy' : mine.length ? `Deploy ${mine.length} staged change${mine.length === 1 ? '' : 's'}` : s.source?.type === 'git' ? 'Add SMS booking reminders' : `Update to latest ${s.source?.image ?? 'image'}`
				recordDeploy(w, s.id, msg, 'Dashboard deploy', { id: ids[i] })
				const x = w.services.find((y) => y.id === s.id)
				if (x && useTag && x.source?.image) x.source.image = `${x.source.image.replace(/:[^:]*$/, '')}:${tag}`
				if (x && s.id === SCHEDULED_ID) x.status = 'sleeping'
			})
		})
		targets.forEach((s, i) => {
			const n = rows.filter((r) => r.svc === s.id).length
			addTrigger(wsId, s, ws, {
				at: 'just now',
				source: 'Dashboard',
				outcome: 'deployed',
				reason: `deployed ${useTag ? tag : versionOf(s)} from the dashboard${n ? ` with ${n} staged change${n === 1 ? '' : 's'}` : ''}`,
				dep: ids[i],
			})
			markFresh(wsId, s.id, false)
		})
		toast.success(targets.length === 1 ? `${targets[0].name} is deployed.` : `Deployed ${targets.length} services.`)
	}

	return (
		<Dialog open={open} onOpenChange={(o) => !o && close()}>
			<DialogContent className="sm:max-w-xl">
				<DialogHeader>
					<DialogTitle>{one ? `Deploy ${one.name}` : `Deploy ${targets.length} services`}</DialogTitle>
					<DialogDescription>
						{rows.length ? `Takes ${rows.length} staged change${rows.length === 1 ? '' : 's'} live. ` : 'No staged changes; the current settings are used. '}
						If anything fails, the version that is running now keeps serving.
					</DialogDescription>
				</DialogHeader>
				<div className="max-h-[60dvh] space-y-4 overflow-y-auto">
					{phase === 'ask' ? (
						<>
							{one && (
								<div className="space-y-2">
									<Label>What to deploy</Label>
									<Segmented
										label="What to deploy"
										value={what}
										onChange={setWhat}
										options={[
											['latest', one.source?.type === 'git' ? 'Latest commit' : 'The current tag again'],
											['tag', 'Deploy a tag'],
										]}
									/>
									{what === 'tag' ? (
										<div className="space-y-1.5">
											<Input aria-label="Tag" className="h-8 max-w-xs font-mono text-[13px]" placeholder="v2.4.1" value={tag} onChange={(e) => setTag(e.target.value.trim())} />
											<div className="flex flex-wrap items-center gap-1.5 text-[12px] text-muted-foreground">
												Recent tags:
												{['v2.4.1', 'v2.4.0', 'v2.3.1'].map((t) => (
													<button key={t} type="button" className="rounded border px-1.5 py-0.5 font-mono hover:bg-muted" onClick={() => setTag(t)}>
														{t}
													</button>
												))}
											</div>
										</div>
									) : (
										<p className="text-[12px] text-muted-foreground">
											{one.source?.type === 'git' ? (
												<>
													Latest commit on {one.source.branch}: <span className="font-mono">8c41f0e</span> "Add SMS booking reminders"
												</>
											) : (
												<>
													Pulls <span className="font-mono">{one.source?.image}</span> again and runs what it points at now.
												</>
											)}
										</p>
									)}
								</div>
							)}
							{rows.length > 0 && (
								<div>
									<p className="mb-1 text-[13px] font-medium">Staged changes it takes live</p>
									<p className="text-[12px] text-muted-foreground">
										{rows
											.map((r) => (r.field === 'Service' ? `${targets.find((s) => s.id === r.svc)?.name} (added)` : r.field.replace(/^Variable /, '')))
											.join(', ')}
									</p>
								</div>
							)}
							<div>
								<p className="mb-1.5 text-[13px] font-medium">Before deploying</p>
								<CheckRows checks={checks} />
							</div>
							<div>
								<p className="mb-1.5 text-[13px] font-medium">What happens</p>
								<CheckList
									items={[
										...targets.filter((s) => release(s)).map((s) => <>Release step for {s.name} runs once, before new copies start, while the old version keeps serving</>),
										targets.some(oneCopy) ? 'Services set to one copy at a time stop the old copy first: a few seconds of downtime' : 'New copies start next to the old ones',
										'Visitors switch only after the health check passes',
										'If anything fails, the current version keeps running',
									]}
								/>
							</div>
						</>
					) : (
						<StepRunner steps={steps} onDone={finish} />
					)}
				</div>
				<DialogFooter>
					{phase === 'ask' ? (
						<>
							{blocked && <span className="mr-auto self-center text-[12px] text-muted-foreground">Fix what blocks the deploy first.</span>}
							<Button variant="ghost" onClick={close}>
								Cancel
							</Button>
							<Button disabled={blocked || (useTag && !tag)} onClick={() => setPhase('run')}>
								<RocketIcon data-icon="inline-start" />
								{useTag ? `Deploy ${tag || 'tag'}` : 'Deploy now'}
							</Button>
						</>
					) : (
						<Button disabled={phase === 'run'} onClick={close}>
							Done
						</Button>
					)}
				</DialogFooter>
			</DialogContent>
		</Dialog>
	)
}

/* ---------- Promote ---------- */

export function PromoteDialog({ s, open, onClose, to = 'production' }: { s: Service; open: boolean; onClose: () => void; to?: string }) {
	const { ws, wsId, update } = useApp()
	const [phase, setPhase] = useState<'ask' | 'run' | 'done'>('ask')
	const done = useRef(false)
	const target = ws.services.find((x) => x.project === s.project && x.env === to && x.name === s.name)
	const ver = versionOf(s)
	const dig = digestOf(s)
	const close = () => {
		if (phase === 'run') return
		onClose()
		setTimeout(() => {
			setPhase('ask')
			done.current = false
		}, 200)
	}
	const finish = () => {
		if (done.current || !target) return
		done.current = true
		setPhase('done')
		const id = nextDepId()
		update((w) => {
			recordDeploy(w, target.id, `Promote ${ver} from ${s.env}`, 'Promote', { id })
			const x = w.services.find((y) => y.id === target.id)
			if (x && s.source?.image && x.source) x.source.image = s.source.image
		})
		addTrigger(wsId, target, ws, { at: 'just now', source: 'Promote', outcome: 'deployed', reason: `promoted from ${s.env}: ${ver} (${dig})`, dep: id })
		toast.success(`${to} now runs ${s.name} ${ver}.`)
	}
	return (
		<Dialog open={open} onOpenChange={(o) => !o && close()}>
			<DialogContent className="sm:max-w-lg">
				<DialogHeader>
					<DialogTitle>
						Promote {s.name} {ver} to {to}
					</DialogTitle>
					<DialogDescription>Deploys the exact image {s.env} runs, so what you tested is what goes live. Nothing is built again.</DialogDescription>
				</DialogHeader>
				{phase === 'ask' ? (
					target ? (
						<div className="space-y-3 text-[13px]">
							<dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1">
								<dt className="text-muted-foreground">Image</dt>
								<dd className="font-mono text-[12px] break-all">{s.source?.image ?? `registry.local/${s.name}:${ver}`}</dd>
								<dt className="text-muted-foreground">Digest</dt>
								<dd className="font-mono text-[12px]">{dig}</dd>
								<dt className="text-muted-foreground">Goes to</dt>
								<dd>
									<A to={`#/service/${target.id}`}>{target.name}</A> in {to}
								</dd>
							</dl>
							<CheckList
								items={[
									'Only the image changes',
									`${to} keeps its own variables, domains and settings`,
									'Its release step runs first, while the old version keeps serving',
									'If the health check fails, the current version keeps running',
								]}
							/>
						</div>
					) : (
						<div className="rounded-lg border px-3 py-2.5 text-[13px]">
							<div className="flex flex-wrap items-center justify-between gap-2">
								<span className="font-medium">
									{to} has no service called {s.name}.
								</span>
								<Status tone="err">Cannot promote</Status>
							</div>
							<p className="mt-1 text-muted-foreground">Promote deploys onto the service with the same name in {to}.</p>
							<p className="mt-1">
								<span className="font-medium">What to do:</span> Add {s.name} to {to} first (Import again, or Add service), then promote.
							</p>
						</div>
					)
				) : (
					<StepRunner steps={[`Using the image ${s.env} runs (${dig}), no rebuild`, 'Release step ran (old version kept serving)', 'Started next to the current version', 'Health check passed 3 of 3', 'Traffic switched']} onDone={finish} />
				)}
				<DialogFooter>
					{phase === 'ask' ? (
						<>
							<Button variant="ghost" onClick={close}>
								Cancel
							</Button>
							<Button disabled={!target} onClick={() => setPhase('run')}>
								Promote to {to}
							</Button>
						</>
					) : (
						<Button disabled={phase === 'run'} onClick={close}>
							Done
						</Button>
					)}
				</DialogFooter>
			</DialogContent>
		</Dialog>
	)
}
