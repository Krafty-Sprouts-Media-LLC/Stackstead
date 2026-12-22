// v6's settings engine (redesign/v6 settings.js, settingsPane): every setting
// is a line of data, drawn the same way on every Settings page (the
// workspace's, an app's, a server's, the control server's). A line is a label,
// an ⓘ (its tip, its default and when it applies), a dot and Reset when it
// differs from its default, and its control. Above the sections: Find a
// setting and Only what I changed. A line the server cannot do yet is shown
// greyed and marked Coming soon (the owner's ruling, 2026-11-23).
import { SearchIcon } from 'lucide-react'
import { type ComponentType, type ReactNode, useId, useState } from 'react'
import { toast } from 'sonner'
import { Glyph, type GlyphName } from '@/components/glyph'
import { InfoHint } from '@/components/hint'
import { Go } from '@/components/link'
import { Seg } from '@/components/seg'
import { Tag } from '@/components/tag'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { cn } from '@/lib/utils'

type Value = string | number | boolean

/** When a change takes effect. */
export type Apply = 'now' | 'restart' | 'deploy'

/** One setting. */
export interface Line {
	/** Unique in its page. */
	k: string
	label: string
	/** One or two plain sentences for the ⓘ. */
	tip?: string
	type: 'switch' | 'pick' | 'number' | 'text' | 'action' | 'info' | 'custom'
	/** The value now (switch, pick, number, text). */
	value?: Value
	/** The default, when there is one: a line that differs shows a dot and Reset. */
	def?: Value
	/** For pick: [value, label] pairs, only what can apply. */
	opts?: [Value, string][]
	apply?: Apply
	mono?: boolean
	/** How a text value reads in the line, when it is long; the whole value stays in its title and in the editor. */
	shown?: (v: string) => string
	/** Shown for an empty text value. */
	empty?: string
	min?: number
	max?: number
	/** For action: the button's word. */
	cta?: string
	danger?: boolean
	/** For info: what it says. Keep it short, a figure or a few words (#1808); an explanation goes in `note`. */
	text?: ReactNode
	/** An explanation, drawn under the label at the row's full width, so it never shares the label's line or the value's (#1808). */
	note?: ReactNode
	/** A second line under its name (V7 .sline .sh), such as where a value comes from. */
	hint?: ReactNode
	/** Move the value down when it needs more room than the label can spare. */
	wrapValue?: boolean
	/** For custom: the right-hand side. */
	render?: () => ReactNode
	/** Drawn after the control, such as a button that opens a side panel. */
	after?: () => ReactNode
	/** Not working yet: the work that turns it on. The line is greyed and marked Coming soon. */
	soon?: string
	/** The person may see it but not change it; the reason shows in the ⓘ. */
	readonly?: string
	/** Saves a new value; throws to refuse it. */
	save?: (v: Value) => Promise<unknown>
	/** For action. */
	run?: () => void
	/** Whose setting it is, when the page holds several things' settings (a part's name):
	 * the toast says "Web · Start command", so a part's change is named for its part. */
	scope?: string
}

/** A section of a Settings page. */
export interface SettingsSection {
	id: string
	name: string
	icon: ComponentType<{ className?: string }>
	/** The drawing's glyph for it on V7's flat group list (redesign/v7 settings.js SETTINGS icon). */
	glyph?: GlyphName
	lines?: Line[]
	/** Context shown below the lines when the group is unfiltered. */
	details?: ReactNode
	/** The one line under its heading (V7's Settings). */
	tip?: string
	/** Whose group it is, said muted before its name when every thing's groups show at once (V7's Settings). */
	whose?: string
	/** A section that is not lines (People): shown when it is the section open, never in a search. */
	custom?: ReactNode
	/** A custom section that draws its own heading. */
	bare?: boolean
	/** Other headings a custom section's own parts carry; the group's heading already says them. */
	alias?: string[]
	danger?: boolean
}

/** Whether a line differs from its default: it shows a dot and counts under Only what I changed. */
export const changed = (l: Line) =>
	!l.soon && ['switch', 'pick', 'number', 'text'].includes(l.type) && l.def !== undefined && l.value !== l.def

function labelOf(l: Line, v: Value | undefined): string {
	if (l.type === 'switch') return v ? 'On' : 'Off'
	if (l.type === 'pick') return l.opts?.find((o) => o[0] === v)?.[1] ?? String(v)
	if (v === '' || v == null) return l.empty ?? 'Empty'
	return String(v)
}

const APPLY: Record<Apply, string> = {
	now: 'Applies at once',
	restart: 'Applies with a restart of that part, no deploy',
	deploy: 'Waits for the next deploy, with the other changes',
}

function tipOf(l: Line): string | undefined {
	// As drawn (redesign/v7 settings.js sLine): a line without words of its own has no ⓘ,
	// unless it says why it cannot be changed or is coming.
	if (!l.tip && !l.readonly && !l.soon) return undefined
	const parts = [l.tip]
	if (l.def !== undefined && l.type !== 'action' && l.type !== 'info')
		parts.push(`Default: ${labelOf(l, l.def)}.`)
	if (l.apply) parts.push(`${APPLY[l.apply]}.`)
	if (l.soon) parts.push(`Coming soon: ${l.soon}`)
	if (l.readonly) parts.push(l.readonly)
	const text = parts.filter(Boolean).join(' ')
	return text || undefined
}

async function put(l: Line, v: Value) {
	if (!l.save || v === l.value) return
	try {
		await l.save(v)
		toast.success(`${l.scope ? `${l.scope} · ` : ''}${l.label}: ${labelOf(l, v)}`, {
			description: l.apply === 'deploy' ? 'Waits for the next deploy.' : 'Saved. Applies at once.',
		})
	} catch (e) {
		toast.error(`${l.scope ? `${l.scope} · ` : ''}${l.label} was not saved`, {
			description: e instanceof Error ? e.message : String(e),
		})
	}
}

function TextControl({ l, describedBy }: { l: Line; describedBy?: string }) {
	const [editing, setEditing] = useState(false)
	const [draft, setDraft] = useState(String(l.value ?? ''))
	const [busy, setBusy] = useState(false)
	if (editing)
		return (
			<form
				className="flex min-w-0 flex-wrap items-center gap-1.5"
				onSubmit={async (e) => {
					e.preventDefault()
					setBusy(true)
					await put(l, draft.trim())
					setBusy(false)
					setEditing(false)
				}}
			>
				<Input
					// biome-ignore lint/a11y/noAutofocus: Change opens the field for typing.
					autoFocus
					aria-label={l.label}
					aria-describedby={describedBy}
					value={draft}
					onChange={(e) => setDraft(e.target.value)}
					className={cn('h-8 w-60 max-w-full', l.mono && 'font-mono')}
				/>
				<Button size="sm" type="submit" disabled={busy}>
					Save
				</Button>
				<Button size="sm" variant="ghost" type="button" onClick={() => setEditing(false)}>
					Cancel
				</Button>
			</form>
		)
	const v = String(l.value ?? '')
	return (
		<span className="flex min-w-0 items-center gap-3">
			<span
				className={cn(
					'min-w-0 max-w-85 truncate font-medium',
					l.mono && 'font-mono text-mono',
					!v && 'text-ink-3',
				)}
				title={v && l.shown && l.shown(v) !== v ? v : undefined}
			>
				{v ? (l.shown?.(v) ?? v) : l.empty || 'Empty'}
			</span>
			{l.save && !l.readonly && (
				<button
					type="button"
					className="shrink-0 text-note font-medium text-brand underline-offset-3 hover:underline"
					aria-label={`Change ${l.label}`}
					aria-describedby={describedBy}
					onClick={() => {
						setDraft(v)
						setEditing(true)
					}}
				>
					Change
				</button>
			)}
		</span>
	)
}

function Control({ l, describedBy }: { l: Line; describedBy?: string }) {
	if (l.soon)
		return (
			<span className="flex items-center gap-2 text-ink-3">
				{l.type === 'info' ? l.text : l.value !== undefined ? labelOf(l, l.value) : null}
				<Tag>Coming soon</Tag>
			</span>
		)
	const off = !!l.readonly || !l.save
	switch (l.type) {
		case 'switch':
			if (off) return <span>{l.value ? 'On' : 'Off'}</span>
			return (
				<Switch
					aria-label={l.label}
					aria-describedby={describedBy}
					checked={!!l.value}
					disabled={off}
					onCheckedChange={(on: boolean) => void put(l, on)}
				/>
			)
		case 'pick': {
			const opts = l.opts ?? []
			const short = opts.length <= 4 && opts.every((o) => o[1].length <= 13)
			if (off) return <span>{labelOf(l, l.value)}</span>
			if (short)
				return (
					<Seg
						label={l.label}
						small
						value={String(l.value)}
						options={opts.map((o) => [String(o[0]), o[1]] as [string, string])}
						onChange={(s) => {
							const o = opts.find((x) => String(x[0]) === s)
							if (o) void put(l, o[0])
						}}
					/>
				)
			return (
				<select
					aria-label={l.label}
					aria-describedby={describedBy}
					value={String(l.value)}
					onChange={(e) => {
						const o = opts.find((x) => String(x[0]) === e.target.value)
						if (o) void put(l, o[0])
					}}
					className="h-8 max-w-full rounded-lg border border-line bg-surface px-2 text-ui"
				>
					{opts.map(([v, name]) => (
						<option key={String(v)} value={String(v)}>
							{name}
						</option>
					))}
				</select>
			)
		}
		case 'number': {
			const n = Number(l.value ?? 0)
			const min = l.min ?? 0
			const max = l.max ?? 99
			if (off) return <span className="tabular-nums">{n}</span>
			return (
				<span data-v7="s7-stepper" className="inline-flex items-center gap-0.5">
					<Button
						size="icon-sm"
						variant="ghost"
						aria-label={`Fewer: ${l.label}`}
						aria-describedby={describedBy}
						disabled={n <= min}
						onClick={() => void put(l, n - 1)}
					>
						<Glyph name="minus" />
					</Button>
					<b className="min-w-8.5 text-center font-semibold tabular-nums">{n}</b>
					<Button
						size="icon-sm"
						variant="ghost"
						aria-label={`More: ${l.label}`}
						aria-describedby={describedBy}
						disabled={n >= max}
						onClick={() => void put(l, n + 1)}
					>
						<Glyph name="plus" />
					</Button>
				</span>
			)
		}
		case 'text':
			return <TextControl l={l} describedBy={describedBy} />
		case 'action':
			return (
				<Button
					size="sm"
					variant={l.danger ? 'destructive' : 'outline'}
					className={l.danger ? 'bg-surface' : undefined}
					aria-describedby={describedBy}
					disabled={!!l.readonly || !l.run}
					onClick={l.run}
				>
					{l.cta}
				</Button>
			)
		case 'info':
			return <span className="text-right max-page:text-left">{l.text}</span>
		case 'custom':
			return <>{l.render?.()}</>
	}
}

/** A row in a line's shape that is not a setting (V7 .sline): a name and ⓘ with an optional second line on the left, what the row holds on the right. */
export function LineRow({
	label,
	tip,
	sub,
	children,
	className,
	wrapValue = false,
	beside = false,
}: {
	label: ReactNode
	tip?: string
	sub?: ReactNode
	children?: ReactNode
	className?: string
	wrapValue?: boolean
	/** Keep the value beside the label on a phone too: for a small control such as a row's menu (#1779). */
	beside?: boolean
}) {
	return (
		<div
			data-line=""
			className={cn(
				'flex min-h-13 items-center justify-between gap-4.5 border-line py-2 not-first:border-t',
				!beside && 'max-page:flex-wrap',
				wrapValue && 'flex-wrap',
				className,
			)}
		>
			<span className={cn('min-w-0', wrapValue ? 'flex-auto' : 'flex-1')}>
				<span className="inline-flex items-center gap-1.5">
					<span className="min-w-0 break-words">{label}</span>
					{tip && <InfoHint text={tip} />}
				</span>
				{sub && (
					<span data-v7="s7-sh" className="block text-note leading-sh text-ink-3">
						{sub}
					</span>
				)}
			</span>
			{children && (
				<span
					className={cn(
						'flex min-w-0 flex-wrap items-center justify-end gap-2.5',
						beside ? 'shrink-0' : 'max-page:w-full max-page:justify-start',
					)}
				>
					{children}
				</span>
			)}
		</div>
	)
}

/** One line of a section. */
export function SettingLine({ l }: { l: Line }) {
	const tip = tipOf(l)
	const dirty = changed(l)
	const noteId = useId()
	return (
		<div
			id={`set-${l.k}`}
			data-line=""
			className={cn(
				'flex min-h-13 items-center justify-between max-page:gap-y-1.5 border-line py-2 not-first:border-t max-page:flex-wrap',
				// A note sits close under its row (#1808); the row's own gap stays 18 px sideways.
				l.note ? 'gap-x-4.5 gap-y-1' : 'gap-4.5',
				(l.wrapValue || l.note) && 'flex-wrap',
				l.soon && 'opacity-60',
			)}
		>
			<span
				className={cn(
					'min-w-0',
					l.wrapValue ? 'flex-auto' : 'flex-1',
					// A long info text must not squeeze its label to nothing (#1808).
					l.type === 'info' && 'min-w-2/5 max-page:min-w-0',
				)}
			>
				<span className="inline-flex items-center gap-1.5">
					<span className="min-w-0 break-words">{l.label}</span>
					{tip && <InfoHint text={tip} />}
					{dirty && (
						<span
							role="img"
							aria-label="Changed from the default"
							title="Changed from the default"
							className="size-1.5 shrink-0 rounded-dot bg-brand"
						/>
					)}
				</span>
				{l.hint && (
					<span data-v7="s7-sh" className="block text-note leading-sh text-ink-3">
						{l.hint}
					</span>
				)}
			</span>
			<span
				className={cn(
					'flex min-w-0 flex-wrap items-center justify-end gap-2.5 max-page:w-full max-page:justify-start',
				)}
			>
				{dirty && l.save && !l.readonly && l.def !== undefined && (
					<button
						type="button"
						className="text-note text-ink-2 underline-offset-2 hover:underline"
						onClick={() => void put(l, l.def as Value)}
					>
						Reset
					</button>
				)}
				<Control l={l} describedBy={l.note ? noteId : undefined} />
				{l.after?.()}
			</span>
			{l.note && (
				<span
					id={noteId}
					data-v7="s7-note"
					className="block w-full basis-full text-note leading-sh text-ink-3"
				>
					{l.note}
				</span>
			)}
		</div>
	)
}

/** A Settings page: Find a setting, Only what I changed, the sections beside the lines. */
export function SettingsPane({
	sections,
	current,
	hrefFor,
	top,
	intro,
	everywhere,
}: {
	sections: SettingsSection[]
	current: string
	hrefFor: (id: string) => string
	/** A control before Find a setting, such as an app's part picker. */
	top?: ReactNode
	/** A line under the controls, shown when one section is open (not while searching). */
	intro?: ReactNode
	/** Every section of everything this page covers, each already named for whose it is
	 * ("Web · Health & restarts"): what Find a setting and Only what I changed look through. */
	everywhere?: SettingsSection[]
}) {
	const [q, setQ] = useState('')
	const [only, setOnly] = useState(false)
	const onlyId = useId()
	const find = q.trim().toLowerCase()
	const wide = !!find || only
	const cur = sections.find((s) => s.id === current) ?? sections[0]
	const reach = everywhere ?? sections
	const total = reach.reduce((n, s) => n + (s.lines ?? []).filter(changed).length, 0)
	const shown = wide ? reach : [cur]

	const body = shown
		.map((sec) => {
			if (sec.custom && !wide) return { sec, lines: null }
			let ls = sec.lines ?? []
			if (find) ls = ls.filter((l) => `${l.label} ${l.tip ?? ''} ${sec.name}`.toLowerCase().includes(find))
			if (only) ls = ls.filter(changed)
			return { sec, lines: ls }
		})
		.filter((x) => x.lines === null || x.lines.length > 0)

	return (
		<div>
			<div className="flex flex-wrap items-center gap-x-5.5 gap-y-3.5">
				{top}
				<div className="relative w-full sm:w-75">
					<SearchIcon
						className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-ink-3"
						aria-hidden="true"
					/>
					<Input
						value={q}
						onChange={(e) => setQ(e.target.value)}
						placeholder="Find a setting"
						aria-label="Find a setting"
						className="h-9 pl-8.5"
					/>
				</div>
				<span className="flex items-center gap-2.5 text-ui text-ink-2">
					<Switch id={onlyId} checked={only} onCheckedChange={(on: boolean) => setOnly(on)} />
					<label htmlFor={onlyId}>Only what I changed</label>
					{total > 0 && <Tag className="bg-brand-soft text-brand">{total}</Tag>}
				</span>
			</div>
			{!wide && intro}
			<div className="mt-5.5 flex flex-col gap-4 lg:flex-row lg:gap-10">
				<nav
					aria-label="Sections"
					className={cn(
						'flex shrink-0 gap-0.5 overflow-x-auto max-lg:border-b max-lg:border-line max-lg:pb-2 lg:sticky lg:top-3 lg:grid lg:w-50 lg:grid-cols-1 lg:content-start lg:self-start',
						wide && 'opacity-45',
					)}
				>
					{sections.map((s) => {
						const Icon = s.icon
						const n = (s.lines ?? []).filter(changed).length
						return (
							<Go
								key={s.id}
								href={hrefFor(s.id)}
								aria-current={!wide && s.id === cur.id ? 'page' : undefined}
								onClick={() => {
									setQ('')
									setOnly(false)
								}}
								className={cn(
									'group flex h-8 shrink-0 items-center gap-2.25 rounded-lg px-2.5 text-ui whitespace-nowrap text-ink-2 transition-colors hover:bg-fill hover:text-ink current:bg-fill current:font-medium current:text-ink',
									s.danger && 'text-err-ink current:text-err-ink',
								)}
							>
								<Icon
									className={cn(
										'size-4 text-ink-3 group-current:text-brand',
										s.danger && 'text-err-ink group-current:text-err-ink',
									)}
								/>
								<span className="min-w-0 truncate">{s.name}</span>
								{n > 0 && (
									<span
										role="img"
										aria-label={`${n} changed`}
										className="ml-auto size-1.5 shrink-0 rounded-full bg-brand"
									/>
								)}
							</Go>
						)
					})}
				</nav>
				<div className="min-w-0 flex-1 lg:max-w-175">
					{body.length === 0 ? (
						<p className="text-ink-2">
							{only && !find ? 'Everything here is still on its default.' : 'No setting called that.'}
						</p>
					) : (
						body.map(({ sec, lines }) => (
							<section
								key={sec.id}
								// A bare section's own component names its region.
								aria-label={sec.bare && lines === null ? undefined : sec.name}
								className="mb-8.5 last:mb-0"
							>
								{!(sec.bare && lines === null) && (
									<h2
										className={cn(
											'mb-1 flex items-center gap-1.75 text-h2 font-semibold tracking-h2',
											sec.danger && 'text-err-ink',
										)}
									>
										{sec.name}
									</h2>
								)}
								{lines === null ? (
									sec.custom
								) : (
									<div>
										{lines.map((l) => (
											<SettingLine key={l.k} l={l} />
										))}
									</div>
								)}
							</section>
						))
					)}
				</div>
			</div>
		</div>
	)
}
