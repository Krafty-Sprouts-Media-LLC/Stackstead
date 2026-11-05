// Helpers shared by the Ship pages: service icon, settings rows, a select
// with labels, a segmented control, a confirm-then-run dialog, and the
// sample-data changes that deploys, rollbacks and restarts make.
import { CheckIcon } from 'lucide-react'
import { type ReactNode, useState } from 'react'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import { Icon } from '@/lib/icons'
import { cn } from '@/lib/utils'
import { Hint } from '../../components/kit'
import { StepRunner } from '../../components/steps'
import { TYPES } from '../../data/sample'
import type { Deployment, Service, WorkspaceData } from '../../data/types'

/** Where a service opens: databases have their own page (Data area). */
export const svcHref = (s: Pick<Service, 'id' | 'kind'>) => `#/${s.kind === 'database' ? 'database' : 'service'}/${s.id}`

/** Link to a deployment's stage-by-stage view. */
export const depHref = (d: Pick<Deployment, 'id' | 'svc'>) => `#/service/${d.svc}?tab=deployments&dep=${d.id}`

/** The app type's icon in a small square (v2's svcIcon). */
export function SvcIcon({ s, size = 'sm' }: { s: Pick<Service, 'type'>; size?: 'sm' | 'lg' }) {
	return (
		<span
			className={cn(
				'grid shrink-0 place-items-center rounded-md border bg-card text-foreground/80',
				size === 'lg' ? 'size-11 [&_svg]:size-6' : 'size-7 [&_svg]:size-4',
			)}
		>
			<Icon name={TYPES[s.type]?.icon ?? 'ph-cube'} />
		</span>
	)
}

export const typeLabel = (s: Pick<Service, 'type'>) => TYPES[s.type]?.label ?? s.type

export const memLabel = (mb: number) => (mb >= 1024 ? `${+(mb / 1024).toFixed(2)} GB` : `${mb} MB`)

/** A settings row: label and help on the left, the control on the right (v2's field). */
export function Field({ label, help, children, id }: { label: ReactNode; help?: ReactNode; children: ReactNode; id?: string }) {
	return (
		<div id={id} className="grid gap-1 py-3 md:grid-cols-[minmax(0,240px)_1fr] md:gap-6">
			<div>
				<div className="text-[13px] font-medium">{label}</div>
				{help && <Hint className="mt-0.5">{help}</Hint>}
			</div>
			<div className="min-w-0">{children}</div>
		</div>
	)
}

/** Settings rows separated by thin lines. */
export function Rows({ children }: { children: ReactNode }) {
	return <div className="-my-3 divide-y">{children}</div>
}

export type Option = string | [value: string, label: string]
const opt = (o: Option): [string, string] => (typeof o === 'string' ? [o, o] : o)

/** A select whose trigger shows the option's label. Controlled when value is given. */
export function Pick({
	options,
	value,
	defaultValue,
	onChange,
	className,
	label,
}: {
	options: Option[]
	value?: string
	defaultValue?: string
	onChange?: (v: string) => void
	className?: string
	label?: string
}) {
	const items = options.map(opt).map(([v, l]) => ({ value: v, label: l }))
	const [own, setOwn] = useState(defaultValue ?? items[0]?.value ?? '')
	const current = value ?? own
	return (
		<Select
			items={items}
			value={current}
			onValueChange={(v) => {
				if (v == null) return
				setOwn(v as string)
				onChange?.(v as string)
			}}
		>
			<SelectTrigger size="sm" className={cn('min-w-0 max-w-full text-[13px]', className)} aria-label={label}>
				<SelectValue />
			</SelectTrigger>
			<SelectContent>
				{items.map((i) => (
					<SelectItem key={i.value} value={i.value} className="text-[13px]">
						{i.label}
					</SelectItem>
				))}
			</SelectContent>
		</Select>
	)
}

/** v2's segmented control, on ToggleGroup. */
export function Segmented({
	options,
	value,
	onChange,
	label,
}: {
	options: Option[]
	value: string
	onChange: (v: string) => void
	label: string
}) {
	return (
		<ToggleGroup variant="outline" size="sm" spacing={0} value={[value]} onValueChange={(v: string[]) => v[0] && onChange(v[0])} aria-label={label} className="flex-wrap">
			{options.map(opt).map(([v, l]) => (
				<ToggleGroupItem key={v} value={v} className="h-7 px-2.5 text-[12px]">
					{l}
				</ToggleGroupItem>
			))}
		</ToggleGroup>
	)
}

/** A checked list (what will happen). */
export function CheckList({ items }: { items: ReactNode[] }) {
	return (
		<ul className="space-y-1.5 text-[13px]">
			{items.map((t, i) => (
				<li key={i} className="flex gap-2">
					<CheckIcon className="mt-0.5 size-4 shrink-0 text-emerald-600" />
					<span>{t}</span>
				</li>
			))}
		</ul>
	)
}

export interface ActionSpec {
	title: string
	desc?: ReactNode
	/** What will happen, shown before confirming. */
	bullets?: ReactNode[]
	/** Extra controls shown before confirming. */
	body?: ReactNode
	steps: string[]
	confirm: string
	icon?: string
	destructive?: boolean
	onDone?: () => void
}

/** Confirm, then show the action's steps as they run, then Done. */
export function ActionDialog({ spec, onClose }: { spec: ActionSpec | null; onClose: () => void }) {
	const [phase, setPhase] = useState<'ask' | 'run' | 'done'>('ask')
	const close = () => {
		onClose()
		setTimeout(() => setPhase('ask'), 200)
	}
	return (
		<Dialog open={!!spec} onOpenChange={(o) => !o && phase !== 'run' && close()}>
			<DialogContent className="sm:max-w-lg">
				{spec && (
					<>
						<DialogHeader>
							<DialogTitle>{spec.title}</DialogTitle>
							{spec.desc && <DialogDescription>{spec.desc}</DialogDescription>}
						</DialogHeader>
						{phase === 'ask' ? (
							<div className="space-y-4">
								{spec.bullets && <CheckList items={spec.bullets} />}
								{spec.body}
							</div>
						) : (
							<StepRunner
								steps={spec.steps}
								onDone={() => {
									if (phase !== 'run') return
									setPhase('done')
									spec.onDone?.()
								}}
							/>
						)}
						<DialogFooter>
							{phase === 'ask' ? (
								<>
									<Button variant="ghost" onClick={close}>
										Cancel
									</Button>
									<Button variant={spec.destructive ? 'destructive' : 'default'} onClick={() => setPhase('run')}>
										{spec.icon && <Icon name={spec.icon} data-icon="inline-start" />}
										{spec.confirm}
									</Button>
								</>
							) : (
								<Button disabled={phase === 'run'} onClick={close}>
									Done
								</Button>
							)}
						</DialogFooter>
					</>
				)}
			</DialogContent>
		</Dialog>
	)
}

/* ---------- Sample-data changes ---------- */

let seq = 1051
/** A fresh deployment id. */
export const nextDepId = () => `d-${seq++}`
/** Records a new live deployment for a service and supersedes the old live one. */
export function recordDeploy(w: WorkspaceData, svcId: string, msg: string, via: string, extra: Partial<Deployment> = {}): string {
	const id = extra.id ?? nextDepId()
	const s = w.services.find((x) => x.id === svcId)
	for (const d of w.deployments) if (d.svc === svcId && d.status === 'live') d.status = 'superseded'
	w.deployments.unshift({
		id,
		svc: svcId,
		status: 'live',
		commit: s?.source?.type === 'git' ? '8c41f0e' : null,
		msg,
		branch: s?.source?.type === 'git' ? (s.source.branch ?? 'main') : null,
		by: 'Kingsley',
		via,
		started: 'just now',
		duration: '1m 04s',
		...extra,
	})
	if (s) {
		s.lastDeploy = id
		if (s.status === 'stopped' || s.status === 'sleeping' || s.status === 'failed') s.status = 'healthy'
	}
	w.activity.unshift({ t: 'now', day: 'Today', actor: 'user', who: 'Kingsley', what: `${via.toLowerCase()}: ${msg}`, target: s?.name ?? svcId })
	return id
}

/** Adds a line to Activity. */
export function logActivity(w: WorkspaceData, what: string, target: string) {
	w.activity.unshift({ t: 'now', day: 'Today', actor: 'user', who: 'Kingsley', what, target })
}
