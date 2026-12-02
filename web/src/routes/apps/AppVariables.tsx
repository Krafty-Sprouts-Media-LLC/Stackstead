// An app's Variables, one list (redesign/v6/views/vars2.js, #900, #975). Each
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
import { EyeIcon, EyeOffIcon, LockIcon, PlusIcon, TriangleAlertIcon } from 'lucide-react'
import { type FormEvent, type ReactNode, useRef, useState } from 'react'
import { toast } from 'sonner'
import { DATA_ROLES, type MapPart } from '@/api/app-map'
import { projectsQuery, type StagedChange, stagedQuery } from '@/api/apps'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { Confirm } from '@/components/confirm'
import { Empty } from '@/components/empty'
import { Go } from '@/components/link'
import { EVERY_PART, PartPick, type PickPart } from '@/components/part-pick'
import { Section } from '@/components/section'
import { Button } from '@/components/ui/button'
import {
	envChanges,
	formatEnv,
	looksLikeEnv,
	looksSecret,
	parseEnv,
	pointsAtLocalhost,
} from '@/routes/apps/env-text'
import { partHref } from '@/routes/apps/PartChoice'
import { appMailQuery, MailSwitch } from '@/routes/apps/part/settings/MailSwitch'
import {
	envVarsQuery,
	type ResolvedVar,
	serviceVarsQuery,
	type VarEntry,
	wsPath,
} from '@/routes/services/queries'
import { atLeast, useCurrentWorkspace } from '@/workspace'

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
 * The parts a variable reaches, by what the server says (#900). A variable with
 * no scope gets one from its place. 'none': limited only to parts since removed.
 */
export function scopeOf(v: VarEntry): 'all' | 'parts' | 'part' | 'none' {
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

/** Where a variable applies, in words, when it is not every part; null when every part gets it. */
export function appliesText(v: VarEntry, names: Map<string, string>): string | null {
	switch (scopeOf(v)) {
		case 'all':
			return null
		case 'part':
			return `${names.get(v.serviceId ?? '') ?? 'One part'} only`
		case 'parts':
			return `${(v.limitedTo ?? []).map((id) => names.get(id) ?? 'A part').join(', ')} only`
		case 'none':
			return 'No part gets it: the parts it was for were removed. Delete it, or add it again for the parts that need it.'
	}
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
	}
	return null
}

/** The staged mark, in v6's words. */
const STAGED: Record<string, string> = {
	added: 'New, not live yet',
	changed: 'Changed, not live yet',
	deleted: 'Removed, not live yet',
}

/** The shared look of every list row: name, value, actions; one grid for all four groups. */
function Line({
	staged,
	gone,
	name,
	value,
	acts,
	below,
}: {
	staged?: boolean
	gone?: boolean
	name: ReactNode
	value: ReactNode
	acts?: ReactNode
	below?: ReactNode
}) {
	// The note goes under the row, never beside it: inside the one-line row it
	// took the width and left the value one letter wide (#1060).
	return (
		<li
			className={`relative py-3 ${staged ? 'before:absolute before:inset-y-2.5 before:-left-3 before:w-0.75 before:rounded-sm before:bg-warn' : ''} ${gone ? 'text-ink-3 line-through' : ''}`}
		>
			<div data-row className="flex flex-wrap items-center gap-x-4 gap-y-1 md:flex-nowrap">
				<div className="order-1 min-w-0 flex-1 basis-0 md:w-57.5 md:flex-none">{name}</div>
				<div className="order-3 w-full min-w-0 font-mono text-ui break-all md:order-2 md:w-auto md:min-w-40 md:flex-1">
					{value}
				</div>
				<div className="order-2 flex shrink-0 items-center justify-end gap-1 md:order-3">{acts}</div>
			</div>
			{below && <div className="mt-1.5">{below}</div>}
		</li>
	)
}

/** A warning under a row: Stackstead's words for what the person set. */
function Warn({ children }: { children: ReactNode }) {
	return (
		<p className="flex items-start gap-2 rounded-lg bg-warn-soft px-2.5 py-2 text-note text-ink">
			<TriangleAlertIcon className="mt-0.5 size-4 shrink-0 text-warn-ink" aria-hidden="true" />
			<span>{children}</span>
		</p>
	)
}

/** What the server says of a saved value's references (#1197, #1216). */
type Saved = { expand?: boolean; kept?: 'secret' | 'file' | 'before' | 'unknown' | 'asked' | '' }

/** The ${NAME} references in a value, as the server reads them; $${ is text. */
const refNames = (value: string) => [
	...new Set(
		[...value.replaceAll('$${', '').matchAll(/\$\{([A-Za-z_][A-Za-z0-9_]*)(?::?[-?][^}]*)?\}/g)].map(
			(m) => m[1],
		),
	),
]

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
	const refs = (l: T) =>
		[...l.value.replaceAll('$${', '').matchAll(/\$\{([A-Za-z_][A-Za-z0-9_]*)/g)]
			.map((m) => m[1])
			.filter((n) => n !== l.name && byName.has(n))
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

/** The name of a row, with its notes under it. */
function Name({ name, notes }: { name: string; notes: ReactNode[] }) {
	return (
		<>
			<p className="font-mono text-ui font-medium break-all">{name}</p>
			{notes.filter(Boolean).map((n, i) => (
				// biome-ignore lint/suspicious/noArrayIndexKey: notes are a fixed short list per row.
				<p key={i} className="text-note text-ink-3">
					{n}
				</p>
			))}
		</>
	)
}

/** The inline edit of one variable: a real form, so Enter saves. */
function EditLine({
	v,
	others,
	onSave,
	onCancel,
}: {
	v: VarEntry
	others: string[]
	onSave: (value: string) => Promise<void>
	onCancel: () => void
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
		<form onSubmit={submit} className="grid gap-1.5">
			<div className="flex items-center gap-2">
				<input
					ref={field}
					// biome-ignore lint/a11y/noAutofocus: the person just asked to change this value.
					autoFocus
					aria-label={`New value for ${v.name}`}
					className="h-9 min-w-0 flex-1 rounded-lg border border-line bg-surface px-3 font-mono text-ui text-ink"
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
			</div>
			{others.length > 1 && (
				<p className="text-note font-sans text-ink-3">
					Changes it for {others.join(' and ')}, at the next deploy.
				</p>
			)}
		</form>
	)
}

/** Mail: one switch per part that can send, shown only once a part's mail setting has been read. */
function MailSection({ parts }: { parts: PartRef[] }) {
	const w = useCurrentWorkspace()
	const reads = useQueries({ queries: parts.map((p) => appMailQuery(w.id, p.id)) })
	if (parts.length === 0 || !reads.some((r) => r.data)) return null
	return (
		<Section title="Mail" hint="Send email through the workspace's mail. Takes effect at the next deploy.">
			{parts.map((p) => (
				<MailSwitch key={p.id} serviceId={p.id} label={parts.length > 1 ? p.name : undefined} />
			))}
		</Section>
	)
}

/** The whole app's variables in one list, as the part picker shows them. */
export function AppVariables({ envId, parts }: { envId: string; parts: PartRef[] }) {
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
	const per = useQueries({ queries: codeParts.map((p) => serviceVarsQuery(w.id, p.id)) })

	const [view, setView] = useState(EVERY_PART)
	const [shown, setShown] = useState<Record<string, string>>({})
	const [editing, setEditing] = useState<string | null>(null)
	const [removing, setRemoving] = useState<VarEntry | null>(null)
	const [asText, setAsText] = useState(false)
	const [draft, setDraft] = useState('')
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
	const byName = (a: VarEntry, b: VarEntry) => a.name.localeCompare(b.name)
	const groups = {
		needs: rows.filter((v) => groupOf(v) === 'needs').sort(byName),
		yours: rows.filter((v) => groupOf(v) === 'yours').sort(byName),
		example: rows.filter((v) => groupOf(v) === 'example').sort(byName),
	}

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
	const autoRows = [...auto.entries()].sort(([a], [b]) => a.localeCompare(b))
	const total = rows.length + autoRows.length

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
			applyTo === EVERY_PART ? scopeOf(v) === 'all' : v.serviceId === applyTo && scopeOf(v) === 'part'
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
				const r = await setOne({
					name: l.name,
					value: l.value,
					secret,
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

	/** The values the text view shows: each name once, not secret, for the part picked. */
	const textRows = () =>
		rows.filter(
			(v) => !v.secret && v.set && v.pending !== 'deleted' && (view !== EVERY_PART || scopeOf(v) === 'all'),
		)
	const openText = () => {
		setDraft(
			formatEnv(
				textRows().map((v) => ({ name: v.name, value: v.value ?? '' })),
				rows.filter((v) => v.secret && v.set).map((v) => v.name),
			),
		)
		setAsText(true)
		setError('')
		setNotes([])
	}
	const saveText = async () => {
		const mine = textRows()
		const before = mine.map((v) => ({ name: v.name, value: v.value ?? '' }))
		const read = parseEnv(draft)
		const secretNames = new Set(rows.filter((v) => v.secret).map((v) => v.name))
		const changes = envChanges(before, read.lines).filter((l) => !secretNames.has(l.name))
		const left = read.lines.filter((l) => secretNames.has(l.name)).map((l) => l.name)
		setBusy(true)
		setError('')
		const failed: string[] = []
		const typed: string[] = []
		let n = 0
		for (const l of namesFirst(changes)) {
			const had = mine.find((v) => v.name === l.name)
			// In one part's view, a changed shared value is saved as that part's own; the
			// shared one, which other parts read, stays.
			const own = view !== EVERY_PART && (!had || scopeOf(had) !== 'part')
			try {
				const secret = had ? had.secret : looksSecret(l.name, l.value)
				const r = await setOne({
					name: l.name,
					value: l.value,
					secret,
					...(own ? { serviceId: view } : {}),
					...(!own && had && scopeOf(had) === 'part' && had.serviceId ? { serviceId: had.serviceId } : {}),
					...(!own && had && scopeOf(had) === 'parts'
						? { limitedTo: had.limitedTo ?? [], limitedToWas: had.limitedTo ?? [] }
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

	const row = (v: VarEntry) => {
		const applies = view === EVERY_PART ? appliesText(v, names) : null
		const isSecret = v.secret
		const c = change(v)
		const text = !v.set ? 'Empty' : isSecret ? (shown[v.id] ?? '••••••••••••') : (v.value ?? '')
		const reach = reachNames(v, codeParts)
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
				<Warn>
					{v.weak === 'name' ? (
						<>
							<b>{v.name}</b> is the app’s own name, so it is not hidden in the logs (it would blank that word
							everywhere). Use a generated secret instead.
						</>
					) : (
						<>
							<b>{v.name}</b> is a short secret and easy to guess. Use a longer, generated one.
						</>
					)}
				</Warn>
			) : !v.secret && v.value && pointsAtLocalhost(v.value) && v.pending !== 'deleted' ? (
				<Warn>
					<b>{v.name}</b> points at <span className="font-mono">localhost</span>. Inside a part, that is only
					the part itself, not this server or your computer. If it means a database, link the database
					instead.
				</Warn>
			) : groupOf(v) === 'yours' && v.pending !== 'deleted' ? (
				(() => {
					const msg = replaces(
						v.name,
						scopeOf(v) === 'part' ? (names.get(v.serviceId ?? '') ?? 'this part') : 'every part',
					)
					return msg ? <Warn>{msg}</Warn> : null
				})()
			) : null
		const isEditing = editing === v.id
		return (
			<Line
				key={v.id}
				staged={!!v.pending}
				gone={v.pending === 'deleted'}
				name={
					<Name
						name={v.name}
						notes={[
							applies && (
								<span className="inline-block rounded-full bg-brand-soft px-2 text-brand">{applies}</span>
							),
							own && 'Its own, over the shared value',
							overridingNames.length > 0 && `${overridingNames.join(', ')} has its own`,
							mark && (
								<span className="text-warn-ink">
									{mark}
									{v.pending === 'changed' && scopeOf(v) === 'all' && reach.length > 1
										? `. Changes it for ${reach.join(' and ')}`
										: ''}
								</span>
							),
						]}
					/>
				}
				value={
					isEditing ? (
						<EditLine
							v={v}
							others={reach}
							onSave={(val) => saveEdit(v, val)}
							onCancel={() => setEditing(null)}
						/>
					) : (
						<span className={!v.set ? 'font-sans text-ink-3' : ''}>{text}</span>
					)
				}
				acts={
					isEditing ? null : (
						<>
							{isSecret && v.set && admin && (
								<Button
									variant="ghost"
									size="sm"
									onClick={() =>
										shown[v.id]
											? setShown((x) => {
													const n = { ...x }
													delete n[v.id]
													return n
												})
											: reveal(v)
									}
									aria-label={`${shown[v.id] ? 'Hide' : 'Show'} ${v.name}`}
								>
									{shown[v.id] ? <EyeOffIcon className="size-4" /> : <EyeIcon className="size-4" />}
								</Button>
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
										<Button
											variant="ghost"
											size="sm"
											aria-label={`${v.set ? 'Change' : 'Set'} ${v.name}`}
											onClick={() => setEditing(v.id)}
										>
											{v.set ? 'Change' : 'Set'}
										</Button>
										{v.set && (
											<Button
												variant="ghost"
												size="sm"
												aria-label={`Remove ${v.name}`}
												onClick={() => setRemoving(v)}
											>
												Remove
											</Button>
										)}
									</>
								))}
						</>
					)
				}
				below={warn}
			/>
		)
	}

	const group = (title: string, list: VarEntry[], hint?: string, note?: ReactNode) =>
		list.length > 0 && (
			<Section title={title} count={list.length} hint={hint} note={note}>
				<ul className="divide-y divide-line">{list.map(row)}</ul>
			</Section>
		)

	const viewName = names.get(view) ?? 'this part'
	const dbLinks = dataParts.map((d, i) => {
		const href = partHref(projects.data, w.id, d.id)
		return (
			<span key={d.id}>
				{i > 0 && (i === dataParts.length - 1 ? ' and ' : ', ')}
				{href ? (
					<Go href={href} className="underline underline-offset-2 hover:text-ink">
						{d.name}
					</Go>
				) : (
					d.name
				)}
			</span>
		)
	})
	const newName = name.trim()
	const newWarn =
		!looksLikeEnv(name) && newName
			? replaces(newName, applyTo === EVERY_PART ? 'every part' : (names.get(applyTo) ?? 'this part'))
			: null

	return (
		<div className="grid gap-6.5">
			<div>
				<div className="flex flex-wrap items-center justify-between gap-3">
					<PartPick
						label="Part"
						parts={pickParts}
						value={view}
						onChange={(v) => {
							setView(v)
							setAsText(false)
						}}
					/>
					{canChange && (
						<Button variant="ghost" size="sm" onClick={() => (asText ? setAsText(false) : openText())}>
							{asText ? 'Back to the list' : 'Edit as .env'}
						</Button>
					)}
				</div>
				<p className="mt-3 max-w-155 text-ink-3">
					{view === EVERY_PART ? (
						`${total} ${total === 1 ? 'variable' : 'variables'} for the app's ${codeParts.length === 1 ? 'one part' : `${codeParts.length} parts`} that run code. Each one goes to every part unless its line says otherwise.`
					) : (
						<>
							What <b className="text-ink">{viewName}</b> gets: the shared variables and its own. Its own wins
							over a shared one with the same name.
						</>
					)}{' '}
					Secrets are sealed and never shown to the assistant. A change waits for the next deploy.
				</p>
			</div>

			{asText ? (
				<Section
					title={`${view === EVERY_PART ? 'Every part' : viewName}, as a .env`}
					hint={`Secrets and what Stackstead sets are left out. Saving stages every changed line; nothing changes until the next deploy.${view === EVERY_PART ? '' : ' A changed shared value is saved as this part’s own.'} A line taken out is not removed: use Remove in the list.`}
				>
					<textarea
						aria-label=".env"
						className="min-h-65 w-full rounded-lg border border-line bg-surface p-3 font-mono text-ui leading-relaxed text-ink"
						value={draft}
						onChange={(e) => setDraft(e.target.value)}
					/>
					<FormError>{error}</FormError>
					<div className="mt-2.5 flex gap-2">
						<Button onClick={saveText} disabled={busy}>
							{busy ? 'Saving…' : 'Save the changes'}
						</Button>
						<Button variant="ghost" onClick={() => setAsText(false)}>
							Cancel
						</Button>
					</div>
				</Section>
			) : (
				<>
					{total === 0 && <Empty title="No variables yet." />}
					{group(
						'Needs a value',
						groups.needs,
						'Deploy waits for these. Leave one empty only if the app runs without it.',
						<span className="text-warn-ink">Deploy waits until these have a value.</span>,
					)}
					{group('Yours', groups.yours)}
					{autoRows.length > 0 && (
						<Section
							title="Set by Stackstead"
							count={autoRows.length}
							hint="Made from its parts and its address. They follow by themselves: move the database and DATABASE_URL follows. Read only."
						>
							<ul className="divide-y divide-line">
								{autoRows.map(([n, { v, parts: on }]) => {
									const src = sourceOf(n, parts)
									const href = src?.partId ? partHref(projects.data, w.id, src.partId) : undefined
									const partial = view === EVERY_PART && on.length < codeParts.length
									return (
										<Line
											key={n}
											name={
												<Name
													name={n}
													notes={[
														partial && (
															<span className="inline-block rounded-full bg-brand-soft px-2 text-brand">
																{on.join(', ')} only
															</span>
														),
														src &&
															(href && src.partName ? (
																<>
																	From{' '}
																	<Go href={href} className="underline underline-offset-2 hover:text-ink">
																		{src.partName}
																	</Go>
																</>
															) : (
																src.text
															)),
														addressAtNextDeploy(n, on, parts),
													]}
												/>
											}
											value={v.secret ? '••••••••••••' : (v.value ?? '')}
											acts={
												<span
													className="inline-grid size-8 place-items-center text-ink-3"
													title={`Set by Stackstead${src ? `. ${src.text}` : ''}. It follows by itself.`}
												>
													<LockIcon className="size-4" aria-label="Kept by Stackstead" />
												</span>
											}
										/>
									)
								})}
							</ul>
						</Section>
					)}
					{group(
						'Kept from .env.example',
						groups.example,
						"The value the app's example file gave. Change one if it is wrong here.",
					)}

					<MailSection parts={mailParts} />
					{dataParts.length > 0 && (
						<p className="max-w-160 text-note text-ink-3">
							{dbLinks} {dataParts.length === 1 ? 'keeps its' : 'keep their'} own settings (user, password,
							memory) on {dataParts.length === 1 ? 'its' : 'their'} own page
							{dataParts.length === 1 ? '' : 's'}. Here is only what the app gets from{' '}
							{dataParts.length === 1 ? 'it' : 'them'}.
						</p>
					)}

					{canChange && (
						<Section
							title="Add one"
							hint="Paste a whole .env into the name box to add every line at once. Lines starting with # are skipped."
						>
							<form onSubmit={add} className="flex flex-col gap-2 md:flex-row md:items-start">
								<textarea
									aria-label="Name"
									rows={1}
									className="min-h-9 resize-y rounded-lg border border-line bg-surface px-3 py-1.5 font-mono text-ui text-ink md:w-57.5"
									placeholder="NAME, or paste a .env"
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
									aria-label="Value"
									className="h-9 min-w-0 rounded-lg border border-line bg-surface px-3 font-mono text-ui text-ink md:flex-1"
									placeholder="value"
									value={value}
									disabled={looksLikeEnv(name)}
									onChange={(e) => setValue(e.target.value)}
								/>
								<select
									aria-label="Applies to"
									className="h-9 rounded-lg border border-line bg-surface px-2 text-ui text-ink md:w-37.5"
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
								<Button type="submit" disabled={busy}>
									{busy ? (
										'Adding…'
									) : (
										<>
											<PlusIcon className="size-4" />
											Add
										</>
									)}
								</Button>
							</form>
							{newWarn && (
								<div className="mt-2">
									<Warn>{newWarn}</Warn>
								</div>
							)}
							{notes.map((n) => (
								<p key={n} className="mt-2 text-note text-ink-3">
									{n}
								</p>
							))}
							<FormError>{error}</FormError>
						</Section>
					)}
				</>
			)}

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
