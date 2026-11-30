// The part picker (redesign/v6/views/partpick.js; the second versions of
// Variables, Deployments and Logs). Up to five parts: a row of buttons, Every
// part first. More than five: one Part menu, Every part (N) first, then the
// parts grouped Runs its code and Keeps its data. An optional count sits beside
// each part (errors, on Logs); a zero count is not shown.
import type { ReactNode } from 'react'
import { Seg } from '@/components/seg'

/** The value that means every part. */
export const EVERY_PART = 'all'

/** Up to this many parts get a row of buttons; more get one menu. */
export const PART_ROW_MAX = 5

/** A part to pick: its id, its name, and whether it runs code (a web, worker
 * or job) rather than keeping data (a database, Redis, files). */
export type PickPart = { id: string; name: string; runsCode: boolean }

/**
 * The drawing's order: the parts that run code first, then the ones that keep
 * data, each by name (#1032). The server lists parts by id, which reads as noise.
 */
export function orderParts(parts: PickPart[]): PickPart[] {
	const byName = (a: PickPart, b: PickPart) => a.name.localeCompare(b.name)
	return [...parts.filter((p) => p.runsCode).sort(byName), ...parts.filter((p) => !p.runsCode).sort(byName)]
}

/** The picker: the value is EVERY_PART or a part's id. */
export function PartPick({
	label = 'Part',
	parts,
	value,
	onChange,
	counts = {},
	everyLabel = 'Every part',
}: {
	label?: string
	parts: PickPart[]
	value: string
	onChange: (v: string) => void
	/** Shown beside each part's name when above zero, e.g. { telema: 3 }. */
	counts?: Record<string, number>
	/** What the first choice is called: "Every part", or "The app" on Settings. */
	everyLabel?: string
}) {
	if (parts.length <= PART_ROW_MAX) {
		const options: [string, ReactNode][] = [
			[EVERY_PART, everyLabel],
			...parts.map((p): [string, ReactNode] => [
				p.id,
				counts[p.id] ? (
					<>
						{p.name} <span className="text-ink-3">· {counts[p.id]}</span>
					</>
				) : (
					p.name
				),
			]),
		]
		return <Seg label={label} value={value} options={options} onChange={onChange} small />
	}

	const code = parts.filter((p) => p.runsCode)
	const data = parts.filter((p) => !p.runsCode)
	const option = (p: PickPart) => (
		<option key={p.id} value={p.id}>
			{counts[p.id] ? `${p.name} · ${counts[p.id]}` : p.name}
		</option>
	)
	return (
		<label className="inline-flex items-center gap-2 text-note text-ink-2">
			<span>{label}</span>
			<select
				aria-label={label}
				value={value}
				onChange={(e) => onChange(e.target.value)}
				className="h-8 min-w-50 rounded-lg border border-line bg-surface px-2 text-ui text-ink"
			>
				<option value={EVERY_PART}>
					{everyLabel === 'Every part' ? `Every part (${parts.length})` : everyLabel}
				</option>
				{code.length > 0 && <optgroup label="Runs its code">{code.map(option)}</optgroup>}
				{data.length > 0 && <optgroup label="Keeps its data">{data.map(option)}</optgroup>}
			</select>
		</label>
	)
}
