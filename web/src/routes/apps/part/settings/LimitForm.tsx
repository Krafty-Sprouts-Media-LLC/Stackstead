// The side panel that makes or changes a limit on an app (Phase 8 rest, spec
// 6.2): "Tell me when Telema's requests a minute goes above 580 for 5
// minutes", and how loud. It opens filled in from Suggest an alert on the
// Metrics tab, or empty from Add a limit in Notifications.
import { useQueryClient } from '@tanstack/react-query'
import { type FormEvent, useState } from 'react'
import { toast } from 'sonner'
import type { Project } from '@/api/apps'
import { addLimit, changeLimit, type LimitBody, type LimitMeasure } from '@/api/limits'
import { FormError } from '@/auth/layout'
import { Choice } from '@/components/form'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Sheet, SheetContent, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { isProduction } from '@/routes/apps/env-switch'
import { useCurrentWorkspace } from '@/workspace'

/** What the form starts with. */
export type LimitDraft = {
	/** Set when changing a limit that exists. */
	id?: string
	environmentId: string
	serviceId: string | null
	measure: LimitMeasure
	direction: 'above' | 'below'
	value: string
	minutes: string
	level: 'today' | 'wake'
}

/** What a measure is called in the sentence, and how its value is written. */
const MEASURES: Record<LimitMeasure, { noun: string; pick: string; unit: string }> = {
	requests: { noun: 'requests a minute', pick: 'Requests a minute', unit: '' },
	response_ms: { noun: 'response time', pick: 'Response time (half answer within)', unit: 'ms' },
	errors_pct: { noun: 'errors', pick: 'Errors (share of requests)', unit: '% of requests' },
	cpu_pct: { noun: 'CPU', pick: 'CPU (share of its part)', unit: '%' },
	mem_pct: { noun: 'memory', pick: 'Memory (share of its limit)', unit: '% of its limit' },
}

const PART_MEASURES: LimitMeasure[] = ['cpu_pct', 'mem_pct']

/** A limit's draft with nothing chosen yet: the app's first copy, requests above, 5 minutes. */
export function emptyLimit(p: Project, environmentId?: string): LimitDraft {
	return {
		environmentId: environmentId ?? p.environments[0]?.id ?? '',
		serviceId: null,
		measure: 'requests',
		direction: 'above',
		value: '',
		minutes: '5',
		level: 'today',
	}
}

function LimitForm({ p, draft, onDone }: { p: Project; draft: LimitDraft; onDone: () => void }) {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const [f, setF] = useState(draft)
	const [error, setError] = useState('')
	const [busy, setBusy] = useState(false)
	const env = p.environments.find((e) => e.id === f.environmentId)
	const needsPart = PART_MEASURES.includes(f.measure)
	const part = env?.services.find((s) => s.id === f.serviceId) ?? env?.services[0]
	const m = MEASURES[f.measure]
	const where = env && !isProduction(env) ? ` on ${env.name}` : ''
	const subject = `${p.name}'s ${needsPart && part ? `${part.name} ` : ''}${m.noun}${where}`
	const set = <K extends keyof LimitDraft>(k: K, v: LimitDraft[K]) => setF((x) => ({ ...x, [k]: v }))

	async function submit(e: FormEvent) {
		e.preventDefault()
		setError('')
		const value = Number(f.value)
		const minutes = Number(f.minutes)
		if (!f.value.trim() || !Number.isFinite(value) || value <= 0) return setError('Give a limit above zero.')
		if (!Number.isInteger(minutes) || minutes < 1 || minutes > 60)
			return setError('Choose how many minutes, from 1 to 60.')
		const body: LimitBody = {
			environmentId: f.environmentId,
			serviceId: needsPart ? (part?.id ?? null) : null,
			measure: f.measure,
			direction: f.direction,
			value,
			minutes,
			level: f.level,
		}
		setBusy(true)
		try {
			if (f.id) await changeLimit(w.id, p.id, f.id, body)
			else await addLimit(w.id, p.id, body)
			await qc.invalidateQueries({ queryKey: ['projects', w.id, p.id, 'limits'] })
			toast.success(f.id ? 'Limit changed' : 'Limit added', {
				description: `${subject} goes ${f.direction} ${value} for ${minutes} minutes.`,
			})
			onDone()
		} catch (x) {
			setError(x instanceof Error ? x.message : String(x))
		} finally {
			setBusy(false)
		}
	}

	return (
		<form className="grid gap-4" onSubmit={submit}>
			<div className="grid gap-3 sm:grid-cols-2">
				<Choice
					label="Watch"
					value={f.measure}
					onChange={(v) => set('measure', v as LimitMeasure)}
					options={(Object.keys(MEASURES) as LimitMeasure[]).map((k) => [k, MEASURES[k].pick])}
				/>
				{p.environments.length > 1 && (
					<Choice
						label="Copy"
						value={f.environmentId}
						onChange={(v) => setF((x) => ({ ...x, environmentId: v, serviceId: null }))}
						options={p.environments.map((e) => [e.id, e.name])}
					/>
				)}
				{needsPart && env && (
					<Choice
						label="Part"
						value={part?.id ?? ''}
						onChange={(v) => set('serviceId', v)}
						options={env.services.map((s) => [s.id, s.name])}
					/>
				)}
			</div>
			<div className="flex flex-wrap items-center gap-2 text-ui">
				<span className="font-medium">Tell me when</span>
				<span>{subject}</span>
				<span>goes</span>
				<select
					aria-label="Above or below"
					value={f.direction}
					onChange={(e) => set('direction', e.target.value as 'above' | 'below')}
					className="h-8 rounded-lg border border-line bg-surface px-2 text-ui"
				>
					<option value="above">above</option>
					<option value="below">below</option>
				</select>
				<Input
					aria-label="Limit"
					inputMode="decimal"
					className="w-24"
					value={f.value}
					onChange={(e) => set('value', e.target.value)}
				/>
				{m.unit && <span className="text-ink-3">{m.unit}</span>}
				<span>for</span>
				<Input
					aria-label="Minutes"
					inputMode="numeric"
					className="w-16"
					value={f.minutes}
					onChange={(e) => set('minutes', e.target.value)}
				/>
				<span>minutes.</span>
			</div>
			<Choice
				label="How loud"
				value={f.level}
				onChange={(v) => set('level', v as 'today' | 'wake')}
				options={[
					['today', 'Tell me today'],
					['wake', 'Wake me'],
				]}
			/>
			<p className="text-note text-ink-3">
				It says so once it has been past the limit for all of those minutes, and again when it is back under
				for 5.
			</p>
			{error && <FormError>{error}</FormError>}
			<div className="flex gap-2">
				<Button type="submit" disabled={busy}>
					{f.id ? 'Save the change' : 'Save'}
				</Button>
				<Button type="button" variant="ghost" onClick={onDone}>
					Cancel
				</Button>
			</div>
		</form>
	)
}

/** The side panel. Closed when draft is null; Cancel leaves nothing behind. */
export function LimitSheet({
	p,
	draft,
	onClose,
}: {
	p: Project
	draft: LimitDraft | null
	onClose: () => void
}) {
	return (
		<Sheet open={draft !== null} onOpenChange={(o) => !o && onClose()}>
			<SheetContent side="right" className="w-full overflow-y-auto sm:max-w-2xl">
				<SheetHeader>
					<SheetTitle>{draft?.id ? 'Change a limit' : 'Add a limit'}</SheetTitle>
				</SheetHeader>
				<div className="px-4 pb-6">{draft && <LimitForm p={p} draft={draft} onDone={onClose} />}</div>
			</SheetContent>
		</Sheet>
	)
}
