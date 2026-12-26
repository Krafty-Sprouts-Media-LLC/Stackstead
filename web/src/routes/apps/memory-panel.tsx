// Give it more memory (redesign/app-settings memTask47, #2463): which part, how much, and how full it
// would be, in one side panel. The amounts are the memory setting's own, and saving is that
// setting's, so the panel and the setting can never disagree. The steps start just above what the
// part uses, so a small part moves in small steps.
// Tokens only: src/test/drift.test.ts holds this file to it.
import { useEffect, useState } from 'react'
import type { MapPart } from '@/api/app-map'
import { Glyph } from '@/components/glyph'
import { StateBadge } from '@/components/panel'
import { SidePanel } from '@/components/side-panel'
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'
import { fmt } from '@/routes/apps/parts-map'
import { type Line, putLine } from '@/routes/settings/engine'

const MB = 1024 ** 2

/** A part and its memory setting; the setting's values are in MB, 0 for no limit. */
export interface MemoryOf {
	part: MapPart
	line: Line
}

/** The sizes offered: a little above what it uses at least, and what it has now. */
export function sizesFor(m: MemoryOf): number[] {
	const now = Number(m.line.value ?? 0)
	return (m.line.opts ?? [])
		.map(([v]) => Number(v))
		.filter((v) => v > 0 && (v === now || v * MB >= m.part.memBytes * 1.15))
		.sort((a, b) => a - b)
}

/** What is suggested: the first size above now that it would fill by less than 60%. */
export function suggested(m: MemoryOf): number {
	const now = Number(m.line.value ?? 0)
	const above = sizesFor(m).filter((v) => v > now)
	return above.find((v) => m.part.memBytes / (v * MB) < 0.6) ?? above[above.length - 1] ?? now
}

const share = (part: MapPart, mb: number) => Math.round((part.memBytes / (mb * MB)) * 100)

export function MemoryPanel({
	app,
	of,
	first,
	open,
	onOpenChange,
}: {
	app: string
	of: MemoryOf[]
	/** The part chosen on the page; without one, the fullest. */
	first?: string
	open: boolean
	onOpenChange: (o: boolean) => void
}) {
	const fullest = [...of].sort(
		(a, b) =>
			b.part.memBytes / (b.part.limitBytes || Infinity) - a.part.memBytes / (a.part.limitBytes || Infinity),
	)[0]
	const start = of.find((m) => m.part.id === first) ?? fullest
	const [id, setId] = useState(start?.part.id)
	const [to, setTo] = useState(0)
	const [busy, setBusy] = useState(false)
	const m = of.find((x) => x.part.id === id) ?? start
	const want = m ? suggested(m) : 0
	// Opened again, or for another part, it starts from what is suggested for that part.
	// biome-ignore lint/correctness/useExhaustiveDependencies: only when it opens or the part changes.
	useEffect(() => {
		if (open) setId(start?.part.id)
	}, [open, first])
	// biome-ignore lint/correctness/useExhaustiveDependencies: see above.
	useEffect(() => {
		setTo(want)
	}, [open, m?.part.id])
	if (!m) return null
	const now = Number(m.line.value ?? 0)
	const sizes = sizesFor(m)
	const i = sizes.indexOf(to)
	const full = to ? share(m.part, to) : 0
	const deploys = m.line.apply === 'deploy'
	return (
		<SidePanel
			open={open}
			onOpenChange={onOpenChange}
			icon="chart"
			context={app}
			title="Give it more memory"
			footer={
				<>
					<Button variant="outline" onClick={() => onOpenChange(false)}>
						Cancel
					</Button>
					<Button
						disabled={busy || !to || to === now || !!m.line.readonly}
						onClick={async () => {
							setBusy(true)
							const ok = await putLine(m.line, to)
							setBusy(false)
							if (ok) onOpenChange(false)
						}}
					>
						<Glyph name="check" size="sm" />
						Set it to {fmt(to * MB)}
					</Button>
				</>
			}
		>
			{of.length > 1 && (
				<fieldset className="mb-6">
					<legend className="mb-2 font-name">Which part?</legend>
					<div className="overflow-hidden rounded-11 border border-line-strong">
						{of.map((x) => (
							<label
								key={x.part.id}
								className="flex cursor-pointer items-center gap-2.75 border-line px-3.25 py-2.25 not-first:border-t has-checked:bg-brand-soft"
							>
								<input
									type="radio"
									name="memory-part"
									checked={x.part.id === m.part.id}
									onChange={() => setId(x.part.id)}
									className="size-4 shrink-0 accent-brand"
								/>
								<span className="min-w-0 flex-1">
									<b className="block font-name wrap-anywhere">{x.part.name}</b>
									<small className="text-fine text-ink-3">
										Uses {fmt(x.part.memBytes)}
										{x.part.limitBytes ? ` of ${fmt(x.part.limitBytes)}` : ', no limit'}
									</small>
								</span>
								{!!x.part.limitBytes && x.part.memBytes / x.part.limitBytes > 0.85 && (
									<StateBadge tone="warn">Nearly full</StateBadge>
								)}
							</label>
						))}
					</div>
				</fieldset>
			)}
			<div className="flex items-center justify-between gap-3.5">
				<div className="min-w-0">
					<b className="block font-name wrap-anywhere">{m.part.name} may use</b>
					<small className="text-fine text-ink-3">
						{to === now ? 'As it is now' : `Now ${now ? fmt(now * MB) : 'no limit'}`}
					</small>
				</div>
				{/* biome-ignore lint/a11y/useSemanticElements: two buttons around a value, not a form. */}
				<div
					role="group"
					aria-label="Memory"
					className="flex shrink-0 items-center overflow-hidden rounded-10 border border-line-strong"
				>
					<Button
						variant="ghost"
						aria-label="Less"
						disabled={i <= 0}
						onClick={() => setTo(sizes[i - 1])}
						className="rounded-none text-brand"
					>
						<Glyph name="minus" size="sm" />
					</Button>
					<output aria-live="polite" className="min-w-19 text-center font-semibold tabular-nums">
						{fmt(to * MB)}
					</output>
					<Button
						variant="ghost"
						aria-label="More"
						disabled={i < 0 || i >= sizes.length - 1}
						onClick={() => setTo(sizes[i + 1])}
						className="rounded-none text-brand"
					>
						<Glyph name="plus" size="sm" />
					</Button>
				</div>
			</div>
			<div
				role="img"
				aria-label={`${full}% used`}
				className="mt-3.5 h-1.5 overflow-hidden rounded-full bg-fill-2"
			>
				<i
					className={cn('block h-full rounded-full', full > 85 ? 'bg-warn' : 'bg-brand')}
					style={{ width: `${Math.min(100, full)}%` }}
				/>
			</div>
			<p className="mt-2 flex flex-wrap justify-between gap-2 text-note text-ink-2">
				<span>
					Uses {fmt(m.part.memBytes)}, {full}% of it
				</span>
				{to === want ? (
					<span className="font-medium text-ok-ink">Suggested</span>
				) : (
					<button
						type="button"
						onClick={() => setTo(want)}
						className="font-medium text-brand hover:underline"
					>
						Use the suggested {fmt(want * MB)}
					</button>
				)}
			</p>
			<p className="mt-3.5 text-note text-ink-3">
				{m.line.readonly
					? m.line.readonly
					: to === now
						? 'Nothing changes yet.'
						: deploys
							? `${m.part.name} gets it with the next deploy. Its files and data stay.`
							: `${m.part.name} restarts once. Its data stays.`}
			</p>
		</SidePanel>
	)
}
