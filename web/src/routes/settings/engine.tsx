// The settings engine: every setting is a line of data, drawn the same way on every Settings page
// (the workspace's, an app's, a server's, the control server's; settings-pane.tsx). A line, as v10
// draws it (redesign/v10 preferences.js field82, interiors.css .field82): its name, an ⓘ with its
// default and when it applies, a chip when a change waits, one or two plain sentences under it, and
// its control, with Reset when it differs from its default. A line the server cannot do yet is
// marked Coming soon, and the Settings pages leave it out.
import { type ComponentType, createContext, type ReactNode, useContext, useId, useState } from 'react'
import { toast } from 'sonner'
import { Glyph, type GlyphName } from '@/components/glyph'
import { InfoHint } from '@/components/hint'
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
	/** One or two plain sentences under its name; in the ⓘ when the line has a `hint`. */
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
	/** A text that cannot be left empty, in a group drawn as a form. */
	required?: boolean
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
	/** Said under its name in place of `tip`, such as where a value comes from. */
	hint?: ReactNode
	/** The names developers know it by: found by the search, and said on a line for experts. */
	also?: string
	/** Folded under "for experts" on an app's Settings (settings-board.tsx). */
	expert?: boolean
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
	/** The drawing's glyph for it on V7's flat group list (redesign/v10 SETTINGS icon). */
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
	/** A custom section that is a page of its own: its name is the page's heading, with no card around it and nothing beside it. */
	page?: boolean
	/** Other headings a custom section's own parts carry; the group's heading already says them. */
	alias?: string[]
	danger?: boolean
	/** Danger zone's own sentence, instead of the general one: what it is about. */
	caution?: ReactNode
	/** The card's heading, when it says more than the group's name (redesign/v10: General is "App identity"). */
	heading?: string
	/** The card's icon, when it is not the group's. */
	headGlyph?: GlyphName
	/** Its text lines are one form with one Save (redesign/v10 edit82). */
	form?: boolean
}

/** Whether a line differs from its default: it shows a dot and counts under Changed only. */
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

/** What the ⓘ says: what a `hint` took the place of, the default, and when a change applies. */
function tipOf(l: Line): string | undefined {
	const parts = [l.hint ? l.tip : undefined]
	const set = !['action', 'info', 'custom'].includes(l.type)
	if (set && l.def !== undefined) parts.push(`Default: ${labelOf(l, l.def)}.`)
	if (l.apply && !l.readonly) parts.push(`${APPLY[l.apply]}.`)
	if (l.soon) parts.push(`Coming soon: ${l.soon}`)
	if (l.readonly) parts.push(l.readonly)
	const text = parts.filter(Boolean).join(' ')
	return text || undefined
}

/** Saves a line's new value and says so; false when it was refused. */
export async function putLine(l: Line, v: Value): Promise<boolean> {
	if (!l.save || v === l.value) return true
	try {
		await l.save(v)
		toast.success(`${l.scope ? `${l.scope} · ` : ''}${l.label}: ${labelOf(l, v)}`, {
			description: l.apply === 'deploy' ? 'Waits for the next deploy.' : 'Saved. Applies at once.',
		})
		return true
	} catch (e) {
		toast.error(`${l.scope ? `${l.scope} · ` : ''}${l.label} was not saved`, {
			description: e instanceof Error ? e.message : String(e),
		})
		return false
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
					const saved = await putLine(l, draft.trim())
					setBusy(false)
					// Refused, it stays open with what was typed (#2429).
					if (saved) setEditing(false)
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
		<InlineValue
			text={v ? (l.shown?.(v) ?? v) : ''}
			title={v && l.shown && l.shown(v) !== v ? v : undefined}
			label={l.label}
			empty={l.empty || 'Empty'}
			mono={l.mono}
			describedBy={describedBy}
			onChange={
				l.save && !l.readonly
					? () => {
							setDraft(v)
							setEditing(true)
						}
					: undefined
			}
		/>
	)
}

/**
 * A value that opens its own change (redesign/v10 .inline82): the value on a quiet fill with a
 * pencil, or a word when the change is made elsewhere. Without onChange it is only the value.
 */
export function InlineValue({
	text,
	title,
	label,
	mono,
	empty = 'Empty',
	cta = 'Change',
	describedBy,
	onChange,
}: {
	text: string
	/** The whole value, when `text` is short for it. */
	title?: string
	label: string
	mono?: boolean
	empty?: string
	/** The button's word, when it is not Change. */
	cta?: string
	describedBy?: string
	onChange?: () => void
}) {
	const id = useId()
	const value = (
		<span
			id={id}
			title={title}
			className={cn('min-w-0 wrap-anywhere', mono && 'font-mono text-mono', !text && 'text-ink-3')}
		>
			{text || empty}
		</span>
	)
	if (!onChange) return <span className="min-w-0 text-more font-medium">{value}</span>
	return (
		<button
			type="button"
			data-match="inline"
			aria-label={cta === 'Change' ? `Change ${label}` : `${cta}: ${label}`}
			aria-describedby={describedBy ? `${id} ${describedBy}` : id}
			onClick={onChange}
			className="group/inline inline-flex min-h-8 max-w-full min-w-0 items-center gap-2 rounded-7 bg-fill px-2.5 py-1.75 text-left text-more hover:text-brand"
		>
			{value}
			{cta === 'Change' ? (
				<Glyph name="pencil" size="sm" className="shrink-0 text-brand" />
			) : (
				<span className="shrink-0 font-medium text-brand">{cta}</span>
			)}
		</button>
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
					onCheckedChange={(on: boolean) => void putLine(l, on)}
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
							if (o) void putLine(l, o[0])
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
						if (o) void putLine(l, o[0])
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
				<span data-match="s7-stepper" className="inline-flex items-center gap-0.5">
					<Button
						size="icon-sm"
						variant="ghost"
						aria-label={`Fewer: ${l.label}`}
						aria-describedby={describedBy}
						disabled={n <= min}
						onClick={() => void putLine(l, n - 1)}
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
						onClick={() => void putLine(l, n + 1)}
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
			return <span className="text-right wrap-anywhere @max-tool:text-left">{l.text}</span>
		case 'custom':
			return <>{l.render?.()}</>
	}
}

/** Whether rows reach the edges of the card they are in, as the lines between a Settings group's rows do. */
export const RowBleed = createContext(false)

const useRow = (first = false) =>
	cn(
		'border-line py-4.5 text-ui',
		!first && 'not-first:border-t',
		first && 'border-t-0',
		useContext(RowBleed) && '-mx-5.5 px-5.5 max-page:-mx-4 max-page:px-4',
	)

/** The name at a row's left. */
const NAME = 'min-w-0 wrap-anywhere text-more leading-4.5 font-medium'
/** The sentence under it. */
const HELP = 'mt-1 block max-w-help text-fine leading-4.5 text-ink-3'

/** A row in a line's shape that is not a setting: a name and ⓘ with an optional second line on the left, what the row holds on the right. */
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
	const row = useRow()
	return (
		<div
			data-line=""
			data-match="field"
			className={cn(
				'flex items-center justify-between gap-4',
				!beside && '@max-tool:flex-col @max-tool:items-start @max-tool:gap-2.5',
				wrapValue && 'flex-wrap',
				row,
				className,
			)}
		>
			<div className={cn('min-w-0', wrapValue ? 'flex-1 basis-60 @max-tool:basis-auto' : 'flex-1')}>
				<span className="flex min-w-0 items-center gap-1.5">
					<span className={NAME}>{label}</span>
					{tip && sub && <InfoHint text={tip} />}
				</span>
				{(sub || tip) && (
					<span data-match="field-help" className={HELP}>
						{sub ?? tip}
					</span>
				)}
			</div>
			{children && (
				<div
					className={cn(
						'flex min-w-0 flex-wrap items-center justify-end gap-2',
						beside ? 'shrink-0' : '@max-tool:w-full @max-tool:justify-start',
					)}
				>
					{children}
				</div>
			)}
		</div>
	)
}

/** When a change is not at once, said beside the name (redesign/v10 .field82 small). */
const WAITS: Partial<Record<Apply, string>> = { deploy: 'Next deployment', restart: 'Restarts part' }

/** One line of a group. */
export function SettingLine({ l, first }: { l: Line; first?: boolean }) {
	const tip = tipOf(l)
	const dirty = changed(l)
	const noteId = useId()
	const row = useRow(first)
	const help = l.hint ?? l.tip
	const small = l.type === 'switch' && !l.soon
	const waits = l.apply && !l.readonly ? WAITS[l.apply] : undefined
	return (
		<div
			id={`set-${l.k}`}
			data-line=""
			data-match="field"
			className={cn(
				'grid grid-cols-field items-center gap-4',
				small ? '@max-tool:grid-cols-field-sw' : '@max-tool:grid-cols-1 @max-tool:gap-2.5',
				l.soon && 'opacity-60',
				row,
			)}
		>
			<div className="min-w-0">
				<span className="flex min-w-0 flex-wrap items-center gap-x-1.75 gap-y-1">
					<span className={NAME}>{l.label}</span>
					{tip && <InfoHint text={tip} />}
					{waits && (
						<small
							data-match="field-waits"
							className="rounded-5 bg-fill px-1.25 py-0.5 text-kbd-s leading-snug text-ink-2"
						>
							{waits}
						</small>
					)}
					{dirty && (
						<span
							role="img"
							aria-label="Changed from the default"
							title="Changed from the default"
							className="size-1.75 shrink-0 rounded-dot bg-brand"
						/>
					)}
				</span>
				{help && (
					<span data-match="field-help" className={HELP}>
						{help}
					</span>
				)}
				{l.note && (
					<span id={noteId} data-match="field-note" className={cn(HELP, 'wrap-anywhere')}>
						{l.note}
					</span>
				)}
			</div>
			<div
				data-match="field-value"
				className={cn(
					'flex max-w-value min-w-0 flex-wrap items-center justify-end gap-2',
					!small && '@max-tool:max-w-full @max-tool:justify-start',
				)}
			>
				{dirty && l.save && !l.readonly && l.def !== undefined && (
					<button
						type="button"
						aria-label={`Reset ${l.label}`}
						className="text-fine font-medium text-brand hover:underline"
						onClick={() => void putLine(l, l.def as Value)}
					>
						Reset
					</button>
				)}
				<Control l={l} describedBy={l.note ? noteId : undefined} />
				{l.after?.()}
			</div>
		</div>
	)
}
