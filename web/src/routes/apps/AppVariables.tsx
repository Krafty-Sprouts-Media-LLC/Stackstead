// An app's Variables, one list (redesign/v6/views/vars2.js, #900). Each
// variable is shown once and says where it applies: every part (said once, so
// no label), or only the parts it names. A part picker shows what one part
// really gets: the shared variables that reach it and its own, its own winning
// over a shared one with the same name. Groups: Needs a value, Yours, Set by
// Stackstead (read from each part, read only), Kept from .env.example. The
// databases' own settings are not here; they live on the database's page.
import { useQueries, useQuery, useQueryClient } from '@tanstack/react-query'
import { EyeIcon, EyeOffIcon, LockIcon, PlusIcon } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'
import { DATA_ROLES, type MapPart } from '@/api/app-map'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { Empty } from '@/components/empty'
import { EVERY_PART, PartPick, type PickPart } from '@/components/part-pick'
import { Section } from '@/components/section'
import { Button } from '@/components/ui/button'
import { MailSwitch } from '@/routes/apps/part/settings/MailSwitch'
import {
	envVarsQuery,
	type ResolvedVar,
	serviceVarsQuery,
	type VarEntry,
	wsPath,
} from '@/routes/services/queries'
import { atLeast, useCurrentWorkspace } from '@/workspace'

/** A part as this tab needs it: which role it plays decides if it runs code. */
export type PartRef = Pick<MapPart, 'id' | 'name' | 'role' | 'kind'>

/** The group a variable is in. */
export type Group = 'needs' | 'yours' | 'example'

/** The group of a variable: empty ones need a value; a copied example value has its own group. */
export function groupOf(v: VarEntry): Group {
	if (!v.set) return 'needs'
	if (v.fromExample) return 'example'
	return 'yours'
}

/** The parts a variable reaches, by what the server says (#900). A variable with no scope gets one from its place. */
export function scopeOf(v: VarEntry): 'all' | 'parts' | 'part' {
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
			(v.serviceId == null && (scopeOf(v) === 'all' || (v.limitedTo ?? []).includes(partId))),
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
	}
}

/** Names that usually hold a secret; a new variable with such a name is kept secret. */
const SECRET_NAME = /PASS|SECRET|TOKEN|KEY|PRIVATE|CREDENTIAL/i

/** The staged mark, in v6's words. */
const STAGED: Record<string, string> = {
	added: 'New, not live yet',
	changed: 'Changed, not live yet',
	deleted: 'Removed, not live yet',
}

/** The whole app's variables in one list, as the part picker shows them. */
export function AppVariables({ envId, parts }: { envId: string; parts: PartRef[] }) {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const canChange = atLeast(w.role, 'developer')
	const admin = atLeast(w.role, 'admin')
	const q = useQuery(envVarsQuery(w.id, envId))
	const codeParts = parts.filter((p) => p.kind !== 'outside' && !DATA_ROLES.includes(p.role))
	const dataIds = new Set(parts.filter((p) => DATA_ROLES.includes(p.role)).map((p) => p.id))
	const names = new Map(parts.map((p) => [p.id, p.name]))
	const per = useQueries({ queries: codeParts.map((p) => serviceVarsQuery(w.id, p.id)) })

	const [view, setView] = useState(EVERY_PART)
	const [shown, setShown] = useState<Record<string, string>>({})
	const [name, setName] = useState('')
	const [value, setValue] = useState('')
	const [applyTo, setApplyTo] = useState(EVERY_PART)
	const [keepLimit, setKeepLimit] = useState<string[] | null>(null)
	const [busy, setBusy] = useState(false)
	const [error, setError] = useState('')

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

	/** Fills the add form with a variable, so saving the same name and reach changes its value. */
	const change = (v: VarEntry) => {
		setName(v.name)
		setValue('')
		const s = scopeOf(v)
		setKeepLimit(s === 'parts' ? (v.limitedTo ?? []) : null)
		setApplyTo(s === 'part' && v.serviceId ? v.serviceId : EVERY_PART)
		setError('')
	}

	const save = async () => {
		const n = name.trim()
		if (!n) {
			setError('Type a name first, for example SMTP_HOST.')
			return
		}
		setBusy(true)
		setError('')
		try {
			await api(`${wsPath(w.id)}/environments/${envId}/variables`, {
				method: 'POST',
				body: {
					name: n,
					value,
					secret: SECRET_NAME.test(n),
					...(applyTo !== EVERY_PART ? { serviceId: applyTo } : {}),
					...(keepLimit ? { limitedTo: keepLimit } : {}),
				},
			})
			setName('')
			setValue('')
			setKeepLimit(null)
			await refresh()
			toast('Saved. It takes effect with the next deploy.')
		} catch (e) {
			setError(e instanceof Error ? e.message : 'The variable was not saved. Try again.')
		} finally {
			setBusy(false)
		}
	}

	const row = (v: VarEntry) => {
		const applies = appliesText(v, names)
		const pending = v.pending ? STAGED[v.pending] : null
		const isSecret = v.secret
		const text = !v.set ? 'Empty' : isSecret ? (shown[v.id] ?? '••••••••••••') : (v.value ?? '')
		return (
			<li
				key={`${v.id}`}
				className={`flex flex-col gap-x-4 gap-y-0.5 py-3 md:flex-row md:items-center ${v.pending === 'deleted' ? 'line-through' : ''}`}
			>
				<div className="min-w-0 md:w-57.5 md:shrink-0">
					<p className="font-mono text-ui font-medium break-all">{v.name}</p>
					{applies && (
						<span className="mt-1 inline-block rounded-full bg-brand-soft px-2 text-note text-brand">
							{applies}
						</span>
					)}
					{pending && <p className="text-note text-warn-ink">{pending}</p>}
				</div>
				<p className={`min-w-0 font-mono text-ui break-all md:flex-1 ${!v.set ? 'text-ink-3' : ''}`}>
					{text}
				</p>
				<div className="flex items-center justify-end gap-1 md:shrink-0">
					{isSecret && v.set && admin && (
						<Button
							variant="ghost"
							size="sm"
							onClick={() =>
								shown[v.id]
									? setShown((x) => {
											const c = { ...x }
											delete c[v.id]
											return c
										})
									: reveal(v)
							}
							aria-label={`${shown[v.id] ? 'Hide' : 'Show'} ${v.name}`}
						>
							{shown[v.id] ? <EyeOffIcon className="size-4" /> : <EyeIcon className="size-4" />}
						</Button>
					)}
					{canChange && (
						<Button variant="ghost" size="sm" onClick={() => change(v)}>
							{v.set ? 'Change' : 'Set'}
						</Button>
					)}
				</div>
			</li>
		)
	}

	const group = (title: string, list: VarEntry[], hint?: string) =>
		list.length > 0 && (
			<Section title={title} count={list.length} hint={hint}>
				<ul className="divide-y divide-line">{list.map(row)}</ul>
			</Section>
		)

	return (
		<div className="grid gap-11">
			<div className="flex flex-wrap items-center justify-between gap-3">
				<PartPick label="Part" parts={pickParts} value={view} onChange={setView} />
			</div>
			<p className="max-w-155 text-ink-3">
				{view === EVERY_PART
					? `${total} ${total === 1 ? 'variable' : 'variables'} for the app's parts that run code. A variable with no label goes to every part.`
					: `What ${names.get(view) ?? 'this part'} gets: the shared variables that reach it and its own. Its own wins over a shared one with the same name.`}{' '}
				Secrets are sealed and never shown to the assistant. A change waits for the next deploy.
			</p>

			{total === 0 && <Empty title="No variables yet." />}
			{group('Needs a value', groups.needs, 'Deploy waits for these.')}
			{group('Yours', groups.yours)}
			{autoRows.length > 0 && (
				<Section
					title="Set by Stackstead"
					count={autoRows.length}
					hint="Made from its parts and its address. They follow by themselves. Read only."
				>
					<ul className="divide-y divide-line">
						{autoRows.map(([n, { v, parts: on }]) => (
							<li key={n} className="flex flex-col gap-x-4 gap-y-0.5 py-3 md:flex-row md:items-center">
								<div className="min-w-0">
									<p className="font-mono text-ui font-medium break-all">{n}</p>
									<p className="text-note text-ink-3">
										{view === EVERY_PART && on.length === codeParts.length && codeParts.length > 1
											? 'Every part'
											: on.join(', ')}
									</p>
								</div>
								<p className="min-w-0 font-mono text-ui break-all">
									{v.secret ? '••••••••••••' : (v.value ?? '')}
								</p>
								<span className="justify-self-end text-ink-3">
									<LockIcon className="size-4" aria-label="Kept by Stackstead" />
								</span>
							</li>
						))}
					</ul>
				</Section>
			)}
			{group(
				'Kept from .env.example',
				groups.example,
				"The value the app's example file gave. Change one if it is wrong here.",
			)}

			{mailParts.length > 0 && (
				<Section
					title="Mail"
					hint="Send email through the workspace's mail. Takes effect at the next deploy."
				>
					<div className="grid gap-4">
						{mailParts.map((p) => (
							<div key={p.id}>
								<p className="text-note text-ink-3">{p.name}</p>
								<MailSwitch serviceId={p.id} />
							</div>
						))}
					</div>
				</Section>
			)}
			{dataIds.size > 0 && (
				<p className="small text-ink-3 max-w-160">
					The databases keep their own settings (user, password, memory) on their own pages.
				</p>
			)}

			{canChange && (
				<Section title="Add one" hint="Saving a name that already exists here changes its value.">
					<div className="flex flex-col gap-2 md:flex-row md:items-start">
						<input
							aria-label="Name"
							className="h-9 rounded-lg border border-line bg-surface px-3 font-mono text-ui text-ink"
							placeholder="NAME"
							value={name}
							onChange={(e) => setName(e.target.value)}
						/>
						<input
							aria-label="Value"
							className="h-9 rounded-lg border border-line bg-surface px-3 font-mono text-ui text-ink"
							placeholder="value"
							value={value}
							onChange={(e) => setValue(e.target.value)}
						/>
						<select
							aria-label="Applies to"
							className="h-9 rounded-lg border border-line bg-surface px-2 text-ui text-ink"
							value={keepLimit ? 'kept' : applyTo}
							disabled={keepLimit !== null}
							onChange={(e) => setApplyTo(e.target.value)}
						>
							{keepLimit ? (
								<option value="kept">Named parts</option>
							) : (
								<>
									<option value={EVERY_PART}>Every part</option>
									{codeParts.map((p) => (
										<option key={p.id} value={p.id}>
											{p.name} only
										</option>
									))}
								</>
							)}
						</select>
						<Button onClick={save} disabled={busy}>
							{busy ? (
								'Adding…'
							) : (
								<>
									<PlusIcon className="size-4" />
									Add
								</>
							)}
						</Button>
					</div>
					{keepLimit && (
						<p className="mt-2 text-note text-ink-3">
							This keeps its named parts.{' '}
							<button type="button" className="link" onClick={() => setKeepLimit(null)}>
								Stop keeping them
							</button>
						</p>
					)}
					<FormError>{error}</FormError>
				</Section>
			)}
		</div>
	)
}
