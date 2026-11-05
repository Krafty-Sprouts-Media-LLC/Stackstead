// Metrics explorer (demo v2's observe.js): pick a metric and services, compare
// them on one chart over the shared time range, with a summary table.
import { BellRingIcon, CheckIcon, PlusIcon, SaveIcon } from 'lucide-react'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'
import { A, EmptyState, Explain, PageHeader, Panel, RangePicker, SimpleTable, Spark } from '../../components/kit'
import { MetricChart } from '../../components/metric-chart'
import { RANGES, series } from '../../data/series'
import type { Service } from '../../data/types'
import { useApp } from '../../state'
import { Seg } from './ui'

type M = [title: string, unit: string, base: (s: Service) => [number, number, number]]
const METRICS: Record<string, M> = {
	cpu: ['CPU % of limit', '%', (s) => [s.cpu, s.cpu * 0.3 + 2, 6]],
	mem: ['Memory MB', ' MB', (s) => [s.memMb, s.memMb * 0.05, s.memMb * 0.05]],
	p95: ['Response time p95', ' ms', (s) => [s.p95 ?? 0, (s.p95 ?? 0) * 0.15, (s.p95 ?? 0) * 0.2]],
	rps: ['Requests / s', '', (s) => [s.rps ?? 0, (s.rps ?? 0) * 0.5, (s.rps ?? 0) * 0.3]],
	err: ['Error rate %', '%', (s) => [s.errRate ?? 0, (s.errRate ?? 0) * 0.5 + 0.05, 0.2]],
}

const nums = (v: (number | null)[]) => v.filter((x): x is number => x != null)

export function MetricsPage() {
	const { ws, route, go, range, svc } = useApp()
	const metric = METRICS[route.q.m] ? route.q.m : 'cpu'
	const apps = ws.services.filter((s) => s.kind === 'app' && s.status !== 'sleeping')
	const ids = route.q.s != null ? route.q.s.split(',').filter(Boolean) : apps.slice(0, 4).map((s) => s.id)
	const picked = ids.map(svc).filter((s): s is Service => !!s)
	const [title, unit, base] = METRICS[metric]
	const set = (k: string, v: string) => go(`#/metrics?${new URLSearchParams({ ...route.q, [k]: v })}`)
	const fmt = (v: number) => `${+v.toFixed(Math.abs(v) < 10 ? 2 : 0)}${unit}`

	const lines = picked.map((s) => {
		const [b, a, n] = base(s)
		return {
			s,
			values: series(`${metric}x${s.id}`, range, b, a, n, {
				min: 0,
				dp: metric === 'err' ? 2 : 1,
				spike: s.status === 'degraded' && metric !== 'mem' ? { withinMin: 85, add: b * 0.8 } : undefined,
			}),
		}
	})

	return (
		<>
			<PageHeader
				title="Metrics"
				desc="Compare any metric across services and servers. Hover the chart for exact values. Collected every 15 seconds, kept for 30 days."
				actions={
					<Button variant="outline" size="sm" onClick={() => toast("Saved as dashboard 'Portal performance'.")}>
						<SaveIcon data-icon="inline-start" />
						Save as dashboard
					</Button>
				}
			/>
			<div className="mb-3 flex flex-wrap items-center gap-2">
				<Seg label="Metric" value={metric} onChange={(v) => set('m', v)} options={Object.entries(METRICS).map(([k, v]) => [k, v[0]])} />
				<div className="ml-auto">
					<RangePicker />
				</div>
			</div>
			<div className="mb-4 flex flex-wrap gap-1.5" role="group" aria-label="Services on the chart">
				{apps.map((s) => {
					const on = picked.some((p) => p.id === s.id)
					return (
						<button
							key={s.id}
							type="button"
							aria-pressed={on}
							onClick={() => set('s', (on ? ids.filter((x) => x !== s.id) : [...ids, s.id]).join(','))}
							className={cn(
								'inline-flex items-center gap-1.5 rounded-md border px-2 py-1 text-[12px] font-medium transition-colors',
								on ? 'border-foreground bg-foreground text-background' : 'text-muted-foreground hover:bg-muted',
							)}
						>
							{on ? <CheckIcon className="size-3.5" /> : <PlusIcon className="size-3.5" />}
							{s.name}
							{s.env !== 'production' && <span className="opacity-70">({s.env})</span>}
						</button>
					)
				})}
			</div>

			<Panel
				title={
					<>
						{title} <span className="font-normal text-muted-foreground">{RANGES[range].label.toLowerCase()}</span>
					</>
				}
				actions={
					<>
						<Explain q={`What stands out in ${title} for ${picked.map((p) => p.name).join(', ')}?`} label="What stands out?" />
						<Button variant="ghost" size="sm" onClick={() => toast('Suggested alert: booking-api p95 above 1 s for 10 min. Added to Alerts as a draft.')}>
							<BellRingIcon data-icon="inline-start" />
							Suggest alerts
						</Button>
					</>
				}
			>
				{picked.length ? (
					<MetricChart
						range={range}
						height={300}
						unit={unit}
						fmt={fmt}
						area={false}
						label={`${title} for ${picked.map((p) => p.name).join(', ')}`}
						series={lines.map((l) => ({ key: l.s.id.replace(/[^a-z0-9]/gi, ''), name: l.s.name + (l.s.env !== 'production' ? ` (${l.s.env})` : ''), values: l.values }))}
					/>
				) : (
					<EmptyState icon="ph-chart-line" title="Pick at least one service" text="Click the services above to compare them." />
				)}
			</Panel>

			<Panel className="mt-5" title="Summary" pad={false}>
				<SimpleTable
					rows={lines}
					empty="No services picked."
					cols={[
						{ h: 'Service', cell: (x) => <A to={`#/service/${x.s.id}?tab=metrics`}>{x.s.name}</A> },
						{ h: 'Now', className: 'tabular-nums', cell: (x) => fmt(nums(x.values).at(-1) ?? 0) },
						{ h: 'Average', className: 'tabular-nums', cell: (x) => fmt(nums(x.values).reduce((a, b) => a + b, 0) / Math.max(1, nums(x.values).length)) },
						{ h: 'Peak', className: 'tabular-nums', cell: (x) => fmt(Math.max(...nums(x.values), 0)) },
						{ h: 'Trend', className: 'w-40', cell: (x) => <Spark values={x.values} tone={x.s.status === 'degraded' ? 'warn' : 'zinc'} /> },
					]}
				/>
			</Panel>
		</>
	)
}
