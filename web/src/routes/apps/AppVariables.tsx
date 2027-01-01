// An app's Variables, one row for each name (redesign/variables, #2478, #2479; #900, #975). A row
// says who reads its value, or how many values it has; opening it shows each with its parts. A part
// chosen at the top shows what that part really reads: its own value before the one for every part.
// Groups: Needs a value, Yours, Set by Stackstead (read from each part, read only, each saying where
// it comes from), Kept from .env.example. A change is staged and shows what it was; Undo drops one
// name's changes; Change opens a panel that asks which parts get the value. Its pieces are in
// variable-rows.tsx, and what goes together is worked out in variable-names.ts.
// Edit as .env shows the same values as text, and a whole .env can be pasted
// into Add (#969). The databases' own settings live on the database's page.
import { useQueries, useQuery, useQueryClient } from '@tanstack/react-query'
import { type FormEvent, type ReactNode, useRef, useState } from 'react'
import { toast } from 'sonner'
import { DATA_ROLES, type MapPart } from '@/api/app-map'
import { projectsQuery, type StagedChange, serviceQuery, stagedQuery } from '@/api/apps'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { Confirm } from '@/components/confirm'
import { Glyph } from '@/components/glyph'
import { Go } from '@/components/link'
import { Panel } from '@/components/panel'
import { EVERY_PART } from '@/components/part-pick'
import { noAutofill } from '@/components/secret-input'
import { Seg } from '@/components/seg'
import { Button } from '@/components/ui/button'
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
	emptyOn,
	groupNames,
	listed,
	type NameGroup,
	type NameValue,
	type Reach,
	scopeOf,
	whoReads,
} from '@/routes/apps/variable-names'
import {
	type Editing,
	INPUT,
	InPreviews,
	NameBlock,
	NameRow,
	RowAct,
	Shown,
	UnusedBanner,
	UseSharedPanel,
	VariablePanel,
	WarnLine,
} from '@/routes/apps/variable-rows'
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
	/** Saves it; false when it was refused, and what was typed stays (#2405). */
	onSave: (value: string) => Promise<boolean>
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
			if (await onSave(value.trim())) setValue('')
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

/** What the table shows: every name, those with empty values in the way, the secret ones, or those that wait for a deploy. */
type Kind = 'all' | 'empty' | 'secrets' | 'pending'

/** The whole app's variables in one list, as the part picker shows them. */
export function AppVariables({
	app = 'The app',
	envId,
	parts,
	part,
}: {
	/** The app's name, as the page says it ("before Telema can deploy"). */
	app?: string
	envId: string
	parts: PartRef[]
	/** The part whose own list is shown, from the address (?part=); the whole app's when absent. */
	part?: string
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

	// The part chosen at the top of the page; one that keeps data has none of its own here.
	const view = (part && codeParts.find((p) => p.name === part || p.id === part)?.id) || EVERY_PART
	const [shown, setShown] = useState<Record<string, string>>({})
	const [editing, setEditing] = useState<Editing | null>(null)
	const [removing, setRemoving] = useState<Editing | null>(null)
	const [fixing, setFixing] = useState(false)
	const [asText, setAsText] = useState(false)
	const [edited, setEdited] = useState<{ view: string; text: string } | null>(null)
	const [query, setQuery] = useState('')
	const [kind, setKind] = useState<Kind>('all')
	const [name, setName] = useState('')
	const [value, setValue] = useState('')
	// Where Add puts a new one: the part being looked at, until another is picked.
	const [picked, setApplyTo] = useState<string | null>(null)
	const applyTo = picked ?? view
	const [busy, setBusy] = useState(false)
	const [error, setError] = useState('')
	const [notes, setNotes] = useState<string[]>([])

	if (q.isPending) return <p className="text-ink-3">Reading the variables…</p>
	if (q.isError) return <p className="text-ink-3">The variables could not be read. {q.error.message}</p>

	const mailParts = codeParts.filter((p) => p.kind === 'app' && (view === EVERY_PART || p.id === view))
	// A database's own settings are on its page, not in this list.
	const all = (q.data ?? []).filter((v) => !(v.serviceId && dataIds.has(v.serviceId)))
	const rows = view === EVERY_PART ? all : partView(all, view)
	const needs = rows.filter((v) => groupOf(v) === 'needs')
	// One row for each name (#2478): for the whole app, or as one part reads it.
	const set = all.filter((v) => v.set)
	const byName = new Map(groupNames(set, codeParts).map((g) => [g.name, g]))
	const nameRows =
		view === EVERY_PART
			? [...byName.values()]
			: groupNames(
					set.filter((v) =>
						v.serviceId ? v.serviceId === view : scopeOf(v) === 'all' || (v.limitedTo ?? []).includes(view),
					),
					codeParts.filter((p) => p.id === view),
					// Only what this part reads: the shared value its own stands before is not one.
				).map((g) => ({ ...g, values: g.values.filter((x) => x.parts.length > 0) }))
	const isExample = (g: NameGroup) => g.rows.every((v) => v.fromExample)
	const yours = nameRows.filter((g) => !isExample(g))
	const example = nameRows.filter(isExample)
	// The names whose value for every part is hidden by empty ones (#2479).
	const hidden = nameRows.filter((g) => g.unused.length > 0)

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
	const auto = new Map<
		string,
		{ v: ResolvedVar; parts: string[]; values: { value?: string; parts: string[] }[] }
	>()
	per.forEach((r, i) => {
		const part = codeParts[i]
		if (!part || (view !== EVERY_PART && part.id !== view)) return
		for (const v of r.data ?? []) {
			if (v.source !== 'automatic') continue
			const had = auto.get(v.name) ?? { v, parts: [], values: [] }
			auto.set(v.name, had)
			had.parts.push(part.id)
			// A secret's value is not sent, so its parts stand together.
			const same = had.values.find((x) => x.value === v.value)
			if (same) same.parts.push(part.id)
			else had.values.push({ value: v.value, parts: [part.id] })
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

	const reveal = async (vs: VarEntry[]) => {
		try {
			for (const v of vs) {
				const r = await api<{ value: string }>(`${wsPath(w.id)}/variables/${v.id}/reveal`, { method: 'POST' })
				setShown((x) => ({ ...x, [v.id]: r.value }))
			}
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
			return true
		} catch (e) {
			toast(e instanceof Error ? e.message : 'The variable was not saved. Try again.')
			return false
		}
	}

	/** Lets a secret into previews, or keeps it out again (#2199). On is asked first, and its box says what failed. */
	const setInPreviews = async (vs: VarEntry[], on: boolean) => {
		const v = vs[0]
		try {
			for (const x of vs)
				await api(`${wsPath(w.id)}/variables/${x.id}/in-previews`, { method: 'POST', body: { on } })
		} catch (e) {
			await refresh()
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

	/** Gives a variable with no value yet its first one: same name, same reach. */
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
			await refresh()
			const text = keptAsText(v.name, val, r, v.secret)
			toast(`Saved. It takes effect with the next deploy.${text ? ` ${text}` : ''}`)
			return true
		} catch (e) {
			toast(e instanceof Error ? e.message : 'The variable was not saved. Try again.')
			return false
		}
	}

	/**
	 * Saves the panel: one value for the parts chosen, all of it or none (#2478). The parts shown go
	 * with it, so a part that joined the app since is not changed unseen (#1244).
	 */
	const saveFor = async (e: Editing, val: string, to: string[]) => {
		const { name: n, secret } = e.group
		const r = await api<Saved | undefined>(`${wsPath(w.id)}/environments/${envId}/variables/set-for`, {
			method: 'POST',
			body: { name: n, value: val, secret, parts: to, shown: codeParts.map((p) => p.id) },
		})
		setEditing(null)
		await refresh()
		const text = keptAsText(n, val, r, secret)
		toast(`Saved. It takes effect with the next deploy.${text ? ` ${text}` : ''}`)
	}

	/** Takes the parts' empty values away, so they read the one set for every part (#2479). */
	const takeShared = async (gs: NameGroup[]) => {
		await api(`${wsPath(w.id)}/environments/${envId}/variables/use-shared`, {
			method: 'POST',
			body: { ids: gs.flatMap((g) => g.unused.map((u) => u.id)) },
		})
		await refresh()
		toast(
			`${gs.length === 1 ? `The value you set for ${gs[0].name} is used` : `${gs.length} values are used`} from the next deploy.`,
		)
	}

	/**
	 * Drops one name's staged changes on the server; nothing else staged is
	 * touched. A variable never live goes altogether, so its button says
	 * Remove. The words follow what the server did (#1060).
	 */
	const undo = async (g: NameGroup, fresh: boolean) => {
		try {
			const r = await api<{ discarded?: number }>(`${wsPath(w.id)}/environments/${envId}/staged/discard`, {
				method: 'POST',
				body: { ids: g.staged.map((v) => v.id) },
			})
			await refresh()
			if (r?.discarded === 0) toast(`${g.name} was not changed: it has nothing waiting to undo.`)
			else toast(fresh ? `${g.name} is removed.` : `${g.name} is as it was.`)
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
				// A name that is here keeps what it is: a secret stays one, whatever its new
				// value looks like, and a file stays a file (#2314).
				const was = all.find((v) => v.name === l.name && here(v))
				const secret =
					was?.secret ?? (looksSecret(l.name, l.value) || all.some((v) => v.name === l.name && v.secret))
				const asFile = was?.asFile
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

	/** Who reads one value; one that every part has replaced says so. */
	const readBy = (x: NameValue) => {
		if (x.parts.length) return listed(x.parts.map((id) => names.get(id) ?? ''))
		return scopeOf(x.row) === 'all' ? 'Every part, but none reads it' : 'No part'
	}

	/** Opens the panel on one value, or on the whole name when its parts read different ones. */
	const openEdit = (g: NameGroup, x?: NameValue) => {
		// In one part's view the row is that part's: its value, for that part.
		const whole = byName.get(g.name) ?? g
		setEditing({
			group: whole,
			row: x?.row,
			parts: x ? x.parts : codeParts.map((p) => p.id),
			rows: (x?.rows ?? whole.rows).filter((v) => v.pending !== 'deleted'),
		})
	}

	/** What else is wrong with a name's values: each line once. */
	const warnsOf = (g: NameGroup) => {
		const out: { key: string; text: ReactNode; act?: ReactNode }[] = []
		if (g.gone) return out
		if (g.unused.length)
			out.push({
				key: 'empty',
				text: (
					<>
						<b>
							Empty on{' '}
							{emptyOn(
								g.unused.map((u) => u.part),
								codeParts,
							)}
							.
						</b>{' '}
						The value you set for every part is not used there.
					</>
				),
				act: canChange && (
					<Button
						variant="outline"
						size="sm"
						aria-label={`Use the value for every part of ${g.name}`}
						onClick={() =>
							takeShared([g]).catch((e) =>
								toast(e instanceof Error ? e.message : 'Nothing was changed. Try again.'),
							)
						}
					>
						Use it
					</Button>
				),
			})
		for (const { row: v } of g.values) {
			if (v.secret && v.weak && !out.some((x) => x.key === v.weak))
				out.push({ key: v.weak, text: weakText(v) })
			if (!v.secret && v.value && pointsAtLocalhost(v.value) && !out.some((x) => x.key === 'localhost'))
				out.push({
					key: 'localhost',
					text: (
						<>
							<b>{v.name}</b> points at <span className="font-mono">localhost</span>. Inside a part, that is
							only the part itself, not this server or your computer. If it means a database, link the
							database instead.
						</>
					),
				})
		}
		const own = g.values.filter((x) => x.row.set && !x.row.fromExample)
		const forAll = own.some((x) => !x.row.serviceId)
		const said =
			own.length > 0 &&
			out.length === 0 &&
			replaces(
				g.name,
				forAll ? 'every part' : listed(own.flatMap((x) => x.parts).map((id) => names.get(id) ?? '')),
			)
		if (said) out.push({ key: 'replaces', text: said })
		return out
	}

	const row = (g: NameGroup) => {
		const one = g.values.length === 1 ? g.values[0] : undefined
		const text = (x: NameValue) => (x.row.secret ? shown[x.row.id] : x.row.value)
		const hiddenRows = g.values.filter((x) => x.row.secret && !x.empty).map((x) => x.row)
		const isShown = hiddenRows.every((v) => shown[v.id] != null)
		const changed = g.staged.length === 1 && !g.secret ? change(g.staged[0]) : undefined
		const was = changed?.change === 'changed' && changed.before != null ? ` It was ${changed.before}.` : ''
		// Never live: nothing to go back to, so it is removed (#1060).
		const fresh = g.staged.length > 0 && g.rows.every((v) => v.pending === 'added')
		const inPart = view !== EVERY_PART
		const own = inPart && !!one?.row.serviceId && !one.row.follows
		return (
			<NameRow
				key={g.name}
				name={g.name}
				secret={g.secret}
				staged={g.staged.length > 0}
				gone={g.gone}
				notes={[
					g.staged.length > 0
						? g.gone
							? 'Goes with the next deployment.'
							: `Waits for the next deployment.${was}`
						: own && g.shared && !one.empty && 'Its own, in place of the value for every part',
				]}
				previews={g.rows.some((v) => v.secret && v.inPreviews)}
				value={one && <Shown empty={one.empty} secret={one.row.secret} text={text(one)} />}
				values={
					one
						? undefined
						: g.values.map((x) => ({
								key: x.row.id,
								who: readBy(x),
								value: <Shown empty={x.empty} secret={x.row.secret} text={text(x)} />,
								onChange: canChange && !g.staged.length ? () => openEdit(g, x) : undefined,
							}))
				}
				where={
					!one
						? 'By part'
						: !inPart
							? one.parts.length
								? whoReads(one.parts, codeParts)
								: readBy(one)
							: own
								? 'Its own'
								: scopeOf(one.row) === 'all'
									? 'Set for every part'
									: 'Set for some parts'
				}
				whereTitle={one && !inPart ? readBy(one) : undefined}
				acts={
					<>
						{hiddenRows.length > 0 && admin && (
							<RowAct
								icon={isShown ? 'eyeoff' : 'eye'}
								tip={isShown ? 'Hide' : 'Show the value. It is recorded in Activity.'}
								label={`${isShown ? 'Hide' : 'Show'} ${g.name}`}
								onClick={() =>
									isShown
										? setShown((x) =>
												Object.fromEntries(
													Object.entries(x).filter(([id]) => !hiddenRows.some((v) => v.id === id)),
												),
											)
										: reveal(hiddenRows.filter((v) => shown[v.id] == null))
								}
							/>
						)}
						{one && !one.empty && text(one) != null && (
							<RowAct
								icon="copy"
								tip="Copy the value"
								label={`Copy ${g.name}`}
								onClick={() => copy(text(one) ?? '', g.name)}
							/>
						)}
						{canChange &&
							(g.staged.length > 0 ? (
								<Button
									variant="ghost"
									size="sm"
									aria-label={`${fresh ? 'Remove' : 'Undo'} ${g.name}`}
									onClick={() => undo(g, fresh)}
								>
									{fresh ? 'Remove' : 'Undo'}
								</Button>
							) : (
								<RowAct
									icon="pencil"
									tip="Change the value"
									label={`Change ${g.name}`}
									brand
									onClick={() => openEdit(g, one)}
								/>
							))}
					</>
				}
				warns={warnsOf(g)}
			/>
		)
	}

	/** Whether previews may use the secret the panel is open on; its parts' values are let in together. */
	const previewsOf = (e: Editing) => {
		const secrets = e.rows.filter((v) => v.secret && !v.follows && !v.empty)
		if (!secrets.length || !env || env.pullRequest) return null
		// Read from the list as it is now, so the switch shows what was just saved.
		const now = secrets.map((v) => all.find((x) => x.id === v.id) ?? v)
		return (
			<InPreviews
				name={e.group.name}
				on={now.every((v) => v.inPreviews)}
				production={!!env.production}
				admin={admin}
				onSet={(on) => setInPreviews(now, on)}
			/>
		)
	}

	/** Which parts lose a value that is to be removed. */
	const goesFrom = (e: Editing) => {
		const ids = codeParts
			.map((p) => p.id)
			.filter((id) =>
				e.group.values.some((x) => x.parts.includes(id) && x.rows.some((v) => e.rows.includes(v))),
			)
		if (!ids.length) return 'No part reads it.'
		return ids.length === codeParts.length
			? 'Every part loses this value.'
			: `${listed(ids.map((id) => names.get(id) ?? ''))} ${ids.length === 1 ? 'loses' : 'lose'} this value.`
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
	const needsShown = needs.filter(found)
	const wantedShown = [...wanted].filter(([n]) => !find || n.toLowerCase().includes(find.toLowerCase()))
	const needing = needsShown.length + wantedShown.length
	const foundName = (g: NameGroup) => g.rows.some(found)
	const yoursFound = yours.filter(foundName)
	const autoFound = autoRows.filter(([n, { v, values }]) =>
		values.some((x) => found({ name: n, value: x.value, secret: v.secret })),
	)
	const exampleFound = example.filter(foundName)
	const emptyFound = [...yoursFound, ...exampleFound].filter((g) => g.unused.length > 0).length
	// The filter goes when the last empty value does.
	const show: Kind = kind === 'empty' && emptyFound === 0 ? 'all' : kind
	const isKind = (x: { secret?: boolean; staged?: unknown[]; unused?: unknown[] }) =>
		show === 'all' || (show === 'secrets' ? x.secret : !!(show === 'empty' ? x.unused : x.staged)?.length)
	const yoursShown = yoursFound.filter(isKind)
	const autoShown = autoFound.filter(([, { v }]) => isKind(v))
	const exampleShown = exampleFound.filter(isKind)
	// What Stackstead sets is read part by part: no counts, and no "none", until all of it is here.
	const reading = per.some((r) => r.isPending)
	const tableRows = [
		...[...yoursFound, ...exampleFound].map((g) => ({ secret: g.secret, staged: g.staged.length > 0 })),
		...autoFound.map(([, { v }]) => ({ secret: v.secret, staged: false })),
	]
	const counted = (name: string, n: number) => (reading ? name : `${name} · ${n}`)
	const anyShown = yoursShown.length + autoShown.length + exampleShown.length > 0

	// The .env view: what is in the file, and what is left out of it and why.
	const secretsOut = [...new Set(rows.filter((v) => v.secret && v.set).map((v) => v.name))]
	const emptyOut = needs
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
							<UnusedBanner groups={hidden} canChange={canChange} onUse={() => setFixing(true)} />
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
										value={show}
										onChange={setKind}
										options={[
											['all', counted('All', tableRows.length)],
											...(emptyFound > 0 ? [['empty', counted('Empty', emptyFound)] as [Kind, string]] : []),
											['secrets', counted('Secrets', tableRows.filter((x) => x.secret).length)],
											['pending', counted('Pending', tableRows.filter((x) => x.staged).length)],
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
								{canChange && (
									<form
										data-match="var-addrow"
										aria-label="Add a variable"
										onSubmit={add}
										className="grid grid-cols-vars items-center gap-x-4.5 gap-y-1.5 border-t border-line bg-fill px-5.5 py-2.75 @max-fold:grid-cols-fold @max-fold:px-4"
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
													{p.name}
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
								<NameBlock title="Yours" n={yoursShown.length}>
									{yoursShown.map(row)}
								</NameBlock>
								<NameBlock title="Set by Stackstead" n={autoShown.length} note="They follow by themselves.">
									{autoShown.map(([n, { v, values, parts: on }]) => {
										const src = sourceOf(n, parts)
										const href = src?.partId ? partHref(projects.data, w.id, src.partId) : undefined
										const next = addressAtNextDeploy(
											n,
											on.map((id) => names.get(id) ?? ''),
											parts,
										)
										const many = values.length > 1
										return (
											<NameRow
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
												value={<Shown secret={v.secret} text={v.value} />}
												values={
													many
														? values.map((x) => ({
																key: x.parts[0],
																who: listed(x.parts.map((id) => names.get(id) ?? '')),
																value: <Shown text={x.value} />,
															}))
														: undefined
												}
												where={view !== EVERY_PART ? '' : many ? 'By part' : whoReads(on, codeParts)}
												whereTitle={listed(on.map((id) => names.get(id) ?? ''))}
												acts={
													<>
														{!v.secret && !many && v.value && (
															<RowAct
																icon="copy"
																tip="Copy the value"
																label={`Copy ${n}`}
																onClick={() => copy(v.value ?? '', n)}
															/>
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
								</NameBlock>
								<NameBlock title="Kept from .env.example" n={exampleShown.length}>
									{exampleShown.map(row)}
								</NameBlock>
								{!anyShown && (
									<p data-match="var-empty" className="p-4.5 text-center text-ink-3">
										{reading
											? 'Reading what Stackstead sets…'
											: show !== 'all' && tableRows.length > 0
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

			{editing && (
				<VariablePanel
					key={editing.group.name}
					app={app}
					editing={editing}
					parts={codeParts}
					onClose={() => setEditing(null)}
					onSave={(val, to) => saveFor(editing, val, to)}
					onRemove={() => {
						setRemoving(editing)
						setEditing(null)
					}}
					previews={previewsOf(editing)}
				/>
			)}
			{fixing && (
				<UseSharedPanel
					app={app}
					groups={hidden}
					parts={codeParts}
					onClose={() => setFixing(false)}
					onUse={async (gs) => {
						await takeShared(gs)
						setFixing(false)
					}}
				/>
			)}
			<Confirm
				open={!!removing}
				onOpenChange={(o) => !o && setRemoving(null)}
				title={`Remove ${removing?.group.name ?? 'the variable'}?`}
				desc={`${removing ? goesFrom(removing) : ''} Staged with your other changes: the app keeps the current value until the next deploy from the dashboard. Undo drops it.`}
				action="Remove"
				onConfirm={async () => {
					if (!removing) return
					try {
						for (const v of removing.rows)
							await api(`${wsPath(w.id)}/variables/${v.id}`, { method: 'DELETE' })
					} finally {
						await refresh()
					}
					toast(`Staged: remove ${removing.group.name}. It goes on the next deploy from the dashboard.`)
				}}
			/>
		</div>
	)
}
