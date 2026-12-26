// An app's Variables in v10 (redesign/v10 interiors.js tabVars7b over v7's list), with the
// content of the one list (#900, #975). Each
// variable is shown once and says where it applies: every part (said once, so
// no label), or only the parts it names. A part picker shows what one part
// really gets: the shared variables that reach it and its own, its own winning
// over a shared one with the same name. Groups: Needs a value, Yours, Set by
// Stackstead (read from each part, read only, each saying where it comes
// from), Kept from .env.example. A change to a variable is staged and shows
// what it was; Undo drops that one change; Change is inline, in a real form.
// Edit as .env shows the same values as text, and a whole .env can be pasted
// into Add (#969). The databases' own settings live on the database's page.
import { useQueries, useQuery, useQueryClient } from '@tanstack/react-query'
import { type FormEvent, Fragment, type ReactNode, useRef, useState } from 'react'
import { toast } from 'sonner'
import { DATA_ROLES, type MapPart } from '@/api/app-map'
import { projectsQuery, type StagedChange, serviceQuery, stagedQuery } from '@/api/apps'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { Confirm } from '@/components/confirm'
import { Glyph } from '@/components/glyph'
import { Go } from '@/components/link'
import { Panel } from '@/components/panel'
import { EVERY_PART, PartPick, type PickPart } from '@/components/part-pick'
import { noAutofill } from '@/components/secret-input'
import { Seg } from '@/components/seg'
import { Button, buttonVariants } from '@/components/ui/button'
import { Switch } from '@/components/ui/switch'
import { cn } from '@/lib/utils'
import {
	type EnvLine,
	envChanges,
	formatEnv,
	formatGroups,
	looksLikeEnv,
	looksSecret,
	parseEnv,
	pointsAtLocalhost,
	readGroups,
} from '@/routes/apps/env-text'
import { partHref } from '@/routes/apps/PartChoice'
import { appMailQuery, MailToggle, OwnMail, useMail } from '@/routes/apps/part/settings/MailSwitch'
import {
	envVarsQuery,
	type ResolvedVar,
	serviceVarsQuery,
	type VarEntry,
	wsPath,
} from '@/routes/services/queries'
import { atLeast, useCurrentWorkspace } from '@/workspace'

/** Keeps password managers out of every box here (tabVars7b's data-lpignore, data-1p-ignore, data-bwignore, data-form-type). */
const NO_FILL = noAutofill

/** A part as this tab needs it: which role it plays decides if it runs code. */
export type PartRef = Pick<MapPart, 'id' | 'name' | 'role' | 'kind'> &
	Partial<Pick<MapPart, 'public' | 'port'>>

/** The group a variable is in. */
export type Group = 'needs' | 'yours' | 'example'

/** The group of a variable: empty ones need a value; a copied example value has its own group. */
export function groupOf(v: VarEntry): Group {
	if (!v.set) return 'needs'
	if (v.fromExample) return 'example'
	return 'yours'
}

/** Where a variable goes, as the server says it. */
type Reach = Partial<Pick<VarEntry, 'scope' | 'serviceId' | 'limitedTo'>>

/**
 * The parts a variable reaches, by what the server says (#900). A variable with
 * no scope gets one from its place. 'none': limited only to parts since removed.
 */
export function scopeOf(v: Reach): 'all' | 'parts' | 'part' | 'none' {
	if (v.scope) return v.scope
	if (v.serviceId) return 'part'
	return v.limitedTo?.length ? 'parts' : 'all'
}

/**
 * What one part gets: the shared variables that reach it and its own. A part's
 * own variable wins over a shared one with the same name, so the name appears once.
 */
export function partView(all: VarEntry[], partId: string): VarEntry[] {
	const reaches = all.filter(
		(v) =>
			v.serviceId === partId ||
			(v.serviceId == null &&
				(scopeOf(v) === 'all' || (scopeOf(v) === 'parts' && (v.limitedTo ?? []).includes(partId)))),
	)
	return reaches.filter(
		(v) => !(v.serviceId == null && reaches.some((o) => o.serviceId === partId && o.name === v.name)),
	)
}

/** The parts a variable reaches, by name, for "Changes it for …". */
export function reachNames(v: VarEntry, runs: PartRef[]): string[] {
	switch (scopeOf(v)) {
		case 'all':
			return runs.map((p) => p.name)
		case 'parts':
			return runs.filter((p) => (v.limitedTo ?? []).includes(p.id)).map((p) => p.name)
		case 'part':
			return runs.filter((p) => p.id === v.serviceId).map((p) => p.name)
		case 'none':
			return []
	}
}

/**
 * PUBLIC_URL on a part with no address of its own is the app's address as it
 * was at that part's last deploy: it takes a changed one only when deployed
 * again (#1216). '' when no such part has it.
 */
export function addressAtNextDeploy(name: string, on: string[], parts: PartRef[]): string {
	if (name !== 'PUBLIC_URL') return ''
	const borrowed = on.filter((n) => parts.some((p) => p.name === n && p.public === false))
	if (borrowed.length === 0) return ''
	return `${borrowed.join(', ')} ${borrowed.length === 1 ? 'takes' : 'take'} a changed address at ${borrowed.length === 1 ? 'its' : 'their'} next deploy`
}

/** Names and, for a database or cache, which part they come from. `follows` finishes "stops following …". */
export type Source = { text: string; partId?: string; partName?: string; follows: string }

const UPPER = (s: string) => s.toUpperCase().replace(/[^A-Z0-9]+/g, '_')

/**
 * Where a value Stackstead sets comes from: the database or cache part for
 * DATABASE_URL and REDIS_URL, the address for PUBLIC_URL, and so on. Null for
 * a name Stackstead does not set (or sets from a part this app does not have).
 */
export function sourceOf(name: string, parts: PartRef[]): Source | null {
	const fromPart = (base: string, role: MapPart['role']): Source | null => {
		if (name !== base && !name.startsWith(`${base}_`)) return null
		const kept = parts.filter((p) => p.role === role && p.kind !== 'outside')
		const suffix = name === base ? '' : name.slice(base.length + 1)
		const p = (suffix ? kept.find((x) => UPPER(x.name) === suffix) : kept[0]) ?? null
		return p ? { text: `From ${p.name}`, partId: p.id, partName: p.name, follows: p.name } : null
	}
	const db = fromPart('DATABASE_URL', 'database')
	if (db) return db
	const cache = fromPart('REDIS_URL', 'cache')
	if (cache) return cache
	switch (name) {
		case 'PUBLIC_URL':
			return parts.some((p) => p.public) ? { text: 'From its address', follows: 'the app’s address' } : null
		case 'PORT':
			return parts.some((p) => (p.port ?? 0) > 0)
				? { text: 'Each part with a port', follows: 'the part’s port' }
				: null
		case 'STACKSTEAD_APP':
			return { text: 'The app’s name', follows: 'the app’s name' }
		case 'STACKSTEAD_PART':
			return { text: 'The part’s name', follows: 'the part’s name' }
		case 'STACKSTEAD_ENVIRONMENT':
			return { text: 'The environment’s name', follows: 'the environment’s name' }
		case 'STACKSTEAD_VERSION':
			return { text: 'Stackstead’s version', follows: 'Stackstead’s version' }
		case 'STACKSTEAD_PANEL_URL':
			return { text: 'The panel’s address', follows: 'the panel’s address' }
	}
	return null
}

/** The staged mark, in v6's words. */
const STAGED: Record<string, string> = {
	added: 'New, not live yet',
	changed: 'Changed, not live yet',
	deleted: 'Removed, not live yet',
}

/** The input of the drawing (.input): a white box with a hairline, the brand ring on focus. */
const INPUT =
	'h-9 w-full min-w-0 rounded-9 bg-surface px-2.75 text-ink shadow-edge transition-input outline-none placeholder:text-ink-3 focus:shadow-focus disabled:opacity-60'

/** A part's name in the Goes to column, for a variable that is not every part's. */
function One({ children }: { children: ReactNode }) {
	return (
		<span className="rounded-full bg-brand-soft px-2 py-px text-fine font-medium text-brand">{children}</span>
	)
}

/** Where a variable goes: every part, or the parts by name (none when its parts were removed). */
function Where({ v, names }: { v: VarEntry; names: string[] }) {
	if (scopeOf(v) === 'all') return <span className="text-fine text-ink-3">Every part</span>
	if (names.length === 0) return <span className="text-fine text-ink-3">No part</span>
	return (
		<>
			{names.map((n) => (
				<One key={n}>{n} only</One>
			))}
		</>
	)
}

/** A warning under a row, across its columns. */
function WarnLine({ children }: { children: ReactNode }) {
	return (
		<div
			data-match="var-warn"
			className="col-span-full mt-1.5 flex items-start gap-2 rounded-9 bg-warn-soft px-2.5 py-2 text-note"
		>
			<Glyph name="alert" size="sm" className="mt-px flex-none text-warn-ink" />
			<span>{children}</span>
		</div>
	)
}

/**
 * Whether previews may use a secret (redesign/v10-refresh previews-secret.js, #2199, decision 0019): off until
 * an owner or admin lets it in, which is asked first; anyone who may change variables can take it out again.
 * Production's secrets never reach a preview, and the line says so in place of the switch.
 */
function InPreviews({
	v,
	production,
	admin,
	onSet,
}: {
	v: VarEntry
	production: boolean
	admin: boolean
	onSet: (on: boolean) => Promise<void>
}) {
	const [asking, setAsking] = useState(false)
	const [busy, setBusy] = useState(false)
	const id = `previews-${v.id}`
	return (
		<div
			data-match="var-previews"
			className="mt-3 flex max-w-110 items-start gap-3 rounded-11 border border-line bg-surface px-3.5 py-3"
		>
			<div className="min-w-0 flex-1">
				<p id={id} className="text-ui font-name">
					{production ? 'Never in previews' : 'Use in previews'}
				</p>
				<p className="mt-0.5 text-note text-ink-3">
					{production
						? 'Production’s secrets never reach a preview. Set this one on another copy to let previews use it.'
						: `Previews of your own pull requests get this value. Pull requests from outside never do.${
								admin || v.inPreviews ? '' : ' An owner or admin can turn it on.'
							}`}
				</p>
			</div>
			{!production && (
				<Switch
					aria-labelledby={id}
					checked={!!v.inPreviews}
					disabled={busy || (!admin && !v.inPreviews)}
					onCheckedChange={async (on) => {
						if (on) return setAsking(true)
						setBusy(true)
						await onSet(false)
						setBusy(false)
					}}
				/>
			)}
			<Confirm
				open={asking}
				onOpenChange={setAsking}
				destructive={false}
				title={`Let previews use ${v.name}?`}
				desc="Anyone who can open a pull request in your own repository could then read it in a preview. Pull requests from outside never get it. This is recorded in Activity."
				action="Let previews use it"
				onConfirm={() => onSet(true)}
			/>
		</div>
	)
}

/** One row of the table: name with its notes, value, where it goes, its buttons; or its edit box. */
function Row({
	staged,
	gone,
	secret,
	name,
	notes,
	later,
	previews,
	mark,
	value,
	where,
	acts,
	edit,
	warn,
}: {
	staged?: boolean
	gone?: boolean
	/** A dot before the name: the value is kept secret. */
	secret?: boolean
	name: string
	notes: ReactNode[]
	/** When a part takes a change of this value (an address: at its next deploy), after the notes. */
	later?: ReactNode
	/** A secret previews may use: said under its name. */
	previews?: boolean
	mark?: string
	value: ReactNode
	where: ReactNode
	acts: ReactNode
	edit?: ReactNode
	warn?: ReactNode
}) {
	return (
		<li
			data-match="var-row"
			data-name={name}
			className={cn(
				'group/row relative grid min-h-12 grid-cols-vars items-center gap-x-3 @max-fold:gap-x-4.5 gap-y-1 border-t border-line px-4.5 py-3 transition-bg first-of-type:border-t-0 hover:bg-fill @max-fold:grid-cols-fold',
				staged &&
					'before:absolute before:top-2 before:bottom-2 before:left-0 before:w-0.75 before:rounded-r-xs before:bg-warn',
			)}
		>
			<div data-match="var-n" className="min-w-0">
				<p
					data-match="var-nm"
					className={cn(
						'block font-mono text-more font-medium wrap-anywhere',
						secret && 'relative pl-3.5',
						gone && 'text-ink-3 line-through',
					)}
				>
					{secret && (
						<i
							role="img"
							aria-label="Secret"
							data-match="var-secret"
							className="absolute top-1.75 left-0 size-1.5 rounded-full bg-brand"
						/>
					)}
					{name}
				</p>
				{(notes.some(Boolean) || later) && (
					<span data-match="var-note" className="mt-0.5 block text-fine leading-row text-ink-3">
						{notes.filter(Boolean).map((n, i) => (
							// biome-ignore lint/suspicious/noArrayIndexKey: notes are a fixed short list per row.
							<Fragment key={i}>
								{i > 0 && ' · '}
								{n}
							</Fragment>
						))}
						{later && (
							<span data-match="var-note-later">
								{notes.some(Boolean) && ' · '}
								{later}
							</span>
						)}
					</span>
				)}
				{mark && <span className="mt-0.5 block text-fine leading-row text-warn-ink">{mark}</span>}
				{previews && (
					<span className="mt-1 inline-flex">
						<One>In previews</One>
					</span>
				)}
			</div>
			{edit ? (
				<div className="col-span-3 col-start-2 @max-fold:col-span-full">{edit}</div>
			) : (
				<>
					<div
						data-row
						data-match="var-v"
						className={cn(
							'min-w-0 truncate font-mono text-more text-ink @max-fold:col-span-full @max-fold:row-start-2',
							gone && 'text-ink-3 line-through',
						)}
					>
						{value}
					</div>
					<div
						data-match="var-w"
						className="flex flex-wrap gap-1 @max-fold:col-start-1 @max-fold:row-start-3"
					>
						{where}
					</div>
					<div
						data-match="var-a"
						className={cn(
							'flex items-center justify-end gap-0.5 opacity-55 transition-fade group-hover/row:opacity-100 focus-within:opacity-100 @max-fold:col-start-2 @max-fold:row-start-1 @max-fold:opacity-100',
							staged && 'opacity-100',
						)}
					>
						{acts}
					</div>
				</>
			)}
			{warn && <WarnLine>{warn}</WarnLine>}
		</li>
	)
}

/** A group of rows under its name and count, with a short note beside them. */
function Group({
	title,
	n,
	note,
	first,
	children,
}: {
	title: string
	n: number
	note?: string
	first?: boolean
	children: ReactNode
}) {
	if (n === 0) return null
	return (
		<section aria-label={title} data-match="var-groupbox">
			<div
				data-match="var-group"
				className={cn(
					'flex flex-wrap items-center gap-x-1.75 gap-y-1 border-line bg-fill px-4.5 py-2.75 text-ink-2',
					!first && 'border-t',
				)}
			>
				<Glyph name="layers" size="sm" />
				<b className="flex-none text-ui font-semibold">{title}</b>
				<span className="text-note text-ink-3 tabular-nums">{n}</span>
				{note && <span className="min-w-0 flex-1 text-note text-ink-3 @max-fold:basis-full">{note}</span>}
			</div>
			<ul>{children}</ul>
		</section>
	)
}

/** A variable with no value yet, in the strip above the table: a box to fill it. */
function Need({
	v,
	by,
	canChange,
	onSave,
	onDrop,
}: {
	v: Pick<VarEntry, 'name' | 'secret'>
	/** The parts that say they need it, when nothing holds the name yet. */
	by?: string
	canChange: boolean
	onSave: (value: string) => Promise<void>
	/** Takes the name off what they need. */
	onDrop?: () => Promise<void>
}) {
	const [value, setValue] = useState('')
	const [busy, setBusy] = useState(false)
	const field = useRef<HTMLInputElement>(null)
	const submit = async (e: FormEvent) => {
		e.preventDefault()
		if (!value.trim()) {
			field.current?.focus()
			return
		}
		setBusy(true)
		try {
			await onSave(value.trim())
			setValue('')
		} finally {
			setBusy(false)
		}
	}
	return (
		<li
			data-match="var-need"
			className="mx-5.5 grid grid-cols-1 items-center gap-2 border-t border-line py-3.25 @max-desk:grid-cols-vars-need @max-desk:pl-8 @max-fold:mx-4 @max-fold:grid-cols-1 @max-fold:pl-0"
		>
			<div className="min-w-0">
				<p className="block font-mono text-more font-medium wrap-anywhere">{v.name}</p>
				{by && (
					<div className="flex flex-wrap items-center justify-between gap-x-2">
						<p className="text-note text-ink-3">Needed by {by}</p>
						{canChange && onDrop && (
							<Button
								variant="ghost"
								size="xs"
								disabled={busy}
								onClick={async () => {
									setBusy(true)
									await onDrop().finally(() => setBusy(false))
								}}
							>
								Not needed
							</Button>
						)}
					</div>
				)}
			</div>
			{canChange && (
				<form onSubmit={submit} className="relative flex min-w-0 items-center gap-2">
					<input
						{...NO_FILL}
						ref={field}
						aria-label={`Value for ${v.name}`}
						type="text"
						autoComplete="off"
						spellCheck={false}
						placeholder={v.secret ? 'Paste the secret' : 'Paste the value'}
						className={cn(INPUT, 'h-8.5 flex-1 font-mono text-more', v.secret && 'secret-dots')}
						value={value}
						onChange={(e) => setValue(e.target.value)}
					/>
					<Button type="submit" variant="outline" size="sm" className="flex-none" disabled={busy}>
						Set
					</Button>
				</form>
			)}
		</li>
	)
}

/** What the server says of a saved value's references (#1197, #1216). */
type Saved = { expand?: boolean; kept?: 'secret' | 'file' | 'before' | 'unknown' | 'asked' | '' }

/** Compose's operators after a reference's name, longest first. */
const refOps = [':-', ':?', ':+', '-', '?', '+']

/**
 * The } that ends the reference whose body starts at from, -1 when none:
 * braces counted as Compose counts them, every { a level and the byte after
 * it passed over (variables.closing on the server, #1697).
 */
function closingBrace(s: string, from: number): number {
	let depth = 0
	for (let i = from + 1; i < s.length; i++) {
		if (s[i] === '}') {
			if (depth === 0) return i
			depth--
		} else if (s[i] === '{') {
			depth++
			i++
		}
	}
	return -1
}

/**
 * The names a value refers to, as a deploy reads it (variables.References on
 * the server, #1699): every ${...} form, and the names in a default or other
 * value, outside in and left to right. $${ is text, a bare $NAME is kept as
 * typed, and a message (after :? or ?) is not read.
 */
export function refNames(value: string): string[] {
	const out: string[] = []
	const read = (s: string) => {
		let i = 0
		while (i < s.length) {
			if (s[i] !== '$' || i + 1 === s.length) {
				i++
				continue
			}
			const c = s[i + 1]
			if (c === '$') {
				i += s[i + 2] === '{' ? 3 : 2
				continue
			}
			if (c !== '{') {
				i++
				continue
			}
			const end = closingBrace(s, i + 2)
			if (end < 0) return
			reference(s.slice(i + 2, end))
			i = end + 1
		}
	}
	const reference = (body: string) => {
		const name = /^[A-Za-z0-9_]*/.exec(body)?.[0] ?? ''
		if (!/^[A-Za-z_]/.test(name)) return
		let rest = body.slice(name.length)
		const op = refOps.find((o) => rest.startsWith(o)) ?? ''
		if (op === '' && rest !== '') return
		rest = rest.slice(op.length)
		if (!out.includes(name)) out.push(name)
		if (op !== ':?' && op !== '?') read(rest)
	}
	read(value)
	return out
}

/**
 * The words for a value saved with a ${NAME} in it: filled in at deploy, and
 * from what, or kept as typed and why. '' when it has no reference.
 */
export function keptAsText(name: string, value: string, r?: Saved, secret?: boolean): string {
	const refs = refNames(value)
	// $${ is a $ kept as text: filled in, it becomes ${ (review of #1221).
	const escaped = value.includes('$${')
	if (!r || (refs.length === 0 && !(escaped && r.expand))) return ''
	if (r.expand) {
		if (refs.length === 0) return `${name} is filled in at deploy: $\${ becomes $\{.`
		return `${name} is filled in at deploy from ${refs.join(', ')}${escaped ? ', and $${ becomes ${' : ''}.`
	}
	switch (r.kept ?? (secret ? 'secret' : 'unknown')) {
		case 'secret':
			return `${name} is a secret, so it is kept as typed, not filled in.`
		case 'file':
			return `${name} is a file, so it is kept as typed, not filled in.`
		case 'before':
			return `${name} was kept as typed before, so it still is.`
		case 'asked':
			return ''
		default:
			return `${name} is kept as typed, not filled in: it refers to a name nothing here sets.`
	}
}

/**
 * Lines in the order to save them: one that refers to a name another line
 * sets goes after it, so the server knows that name when it works out the
 * reference (#1197). Otherwise the order is kept.
 */
export function namesFirst<T extends { name: string; value: string }>(lines: T[]): T[] {
	const byName = new Map(lines.map((l) => [l.name, l]))
	const refs = (l: T) => refNames(l.value).filter((n) => n !== l.name && byName.has(n))
	const out: T[] = []
	const seen = new Set<T>()
	// Each line after the lines it refers to, however deep; a loop keeps its order.
	const visit = (l: T, path: Set<T>) => {
		if (seen.has(l) || path.has(l)) return
		path.add(l)
		for (const n of refs(l)) {
			const d = byName.get(n)
			if (d) visit(d, path)
		}
		path.delete(l)
		seen.add(l)
		out.push(l)
	}
	for (const l of lines) visit(l, new Set())
	return out
}

/** The inline edit of one variable: a real form, so Enter saves. */
function EditLine({
	v,
	others,
	onSave,
	onCancel,
	onRemove,
}: {
	v: VarEntry
	others: string[]
	onSave: (value: string) => Promise<void>
	onCancel: () => void
	/** Removing is offered here, in the edit box, not on every row (V7 draws no Remove beside a value). */
	onRemove?: () => void
}) {
	const [value, setValue] = useState(v.secret ? '' : (v.value ?? ''))
	const [busy, setBusy] = useState(false)
	const field = useRef<HTMLInputElement>(null)
	const submit = async (e: FormEvent) => {
		e.preventDefault()
		if (!value && !v.set) {
			field.current?.focus()
			return
		}
		setBusy(true)
		try {
			await onSave(value)
		} finally {
			setBusy(false)
		}
	}
	return (
		<form onSubmit={submit} data-match="var-edit" className="flex flex-wrap items-center gap-2">
			<input
				{...NO_FILL}
				ref={field}
				// biome-ignore lint/a11y/noAutofocus: the person just asked to change this value.
				autoFocus
				aria-label={`New value for ${v.name}`}
				className={cn(INPUT, 'h-8.5 flex-1 basis-65 font-mono text-more', v.secret && 'secret-dots')}
				placeholder={v.secret ? 'Paste the new value' : ''}
				value={value}
				onChange={(e) => setValue(e.target.value)}
			/>
			<Button type="submit" size="sm" disabled={busy}>
				Save
			</Button>
			<Button type="button" variant="ghost" size="sm" onClick={onCancel}>
				Cancel
			</Button>
			{onRemove && (
				<Button type="button" variant="ghost" size="sm" className="text-err-ink" onClick={onRemove}>
					Remove
				</Button>
			)}
			{others.length > 1 && (
				<span className="w-full text-fine text-ink-3">
					Changes it for {others.join(' and ')}, at the next deploy.
				</span>
			)}
		</form>
	)
}

/** The sentence most parts share, or '' when no two do: said once, above their lines (#2104). */
export function sharedLine(lines: string[]): string {
	if (lines.length === 1) return lines[0]
	const n = (x: string) => lines.filter((y) => y === x).length
	const top = [...lines].sort((a, b) => n(b) - n(a))[0] ?? ''
	return n(top) > 1 ? top : ''
}

/** One part's line in the Mail card: its name, its switch, and only what is true of it alone. */
function MailLine({ part, said }: { part: PartRef; said: string }) {
	const m = useMail(part.id)
	if (!m.data) return null
	return (
		<li className="border-t border-line px-5.5 py-3 @max-fold:px-4">
			<div className="flex items-center justify-between gap-4">
				<label htmlFor={`mail-${part.id}`} className="min-w-0 text-ui font-name wrap-anywhere">
					{part.name}
				</label>
				<MailToggle serviceId={part.id} mail={m} />
			</div>
			{m.data.ready && m.data.line !== said && <p className="mt-1 text-ui text-ink-3">{m.data.line}</p>}
			<OwnMail mail={m.data} />
		</li>
	)
}

/** The switch of an app with one part that can send: on the card's own line. */
function OneMail({ part }: { part: PartRef }) {
	return <MailToggle serviceId={part.id} mail={useMail(part.id)} />
}

/** Mail: one card, a switch per part that can send (#2104); shown only once a part's mail setting has been read. */
function MailCard({ parts }: { parts: PartRef[] }) {
	const w = useCurrentWorkspace()
	const reads = useQueries({ queries: parts.map((p) => appMailQuery(w.id, p.id)) })
	const got = reads.flatMap((r) => (r.data ? [r.data] : []))
	if (got.length === 0) return null
	const one = parts.length === 1
	const said = sharedLine(got.filter((m) => m.ready).map((m) => m.line))
	return (
		<Panel label="Mail" match="var-mail">
			<div className="flex items-start justify-between gap-4 px-5.5 py-4 @max-fold:px-4">
				<div className="min-w-0">
					{one ? (
						<label htmlFor={`mail-${parts[0].id}`} className="font-panel">
							{MAIL_TITLE}
						</label>
					) : (
						<h2 className="font-panel">{MAIL_TITLE}</h2>
					)}
					{got.some((m) => !m.ready) ? (
						<p className="mt-1 text-ui text-ink-3">
							Add a key for apps in{' '}
							<Go href={`/${w.id}/settings/mail`} className="text-brand hover:underline">
								Settings, Mail
							</Go>
							.
						</p>
					) : (
						said && <p className="mt-1 text-ui text-ink-3">{said}</p>
					)}
					{one && <OwnMail mail={got[0]} />}
				</div>
				{one && <OneMail part={parts[0]} />}
			</div>
			{!one && (
				<ul>
					{parts.map((p) => (
						<MailLine key={p.id} part={p} said={said} />
					))}
				</ul>
			)}
		</Panel>
	)
}

const MAIL_TITLE = 'Send email through the workspace’s mail'

/** What the table shows: every variable, the secret ones, or the ones that wait for a deploy. */
type Kind = 'all' | 'secrets' | 'pending'

/** The whole app's variables in one list, as the part picker shows them. */
export function AppVariables({
	app = 'The app',
	envId,
	parts,
}: {
	/** The app's name, as the page says it ("before Telema can deploy"). */
	app?: string
	envId: string
	parts: PartRef[]
}) {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const canChange = atLeast(w.role, 'developer')
	const admin = atLeast(w.role, 'admin')
	const q = useQuery(envVarsQuery(w.id, envId))
	const staged = useQuery(stagedQuery(w.id, envId))
	const projects = useQuery(projectsQuery(w.id))
	const codeParts = parts.filter((p) => p.kind !== 'outside' && !DATA_ROLES.includes(p.role))
	const dataParts = parts.filter((p) => p.kind !== 'outside' && DATA_ROLES.includes(p.role))
	const dataIds = new Set(dataParts.map((p) => p.id))
	const names = new Map(parts.map((p) => [p.id, p.name]))
	const env = projects.data?.flatMap((p) => p.environments).find((e) => e.id === envId)
	const per = useQueries({ queries: codeParts.map((p) => serviceVarsQuery(w.id, p.id)) })
	const read = useQueries({ queries: codeParts.map((p) => serviceQuery(w.id, p.id)) })

	const [view, setView] = useState(EVERY_PART)
	const [shown, setShown] = useState<Record<string, string>>({})
	const [editing, setEditing] = useState<string | null>(null)
	const [removing, setRemoving] = useState<VarEntry | null>(null)
	const [asText, setAsText] = useState(false)
	const [edited, setEdited] = useState<{ view: string; text: string } | null>(null)
	const [query, setQuery] = useState('')
	const [kind, setKind] = useState<Kind>('all')
	const [name, setName] = useState('')
	const [value, setValue] = useState('')
	const [applyTo, setApplyTo] = useState(EVERY_PART)
	const [busy, setBusy] = useState(false)
	const [error, setError] = useState('')
	const [notes, setNotes] = useState<string[]>([])

	if (q.isPending) return <p className="text-ink-3">Reading the variables…</p>
	if (q.isError) return <p className="text-ink-3">The variables could not be read. {q.error.message}</p>

	const mailParts = codeParts.filter((p) => p.kind === 'app' && (view === EVERY_PART || p.id === view))
	const pickParts: PickPart[] = codeParts.map((p) => ({ id: p.id, name: p.name, runsCode: true }))
	// A database's own settings are on its page, not in this list.
	const all = (q.data ?? []).filter((v) => !(v.serviceId && dataIds.has(v.serviceId)))
	const rows = view === EVERY_PART ? all : partView(all, view)
	const groups = {
		needs: rows.filter((v) => groupOf(v) === 'needs'),
		yours: rows.filter((v) => groupOf(v) === 'yours'),
		example: rows.filter((v) => groupOf(v) === 'example'),
	}

	// Names a part says it needs and nothing gives it: each stops a deploy (#2201).
	const wanted = new Map<string, { id: string; name: string; names: string[] }[]>()
	codeParts.forEach((part, i) => {
		const names = read[i]?.data?.settings.requiredVars ?? []
		const got = per[i]?.data
		if (!got || (view !== EVERY_PART && part.id !== view)) return
		for (const n of names) {
			if (got.some((x) => x.name === n) || all.some((x) => x.name === n && !x.set)) continue
			wanted.set(n, [...(wanted.get(n) ?? []), { id: part.id, name: part.name, names }])
		}
	})

	// What Stackstead sets, once per name, with the parts that get it (read only).
	const auto = new Map<string, { v: ResolvedVar; parts: string[] }>()
	per.forEach((r, i) => {
		const part = codeParts[i]
		if (!part || (view !== EVERY_PART && part.id !== view)) return
		for (const v of r.data ?? []) {
			if (v.source !== 'automatic') continue
			const had = auto.get(v.name)
			if (had) had.parts.push(part.name)
			else auto.set(v.name, { v, parts: [part.name] })
		}
	})
	// In the drawn order: databases, caches, the address, the port, then Stackstead's own.
	const RANK = ['DATABASE_URL', 'REDIS_URL', 'PUBLIC_URL', 'PORT', 'STACKSTEAD_']
	const rank = (n: string) => {
		const i = RANK.findIndex((r) => n === r || n.startsWith(r.endsWith('_') ? r : `${r}_`))
		return i < 0 ? RANK.length : i
	}
	const autoRows = [...auto.entries()].sort(([a], [b]) => rank(a) - rank(b) || a.localeCompare(b))

	const change = (v: VarEntry): StagedChange | undefined =>
		staged.data?.find((c) => c.kind === 'variable' && c.id === v.id)

	const refresh = () =>
		Promise.all([
			qc.invalidateQueries({ queryKey: ['environments', w.id, envId, 'variables'] }),
			qc.invalidateQueries({ queryKey: ['staged', w.id, envId] }),
			qc.invalidateQueries({ queryKey: ['services', w.id] }),
		])

	const reveal = async (v: VarEntry) => {
		try {
			const r = await api<{ value: string }>(`${wsPath(w.id)}/variables/${v.id}/reveal`, { method: 'POST' })
			setShown((x) => ({ ...x, [v.id]: r.value }))
			toast('Revealed. Revealing is recorded in Activity.')
		} catch (e) {
			toast(e instanceof Error ? e.message : 'The value was not shown. Try again.')
		}
	}

	/** Saves one variable. The server says whether its ${NAME} references are filled in at deploy (#1197). */
	const setOne = (body: Record<string, unknown>) =>
		api<Saved | undefined>(`${wsPath(w.id)}/environments/${envId}/variables`, {
			method: 'POST',
			body,
		})

	/** Gives a name the parts need its value: their own when one part needs it, else shared. */
	const giveValue = async (n: string, val: string, needs: { id: string }[]) => {
		try {
			await setOne({
				name: n,
				value: val,
				secret: looksSecret(n, val),
				...(needs.length === 1 ? { serviceId: needs[0].id } : {}),
			})
			await refresh()
			toast('Saved. It takes effect with the next deploy.')
		} catch (e) {
			toast(e instanceof Error ? e.message : 'The variable was not saved. Try again.')
		}
	}

	/** Lets a secret into previews, or keeps it out again (#2199). On is asked first, and its box says what failed. */
	const setInPreviews = async (v: VarEntry, on: boolean) => {
		try {
			await api(`${wsPath(w.id)}/variables/${v.id}/in-previews`, { method: 'POST', body: { on } })
		} catch (e) {
			if (on) throw e
			toast(e instanceof Error ? e.message : 'It was not changed. Try again.')
			return
		}
		await refresh()
		toast(
			on
				? `${v.name} now reaches previews of your own pull requests.`
				: `${v.name} no longer reaches a preview.`,
		)
	}

	/** Takes a name off the list of what its parts need (#2201). */
	const notNeeded = async (n: string, needs: { id: string; names: string[] }[]) => {
		try {
			for (const x of needs)
				await api(`${wsPath(w.id)}/services/${x.id}/required-vars`, {
					method: 'PUT',
					body: { names: x.names.filter((y) => y !== n) },
				})
			await refresh()
			toast(`${n} is no longer required.`)
		} catch (e) {
			toast(e instanceof Error ? e.message : 'The list was not saved. Try again.')
		}
	}

	/** Saves a new value for a variable already in the list: same name, same reach. */
	const saveEdit = async (v: VarEntry, val: string) => {
		try {
			const r = await setOne({
				name: v.name,
				value: val,
				secret: v.secret,
				...(v.asFile ? { asFile: v.asFile } : {}),
				...(scopeOf(v) === 'part' && v.serviceId ? { serviceId: v.serviceId } : {}),
				// The parts the form showed: a part that joined the app since keeps it (#1244).
				...(scopeOf(v) === 'parts' || scopeOf(v) === 'none'
					? { limitedTo: v.limitedTo ?? [], limitedToWas: v.limitedTo ?? [] }
					: {}),
			})
			setEditing(null)
			await refresh()
			const text = keptAsText(v.name, val, r, v.secret)
			toast(`Saved. It takes effect with the next deploy.${text ? ` ${text}` : ''}`)
		} catch (e) {
			toast(e instanceof Error ? e.message : 'The variable was not saved. Try again.')
		}
	}

	/**
	 * Drops this one staged change on the server; nothing else staged is
	 * touched. A variable never live goes altogether, so its button says
	 * Remove. The words follow what the server did (#1060).
	 */
	const undo = async (v: VarEntry) => {
		try {
			const r = await api<{ discarded?: number }>(`${wsPath(w.id)}/environments/${envId}/staged/discard`, {
				method: 'POST',
				body: { ids: [v.id] },
			})
			await refresh()
			if (r?.discarded === 0) toast(`${v.name} was not changed: it has nothing waiting to undo.`)
			else toast(v.pending === 'added' ? `${v.name} is removed.` : `${v.name} is as it was.`)
		} catch (e) {
			toast(e instanceof Error ? e.message : 'Nothing was undone. Try again.')
		}
	}

	/** The words for a variable of yours that replaces one Stackstead sets, or null. */
	const replaces = (n: string, where: string): string | null => {
		const s = sourceOf(n, codeParts.concat(dataParts))
		if (!s || n.startsWith('STACKSTEAD_')) return null
		return `Stackstead already sets ${n}${s.partId ? ` from ${s.follows}` : ''}. Yours replaces it for ${where}, and it stops following ${s.follows}.`
	}

	/** Adds one variable, or every line when a whole .env is pasted into the name box. */
	const add = async (e: FormEvent) => {
		e.preventDefault()
		const pasted = looksLikeEnv(name)
		const read = pasted ? parseEnv(name) : { lines: [{ name: name.trim(), value }], bad: [] as string[] }
		const lines = read.lines.filter((l) => l.name)
		if (!lines.length && !read.bad.length) {
			setError('Type a name first, for example SMTP_HOST, or paste a .env.')
			return
		}
		setBusy(true)
		setError('')
		setNotes([])
		const here = (v: VarEntry) =>
			// Shared ones, whichever parts they go to: the server keeps one of each name (#2315).
			applyTo === EVERY_PART ? v.serviceId == null : v.serviceId === applyTo && scopeOf(v) === 'part'
		const added: string[] = []
		const typed: string[] = []
		const skipped: string[] = []
		const failed: string[] = []
		for (const l of namesFirst(lines)) {
			// A name already here with the same reach is a change, not an addition: a
			// pasted file leaves it alone, one typed name changes its value.
			if (pasted && all.some((v) => v.name === l.name && here(v))) {
				skipped.push(l.name)
				continue
			}
			try {
				const secret = looksSecret(l.name, l.value)
				// A file stays a file (#2314).
				const asFile = all.find((v) => v.name === l.name && here(v))?.asFile
				const r = await setOne({
					name: l.name,
					value: l.value,
					secret,
					...(asFile ? { asFile } : {}),
					...(applyTo !== EVERY_PART ? { serviceId: applyTo } : {}),
				})
				added.push(l.name)
				const text = keptAsText(l.name, l.value, r, secret)
				if (text) typed.push(text)
			} catch (err) {
				failed.push(`${l.name}: ${err instanceof Error ? err.message : 'not saved'}`)
			}
		}
		if (added.length) {
			setName('')
			setValue('')
			await refresh()
			toast(
				added.length === 1
					? `${added[0]} added. It waits for the next deploy.`
					: `${added.length} variables added. They wait for the next deploy.`,
			)
		}
		const left = [
			...typed,
			...(skipped.length ? [`Already there, left as they are: ${skipped.join(', ')}.`] : []),
			...(read.bad.length ? [`Not a variable name, skipped: ${read.bad.join(', ')}.`] : []),
		]
		setNotes(left)
		if (failed.length) setError(failed.join(' '))
		setBusy(false)
	}

	/** The values the text view shows: not secret, set, and for one part each name once. */
	const textRows = () => rows.filter((v) => !v.secret && v.set && v.pending !== 'deleted')
	/** The heading a variable is under in Every part's file: where it goes (#2449). */
	const headingOf = (v: VarEntry): string => {
		const s = scopeOf(v)
		if (s === 'all') return 'Every part'
		if (s === 'none') return 'No part now'
		return `Only ${reachNames(v, codeParts.concat(dataParts)).join(', ')}${s === 'part' ? ' (its own)' : ''}`
	}
	/** Every part's file, in groups: what goes to every part first, then the rest by where it goes. */
	const textGroups = () => {
		const by = new Map<string, VarEntry[]>()
		for (const v of textRows()) by.set(headingOf(v), [...(by.get(headingOf(v)) ?? []), v])
		const first = (h: string) => (h === 'Every part' ? 0 : 1)
		return [...by].sort(([a], [b]) => first(a) - first(b) || a.localeCompare(b))
	}
	const asLines = (vs: VarEntry[]) => vs.map((v) => ({ name: v.name, value: v.value ?? '' }))
	/** The .env view's text: as typed, or else the list's values for the part picked. */
	const fileText = () => {
		// The footer names the secrets, so the file holds none of them.
		if (view !== EVERY_PART) return formatEnv(asLines(textRows()), [])
		const groups = textGroups()
		// With one group that goes everywhere there is nothing to tell apart.
		const plain = groups.length === 1 && groups[0][0] === 'Every part'
		return formatGroups(groups.map(([h, vs]) => ({ heading: plain ? '' : h, lines: asLines(vs) })))
	}
	const draft = edited?.view === view ? edited.text : fileText()
	const setDraft = (text: string) => setEdited({ view, text })
	const openText = () => {
		setEdited(null)
		setAsText(true)
		setError('')
		setNotes([])
	}
	/**
	 * What saving the file changes: each line, and the variable it changes (none: a new one). In
	 * Every part's file a line belongs to the group it is under. Under none, as in a pasted file,
	 * it changes the one variable of that name wherever it goes, and never where it goes (#2315).
	 */
	const fileChanges = (): {
		changes: (EnvLine & { had?: VarEntry; like?: Reach })[]
		left: string[]
		bad: string[]
		unsure: string[]
	} => {
		const mine = textRows()
		const secret = (n: string, had?: VarEntry) => !had && rows.some((v) => v.secret && v.name === n)
		if (view !== EVERY_PART) {
			const read = parseEnv(draft)
			const changed = envChanges(asLines(mine), read.lines)
			return {
				changes: changed
					.map((l) => ({ ...l, had: mine.find((v) => v.name === l.name) }))
					.filter((l) => !secret(l.name, l.had)),
				left: read.lines.filter((l) => rows.some((v) => v.secret && v.name === l.name)).map((l) => l.name),
				bad: read.bad,
				unsure: [],
			}
		}
		const groups = textGroups()
		// Headings someone may type too: every part, and any one part.
		const one = new Map<string, Reach>([
			['Every part', { scope: 'all' }],
			...codeParts.map((p) => [`Only ${p.name} (its own)`, { scope: 'part', serviceId: p.id }] as const),
		])
		const read = readGroups(draft, [...new Set([...groups.map(([h]) => h), ...one.keys()])])
		const under = (h: string) => read.groups.find((g) => g.heading === h)?.lines ?? []
		const changes: (EnvLine & { had?: VarEntry; like?: Reach })[] = []
		const left: string[] = []
		const unsure: string[] = []
		for (const g of read.groups) {
			const here = groups.find(([h]) => h === g.heading)?.[1] ?? []
			for (const l of g.lines) {
				let had = here.find((v) => v.name === l.name)
				if (!had) {
					// Not one of this group: it is the variable of that name whose own line is gone from the file.
					// One with no value yet is in no group, and gets its first value where it is.
					const same = rows.filter(
						(v) =>
							v.name === l.name &&
							!v.secret &&
							v.pending !== 'deleted' &&
							!under(headingOf(v)).some((x) => x.name === l.name),
					)
					// Of several, a line under no heading is the shared one.
					had = same.length > 1 ? same.find((v) => v.serviceId == null) : same[0]
					// A part's own beside the ones there is a new one; anything else has no clear place.
					const ownPart = one.get(g.heading)?.serviceId
					if (!had && !ownPart && mine.some((v) => v.name === l.name)) {
						unsure.push(l.name)
						continue
					}
				}
				if (secret(l.name, had)) left.push(l.name)
				else if (!had || (had.value ?? '') !== l.value)
					// A new line under a heading goes where that heading says: as the variables there do.
					changes.push({ ...l, had, like: here[0] ?? one.get(g.heading) })
			}
		}
		return { changes, left, bad: read.bad, unsure }
	}
	const saveText = async () => {
		const read = fileChanges()
		const { left } = read
		setBusy(true)
		setError('')
		const failed: string[] = []
		const typed: string[] = []
		let n = 0
		for (const l of namesFirst(read.changes)) {
			const had = l.had
			// In one part's view, a changed shared value is saved as that part's own; the
			// shared one, which other parts read, stays.
			const own = view !== EVERY_PART && (!had || scopeOf(had) !== 'part')
			// Where it goes: as before, or for a new line as the ones under its heading.
			const as = had ?? l.like
			const some = as && (scopeOf(as) === 'parts' || scopeOf(as) === 'none')
			try {
				const secret = had ? had.secret : looksSecret(l.name, l.value)
				const r = await setOne({
					name: l.name,
					value: l.value,
					secret,
					...(had?.asFile ? { asFile: had.asFile } : {}),
					...(own ? { serviceId: view } : {}),
					...(!own && as && scopeOf(as) === 'part' && as.serviceId ? { serviceId: as.serviceId } : {}),
					...(!own && some
						? {
								limitedTo: as.limitedTo ?? [],
								...(had ? { limitedToWas: had.limitedTo ?? [] } : {}),
							}
						: {}),
				})
				n++
				const text = keptAsText(l.name, l.value, r, secret)
				if (text) typed.push(text)
			} catch (err) {
				failed.push(`${l.name}: ${err instanceof Error ? err.message : 'not saved'}`)
			}
		}
		await refresh()
		setBusy(false)
		const extra = [
			...typed,
			...(left.length
				? [`${left.join(', ')} ${left.length === 1 ? 'is a secret' : 'are secrets'}: change in the list.`]
				: []),
			...(read.unsure.length
				? [
						`Not changed: ${read.unsure.join(', ')}. ${read.unsure.length === 1 ? 'It goes' : 'They go'} to other parts: change ${read.unsure.length === 1 ? 'it' : 'them'} under that heading, or in the list.`,
					]
				: []),
			...(read.bad.length ? [`Not a variable name, skipped: ${read.bad.join(', ')}.`] : []),
		]
		if (failed.length) {
			// The lines that did save still say what was kept as typed.
			setError([...failed, ...typed].join(' '))
			return
		}
		toast(
			n === 0
				? 'Nothing changed.'
				: `${n} ${n === 1 ? 'change' : 'changes'} staged. ${n === 1 ? 'It waits' : 'They wait'} for the next deploy.${extra.length ? ` ${extra.join(' ')}` : ''}`,
		)
		setAsText(false)
	}

	/** The words of a weak secret (#1158, #1173), under its row. */
	const weakText = (v: VarEntry) =>
		v.weak === 'name' ? (
			<>
				<b>{v.name}</b> is the app’s own name, so it is not hidden in the logs (it would blank that word
				everywhere). Use a generated secret instead.
			</>
		) : v.weak === 'unmasked' ? (
			<>
				<b>{v.name}</b> is under 4 characters, so it is never hidden in the logs, and easy to guess. Use a
				longer, generated one.
			</>
		) : (
			<>
				<b>{v.name}</b> is a short secret and easy to guess. Use a longer, generated one.
			</>
		)

	const row = (v: VarEntry) => {
		const isSecret = v.secret
		const c = change(v)
		const reach = reachNames(v, codeParts)
		const isShown = !isSecret || shown[v.id] != null
		const text = !v.set ? null : isSecret ? (shown[v.id] ?? '••••••••••••') : (v.value ?? '')
		// A part's own value over a shared one says so; the shared one says who has its own.
		const own = scopeOf(v) === 'part' && all.some((o) => o !== v && o.name === v.name && scopeOf(o) === 'all')
		const overriding =
			view === EVERY_PART && scopeOf(v) === 'all'
				? all.filter((o) => o.name === v.name && scopeOf(o) !== 'all')
				: []
		const overridingNames = overriding.flatMap((o) => reachNames(o, codeParts))
		const mark =
			v.pending &&
			`${STAGED[v.pending]}${v.pending === 'changed' && c?.before != null && !v.secret ? ` (was ${c.before})` : ''}`
		const warn =
			v.secret && v.weak && v.pending !== 'deleted' ? (
				weakText(v)
			) : !v.secret && v.value && pointsAtLocalhost(v.value) && v.pending !== 'deleted' ? (
				<>
					<b>{v.name}</b> points at <span className="font-mono">localhost</span>. Inside a part, that is only
					the part itself, not this server or your computer. If it means a database, link the database
					instead.
				</>
			) : groupOf(v) === 'yours' && v.pending !== 'deleted' ? (
				replaces(v.name, scopeOf(v) === 'part' ? (names.get(v.serviceId ?? '') ?? 'this part') : 'every part')
			) : null
		const isEditing = editing === v.id
		return (
			<Row
				key={v.id}
				staged={!!v.pending}
				gone={v.pending === 'deleted'}
				secret={isSecret}
				name={v.name}
				notes={[
					own && 'Its own, over the shared value',
					overridingNames.length > 0 && `${overridingNames.join(', ')} has its own`,
				]}
				previews={isSecret && !!v.inPreviews}
				mark={mark || undefined}
				value={text == null ? <span className="font-sans text-ink-3">Empty</span> : text}
				where={<Where v={v} names={reach} />}
				edit={
					isEditing ? (
						<>
							<EditLine
								v={v}
								others={reach}
								onSave={(val) => saveEdit(v, val)}
								onCancel={() => setEditing(null)}
								onRemove={
									v.set
										? () => {
												setEditing(null)
												setRemoving(v)
											}
										: undefined
								}
							/>
							{isSecret && env && !env.pullRequest && (
								<InPreviews
									v={v}
									production={!!env.production}
									admin={admin}
									onSet={(on) => setInPreviews(v, on)}
								/>
							)}
						</>
					) : undefined
				}
				acts={
					<>
						{isSecret && v.set && admin && (
							<button
								type="button"
								className={buttonVariants({ variant: 'ghost', size: 'icon-sm' })}
								data-tip={isShown ? 'Hide' : 'Show the value. It is recorded in Activity.'}
								aria-label={`${isShown ? 'Hide' : 'Show'} ${v.name}`}
								onClick={() =>
									isShown
										? setShown((x) => {
												const n = { ...x }
												delete n[v.id]
												return n
											})
										: reveal(v)
								}
							>
								<Glyph name={isShown ? 'eyeoff' : 'eye'} />
							</button>
						)}
						{v.set && isShown && (
							<button
								type="button"
								className={buttonVariants({ variant: 'ghost', size: 'icon-sm' })}
								data-tip="Copy the value"
								aria-label={`Copy ${v.name}`}
								onClick={() => copy(text ?? '', v.name)}
							>
								<Glyph name="copy" size="sm" />
							</button>
						)}
						{canChange &&
							(v.pending === 'added' ? (
								// Never live: nothing to go back to, so it is removed (#1060).
								<Button variant="ghost" size="sm" aria-label={`Remove ${v.name}`} onClick={() => undo(v)}>
									Remove
								</Button>
							) : v.pending ? (
								<Button variant="ghost" size="sm" aria-label={`Undo ${v.name}`} onClick={() => undo(v)}>
									Undo
								</Button>
							) : (
								<>
									<button
										type="button"
										className={cn(buttonVariants({ variant: 'ghost', size: 'icon-sm' }), 'text-brand')}
										data-tip="Change the value"
										aria-label={`Change ${v.name}`}
										onClick={() => setEditing(v.id)}
									>
										<Glyph name="pencil" size="sm" />
									</button>
								</>
							))}
					</>
				}
				warn={warn}
			/>
		)
	}

	const copy = async (t: string, n: string) => {
		try {
			await navigator.clipboard.writeText(t)
			toast(`${n} copied.`)
		} catch {
			toast('The value was not copied. Select it and copy it instead.')
		}
	}

	const newName = name.trim()
	const newWarn =
		!looksLikeEnv(name) && newName
			? replaces(newName, applyTo === EVERY_PART ? 'every part' : (names.get(applyTo) ?? 'this part'))
			: null
	const viewName = view === EVERY_PART ? 'Every part' : (names.get(view) ?? 'this part')
	const find = query.trim().toLowerCase()
	const found = (v: { name: string; value?: string; secret?: boolean }) =>
		!find ||
		v.name.toLowerCase().includes(find) ||
		(!v.secret && (v.value ?? '').toLowerCase().includes(find))
	const needsShown = groups.needs.filter(found)
	const wantedShown = [...wanted].filter(([n]) => !find || n.toLowerCase().includes(find.toLowerCase()))
	const needing = needsShown.length + wantedShown.length
	const yoursFound = groups.yours.filter(found)
	const autoFound = autoRows.filter(([n, { v }]) => found({ name: n, value: v.value, secret: v.secret }))
	const exampleFound = groups.example.filter(found)
	const isKind = (v: { secret?: boolean; pending?: unknown }) =>
		kind === 'all' || (kind === 'secrets' ? v.secret : !!v.pending)
	const yoursShown = yoursFound.filter(isKind)
	const autoShown = autoFound.filter(([, { v }]) => isKind(v))
	const exampleShown = exampleFound.filter(isKind)
	// What Stackstead sets is read part by part: no counts, and no "none", until all of it is here.
	const reading = per.some((r) => r.isPending)
	const tableRows = [...yoursFound, ...exampleFound, ...autoFound.map(([, { v }]) => ({ secret: v.secret }))]
	const counted = (name: string, n: number) => (reading ? name : `${name} · ${n}`)
	const anyShown = yoursShown.length + autoShown.length + exampleShown.length > 0

	// The .env view: what is in the file, and what is left out of it and why.
	const secretsOut = [...new Set(rows.filter((v) => v.secret && v.set).map((v) => v.name))]
	const emptyOut = groups.needs
	const envLines = draft.split('\n').filter((l) => l.trim() && !l.trim().startsWith('#')).length
	const mono = (xs: string[]) =>
		xs.map((x, i) => (
			<span key={x}>
				{i > 0 && ', '}
				<span className="font-mono text-fine text-ink-2">{x}</span>
			</span>
		))
	const download = () => {
		const a = document.createElement('a')
		a.href = URL.createObjectURL(new Blob([draft], { type: 'text/plain' }))
		a.download = `${view === EVERY_PART ? 'app' : viewName.toLowerCase()}.env`
		a.click()
		URL.revokeObjectURL(a.href)
	}

	return (
		<div data-match="v7v" className="@container min-h-0">
			<div data-match="var-bar" className="flex flex-wrap items-center justify-between gap-1.75">
				<PartPick
					label="Part"
					parts={pickParts}
					value={view}
					onChange={(v) => {
						setView(v)
						setEdited(null)
					}}
				/>
				<Seg
					label="Show as"
					small
					value={asText ? 'env' : 'list'}
					onChange={(m) => (m === 'env' ? openText() : setAsText(false))}
					options={[
						[
							'list',
							<>
								<Glyph name="list" size="sm" />
								List
							</>,
						],
						[
							'env',
							<>
								<Glyph name="logs" size="sm" />
								.env file
							</>,
						],
					]}
				/>
			</div>
			<div
				className={cn(
					'mt-4 grid items-start gap-4.5',
					!asText && needing > 0 && 'grid-cols-desk @max-desk:grid-cols-1',
				)}
			>
				<div className="min-w-0">
					{asText ? (
						<>
							<section
								data-match="var-env"
								aria-label=".env file"
								className="overflow-hidden rounded-card border border-line bg-surface shadow-panel max-page:rounded-13"
							>
								<header
									data-match="var-env-h"
									className="flex flex-wrap items-center gap-3 border-b border-line bg-side py-2.5 pr-3 pl-4.5"
								>
									<span className="inline-flex items-center gap-2">
										<Glyph name="logs" size="sm" />
										<b className="font-semibold">{viewName}</b>
										<span className="font-mono text-ink-3">.env</span>
									</span>
									<span className="text-note text-ink-3">{envLines} lines</span>
									<span className="flex-1" />
									<Button variant="ghost" size="sm" onClick={() => copy(draft, 'The file')}>
										<Glyph name="copy" size="sm" />
										Copy
									</Button>
									<Button variant="ghost" size="sm" onClick={download}>
										<Glyph name="download" size="sm" />
										Download
									</Button>
								</header>
								<div
									data-match="var-ed"
									className="grid grid-cols-gutter bg-surface focus-within:shadow-env-focus"
								>
									<div
										aria-hidden="true"
										className="grid content-start border-r border-line bg-side py-3.5 text-right font-mono text-more leading-env text-ink-3 select-none"
									>
										{draft.split('\n').map((_, i) => (
											// biome-ignore lint/suspicious/noArrayIndexKey: a line's number is its place.
											<span key={i} className="pr-3">
												{i + 1}
											</span>
										))}
									</div>
									<textarea
										{...NO_FILL}
										aria-label="The .env file"
										spellCheck={false}
										rows={Math.max(12, draft.split('\n').length + 1)}
										readOnly={!canChange}
										placeholder={
											view === EVERY_PART
												? 'This app has no plain variable yet. Add a line for each.'
												: 'This part has no plain variable yet. Add a line for each.'
										}
										className="block w-full resize-none overflow-x-auto overflow-y-hidden bg-transparent px-4.5 py-3.5 font-mono text-more leading-env whitespace-pre text-ink outline-0"
										value={draft}
										onChange={(e) => setDraft(e.target.value)}
									/>
								</div>
								<footer
									data-match="var-env-f"
									className="flex flex-wrap items-end justify-between gap-x-8 gap-y-4 border-t border-line bg-side px-4.5 py-3.5"
								>
									<div className="max-w-205 text-more text-ink-2">
										<p>
											<b className="font-semibold">Not in the file</b>, so a paste cannot overwrite them by
											mistake:
										</p>
										<ul className="mt-1.5 grid list-disc gap-0.75 pl-4.5 text-ink-3">
											{secretsOut.length > 0 && (
												<li>
													{secretsOut.length} secrets: {mono(secretsOut)}. Change them in the list.
												</li>
											)}
											{emptyOut.length > 0 && (
												<li>
													{emptyOut.length} with no value yet: {mono(emptyOut.map((v) => v.name))}. Add a line
													for each to set it.
												</li>
											)}
											{autoRows.length > 0 && (
												<li>
													{autoRows.length} set by Stackstead: {mono(autoRows.map(([n]) => n))}. They follow
													by themselves.
												</li>
											)}
										</ul>
									</div>
									{canChange && (
										<div className="flex gap-2">
											<Button variant="ghost" onClick={() => setAsText(false)}>
												Cancel
											</Button>
											<Button onClick={saveText} disabled={busy}>
												{busy ? 'Saving…' : 'Save changes'}
											</Button>
										</div>
									)}
								</footer>
							</section>
							<FormError>{error}</FormError>
							<p data-match="var-env-note" className="mt-2.5 text-note text-ink-3">
								Saving stages each changed or added line; nothing changes until the next deploy. A line you
								take out stays as it is: remove it in the list.
								{view === EVERY_PART
									? ' A line goes to the parts its heading names.'
									: ' A changed shared value is saved as this part’s own.'}
							</p>
						</>
					) : (
						<div data-match="v7v-main" className="grid min-w-0 gap-4.5">
							<div
								data-match="var-table"
								className="overflow-hidden rounded-card border border-line bg-surface shadow-panel max-page:rounded-13"
							>
								<header
									data-match="var-bar82"
									className="flex flex-wrap items-center justify-start gap-3 px-5.5 py-3.5 @max-fold:px-4"
								>
									<h2 className="font-panel">Variables</h2>
									<Seg
										label="Show"
										small
										value={kind}
										onChange={setKind}
										options={[
											['all', counted('All', tableRows.length)],
											['secrets', counted('Secrets', tableRows.filter((v) => v.secret).length)],
											[
												'pending',
												counted('Pending', tableRows.filter((v) => 'pending' in v && v.pending).length),
											],
										]}
									/>
									<label data-match="var-find" className="relative max-w-full flex-1 basis-45">
										<Glyph
											name="search"
											size="sm"
											className="pointer-events-none absolute top-1/2 left-2.75 -translate-y-1/2 text-ink-3"
										/>
										<input
											{...NO_FILL}
											value={query}
											onChange={(e) => setQuery(e.target.value)}
											placeholder="Find a variable"
											aria-label="Find a variable"
											className={cn(INPUT, 'pl-8.5')}
										/>
									</label>
								</header>
								<div
									data-match="var-head"
									aria-hidden="true"
									className="grid h-9.5 grid-cols-vars items-center gap-x-3 gap-y-1 border-y border-line bg-side px-4.5 text-fine font-medium text-ink-3 @max-fold:hidden"
								>
									<span>Name</span>
									<span>Value</span>
									<span>Goes to</span>
									<span />
								</div>
								{canChange && (
									<form
										data-match="var-addrow"
										aria-label="Add a variable"
										onSubmit={add}
										className="grid grid-cols-vars align-start gap-x-3 @max-fold:gap-x-4.5 gap-y-2.5 border-b border-line px-4.5 py-3 @max-fold:grid-cols-fold @max-fold:border-t"
									>
										<textarea
											{...NO_FILL}
											aria-label="Name"
											rows={1}
											spellCheck={false}
											autoComplete="off"
											className={cn(
												INPUT,
												'h-8.5 min-h-8.5 resize-y pt-1.75 font-mono text-more leading-row @max-fold:col-span-full',
											)}
											placeholder="NEW_NAME, or paste a .env"
											value={name}
											onChange={(e) => setName(e.target.value)}
											onKeyDown={(e) => {
												// Enter adds a single name; in a pasted file it is a new line.
												if (e.key === 'Enter' && !e.shiftKey && !looksLikeEnv(name)) {
													e.preventDefault()
													e.currentTarget.form?.requestSubmit()
												}
											}}
										/>
										<input
											{...NO_FILL}
											aria-label="Value"
											autoComplete="off"
											spellCheck={false}
											className={cn(INPUT, 'h-8.5 font-mono text-more @max-fold:col-span-full')}
											placeholder="Its value"
											value={value}
											disabled={looksLikeEnv(name)}
											onChange={(e) => setValue(e.target.value)}
										/>
										<select
											aria-label="Goes to"
											className={cn(INPUT, 'h-8.5')}
											value={applyTo}
											onChange={(e) => setApplyTo(e.target.value)}
										>
											<option value={EVERY_PART}>Every part</option>
											{codeParts.map((p) => (
												<option key={p.id} value={p.id}>
													{p.name} only
												</option>
											))}
										</select>
										<Button type="submit" size="sm" className="h-8.5 justify-self-end" disabled={busy}>
											<Glyph name="plus" size="sm" />
											{busy ? 'Adding…' : 'Add'}
										</Button>
										{(newWarn || notes.length > 0 || error) && (
											<div className="col-span-full grid gap-1.5">
												{newWarn && <WarnLine>{newWarn}</WarnLine>}
												{notes.map((n) => (
													<p key={n} className="text-note text-ink-3">
														{n}
													</p>
												))}
												<FormError>{error}</FormError>
											</div>
										)}
									</form>
								)}
								<Group title="Yours" n={yoursShown.length} first>
									{yoursShown.map(row)}
								</Group>
								<Group
									title="Set by Stackstead"
									n={autoShown.length}
									first={yoursShown.length === 0}
									note="Made from its parts and its address. They follow by themselves: move the database and DATABASE_URL follows. Read-only."
								>
									{autoShown.map(([n, { v, parts: on }]) => {
										const src = sourceOf(n, parts)
										const href = src?.partId ? partHref(projects.data, w.id, src.partId) : undefined
										const next = addressAtNextDeploy(n, on, parts)
										return (
											<Row
												key={n}
												secret={v.secret}
												name={n}
												notes={[
													src &&
														(href && src.partName ? (
															<>
																From{' '}
																<Go href={href} className="text-brand hover:underline">
																	{src.partName}
																</Go>
															</>
														) : (
															src.text
														)),
												]}
												later={next}
												value={v.secret ? '••••••••••••' : (v.value ?? '')}
												where={
													view === EVERY_PART && on.length < codeParts.length ? (
														on.map((p) => <One key={p}>{p} only</One>)
													) : (
														<span className="text-fine text-ink-3">Every part</span>
													)
												}
												acts={
													<>
														{!v.secret && v.value && (
															<button
																type="button"
																className={buttonVariants({ variant: 'ghost', size: 'icon-sm' })}
																data-tip="Copy the value"
																aria-label={`Copy ${n}`}
																onClick={() => copy(v.value ?? '', n)}
															>
																<Glyph name="copy" size="sm" />
															</button>
														)}
														<span
															className="inline-grid size-7.5 place-items-center text-ink-3"
															data-tip={`Set by Stackstead${src ? ` from ${src.follows}` : ''}. It follows by itself.`}
														>
															<Glyph name="lock" size="sm" label="Kept by Stackstead" />
														</span>
													</>
												}
											/>
										)
									})}
								</Group>
								<Group
									title="Kept from .env.example"
									n={exampleShown.length}
									first={yoursShown.length + autoShown.length === 0}
									note="The value the app’s example file gave. Change one if it is wrong for this server."
								>
									{exampleShown.map(row)}
								</Group>
								{!anyShown && (
									<p data-match="var-empty" className="p-4.5 text-center text-ink-3">
										{reading
											? 'Reading what Stackstead sets…'
											: kind !== 'all' && tableRows.length > 0
												? 'Nothing matches. Choose All to see every variable.'
												: find
													? 'No variable called that.'
													: 'No variables yet.'}
									</p>
								)}
							</div>
							<MailCard parts={mailParts} />
						</div>
					)}
				</div>
				<aside
					aria-label="What to know"
					data-match="var-shelf"
					className={cn(
						'grid min-w-0 gap-4',
						!asText && needing > 0 ? 'sticky top-3 @max-desk:static @max-desk:row-start-1' : 'row-start-1',
					)}
				>
					{!asText && needing > 0 && (
						<section
							data-match="var-needs"
							aria-label="Needs a value"
							className="overflow-hidden rounded-card border border-warn-edge bg-surface shadow-panel max-page:rounded-13"
						>
							<div className="flex items-start gap-3 bg-warn-soft px-5.5 py-3.5 @max-fold:px-4">
								<Glyph name="alert" className="mt-0.5 flex-none text-warn-ink" />
								<div>
									<p className="font-semibold">
										{needing === 1 ? 'One variable needs' : `${needing} variables need`} a value before {app}{' '}
										can deploy
									</p>
									<p className="mt-0.5 text-more text-ink-2">
										Leave one empty only if {app} runs without it.
									</p>
								</div>
							</div>
							<ul>
								{needsShown.map((v) => (
									<Need key={v.id} v={v} canChange={canChange} onSave={(val) => saveEdit(v, val)} />
								))}
								{wantedShown.map(([n, needs]) => (
									<Need
										key={n}
										v={{ name: n, secret: looksSecret(n, '') }}
										by={needs.map((x) => x.name).join(', ')}
										canChange={canChange}
										onSave={(val) => giveValue(n, val, needs)}
										onDrop={() => notNeeded(n, needs)}
									/>
								))}
							</ul>
						</section>
					)}
					<p data-match="var-say" className="px-1.5 text-more leading-edit text-ink-2">
						<Glyph name="lock" size="sm" className="mr-1.5 inline align-text-bottom" />
						Secrets stay hidden from the assistant. Changes take effect on the next deployment.
					</p>
				</aside>
			</div>

			<Confirm
				open={!!removing}
				onOpenChange={(o) => !o && setRemoving(null)}
				title={`Remove ${removing?.name ?? 'the variable'}?`}
				desc="Staged with your other changes: the app keeps the current value until the next deploy from the dashboard. Undo drops it."
				action="Remove"
				onConfirm={async () => {
					if (!removing) return
					await api(`${wsPath(w.id)}/variables/${removing.id}`, { method: 'DELETE' })
					toast(`Staged: remove ${removing.name}. It goes on the next deploy from the dashboard.`)
					await refresh()
				}}
			/>
		</div>
	)
}
