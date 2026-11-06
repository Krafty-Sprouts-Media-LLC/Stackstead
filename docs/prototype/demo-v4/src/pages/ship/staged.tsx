// Staged changes: settings and variables changed in the dashboard wait here
// until a deploy from the dashboard takes them live. The bar sits on the
// service page and on the project/environment page, with Review (a sheet of
// each change, before and after, secret values never shown), Deploy, Discard
// all and Discard per row. A service made by a copy or an import that has never
// been deployed shows as one change, "added".
import { LayersIcon, RocketIcon, Undo2Icon } from 'lucide-react'
import { useEffect, useState } from 'react'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'
import { Sheet, SheetContent, SheetDescription, SheetFooter, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { A, Hint, Tag } from '../../components/kit'
import type { Service } from '../../data/types'
import { type Pending, useApp } from '../../state'
import { svcHref } from './common'
import { DeployDialog } from './deploy-dialog'
import { getShip, key, markFresh, SCHEDULED_ID, useShip } from './store'

export const SECRET = (v: string) => v.startsWith('(secret')

/** One staged row in words: kind, name, before and after (secrets: set / not set only). */
export function describe(p: Pending): { kind: 'Setting' | 'Variable' | 'Service'; name: string; before: string; after: string } {
	if (p.field === 'Service') return { kind: 'Service', name: 'New service', before: 'not there', after: 'added' }
	if (p.field.startsWith('Variable ')) {
		const name = p.field.slice(9)
		if (SECRET(p.from) || SECRET(p.to)) return { kind: 'Variable', name, before: p.from === '(not set)' ? 'not set' : 'set', after: p.to === '(removed)' ? 'removed' : p.from === '(not set)' ? 'set' : 'set, changed' }
		return { kind: 'Variable', name, before: p.from === '(not set)' ? 'not set' : p.from, after: p.to }
	}
	if (p.field === 'Variables (.env)') return { kind: 'Variable', name: 'Several, edited as .env', before: 'current values', after: 'edited' }
	return { kind: 'Setting', name: p.field, before: p.from === '' ? '(empty)' : p.from, after: p.to === '' ? '(empty)' : p.to }
}

/** Staged rows for some services, and the ways to discard them. */
export function useStagedFor(svcIds: string[]) {
	const { pending, stage, update, wsId } = useApp()
	const rows = pending.filter((p) => svcIds.includes(p.svc))
	const drop = (p: Pending) => {
		stage({ ...p, to: p.from })
		if (p.field === 'Service') {
			update((w) => {
				w.services = w.services.filter((x) => x.id !== p.svc)
				w.domains = w.domains.filter((d) => d.svc !== p.svc)
			})
			markFresh(wsId, p.svc, false)
		}
	}
	return {
		rows,
		discard: (p: Pending) => {
			drop(p)
			toast(p.field === 'Service' ? 'Discarded. The service was removed; it never ran.' : `Discarded the change to ${describe(p).name}. It is back to what is running.`)
		},
		discardAll: () => {
			rows.forEach(drop)
			toast('Discarded. Settings are back to what is running.')
		},
	}
}

/** True when the service was made by a copy or an import and never deployed. */
export function useFresh(s: Pick<Service, 'id'>) {
	const st = useShip()
	const { wsId, pending } = useApp()
	return !!st.fresh[key(wsId, s.id)] || pending.some((p) => p.svc === s.id && p.field === 'Service')
}

/** The bar: "3 changes not deployed yet" with Review, Deploy and Discard all. */
export function StagedBar({ services, label, className }: { services: Service[]; label?: string; className?: string }) {
	const ids = services.map((s) => s.id)
	const { rows, discard, discardAll } = useStagedFor(ids)
	const [review, setReview] = useState(false)
	const [deploy, setDeploy] = useState(false)
	if (rows.length === 0) return null
	const targets = services.filter((s) => rows.some((r) => r.svc === s.id))
	const n = rows.length
	return (
		<>
			<div className={cn('mb-5 rounded-lg border bg-muted/40 px-4 py-2.5', className)}>
				<div className="flex flex-wrap items-center gap-3 text-[13px]">
					<LayersIcon className="size-4 shrink-0 text-amber-600" aria-hidden />
					<span className="min-w-0 flex-1">
						<b>
							{n} change{n === 1 ? '' : 's'} not deployed yet
						</b>
						{label ? <> {label}</> : targets.length > 1 ? <> on {targets.map((s) => s.name).join(', ')}</> : null}
						. <span className="text-muted-foreground">Nothing changes on the server until you deploy them.</span>
					</span>
					<div className="flex flex-wrap gap-1.5">
						<Button size="sm" variant="ghost" onClick={discardAll}>
							Discard all
						</Button>
						<Button size="sm" variant="outline" onClick={() => setReview(true)}>
							Review
						</Button>
						<Button size="sm" onClick={() => setDeploy(true)}>
							<RocketIcon data-icon="inline-start" />
							Deploy
						</Button>
					</div>
				</div>
				<Hint className="mt-1 pl-7">Deploys from CI or registry watching change only the image; staged changes wait for a deploy from here.</Hint>
			</div>

			<Sheet open={review} onOpenChange={setReview}>
				<SheetContent side="right" className="w-full sm:max-w-lg">
					<SheetHeader>
						<SheetTitle>
							{n} change{n === 1 ? '' : 's'} not deployed yet
						</SheetTitle>
						<SheetDescription>What is running now, and what it becomes after the deploy. Secret values are never shown, only whether they are set.</SheetDescription>
					</SheetHeader>
					<div className="min-h-0 flex-1 overflow-y-auto px-4">
						{targets.map((s) => (
							<section key={s.id} className="mb-4">
								<h3 className="mb-1.5 text-[13px] font-semibold">
									<A to={svcHref(s)}>{s.name}</A> <Tag>{s.env}</Tag>
								</h3>
								<ul className="divide-y rounded-lg border">
									{rows
										.filter((r) => r.svc === s.id)
										.map((r) => {
											const d = describe(r)
											return (
												<li key={r.field} className="flex items-start gap-3 px-3 py-2.5">
													<div className="min-w-0 flex-1">
														<p className="text-[13px]">
															<span className="text-muted-foreground">{d.kind}</span> <span className={d.kind === 'Variable' ? 'font-mono text-[12px]' : 'font-medium'}>{d.name}</span>
														</p>
														<p className="mt-0.5 text-[12px] break-words">
															{d.kind === 'Service' ? (
																<span>Added. Nothing runs until its first deploy.</span>
															) : (
																<>
																	<span className="font-mono text-muted-foreground">{d.before}</span> <span aria-label="becomes">→</span> <span className="font-mono">{d.after}</span>
																</>
															)}
														</p>
													</div>
													<Button size="xs" variant="ghost" onClick={() => discard(r)} aria-label={`Discard ${d.name}`}>
														<Undo2Icon data-icon="inline-start" />
														Discard
													</Button>
												</li>
											)
										})}
								</ul>
							</section>
						))}
						<Hint>Deploys from CI or registry watching change only the image; staged changes wait for a deploy from here.</Hint>
					</div>
					<SheetFooter className="flex-row justify-end">
						<Button variant="ghost" onClick={discardAll}>
							Discard all
						</Button>
						<Button
							onClick={() => {
								setReview(false)
								setDeploy(true)
							}}
						>
							<RocketIcon data-icon="inline-start" />
							Deploy
						</Button>
					</SheetFooter>
				</SheetContent>
			</Sheet>

			<DeployDialog open={deploy} onClose={() => setDeploy(false)} targets={targets} />
		</>
	)
}

/* ---------- Demo seed ---------- */

const seeded = new Set<string>()

/**
 * Once per session in Harbour & Pine: three staged changes on booking-api, so
 * the bar has something to show, and a scheduled job service (booking-cleanup).
 */
export function useDemoSeed() {
	const { wsId, ws, stage, update } = useApp()
	useEffect(() => {
		if (wsId !== 'hp' || seeded.has(wsId)) return
		seeded.add(wsId)
		const b = ws.services.find((s) => s.id === 'booking-api')
		if (b) {
			stage({ svc: b.id, field: 'Replicas', from: String(b.replicas ?? 1), to: '2' })
			stage({ svc: b.id, field: 'Graceful stop', from: '30 s', to: '2 min' })
			stage({ svc: b.id, field: 'Variable STRIPE_SECRET_KEY', from: '(secret)', to: '(secret, changed)' })
		}
		if (!ws.services.some((s) => s.id === SCHEDULED_ID) && !getShip().fresh[key(wsId, SCHEDULED_ID)])
			update((w) => {
				w.services.push({
					id: SCHEDULED_ID,
					name: SCHEDULED_ID,
					title: 'Booking clean-up',
					project: 'portal',
					env: 'production',
					kind: 'app',
					type: 'laravel',
					status: 'sleeping',
					url: 'booking-cleanup (no web address)',
					urls: [],
					server: 'edge-01',
					source: { type: 'image', image: 'ghcr.io/harbourpine/booking-api:v2.3.1' },
					builder: 'Docker image',
					port: 0,
					replicas: 1,
					cpu: 0,
					memMb: 0,
					memLimitMb: 512,
					cpuLimit: 0.5,
					uptime30: 100,
					backup: { db: 'na', files: 'na', settings: 'ok' },
					volumes: [],
					depends: ['orders-db'],
					lastDeploy: 'd-1044',
				})
			})
	}, [wsId, ws, stage, update])
}
