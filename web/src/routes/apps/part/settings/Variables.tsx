// Variables of a service (demo v4 service-settings EnvSection): three layers,
// each value showing where it comes from (automatic, shared by the
// environment, the service's own). Secrets show only "set"; owners and admins
// can reveal one, which is logged in Activity. Adding, changing and removing
// are staged until the next deploy from the dashboard. Also the required
// variables, with Upload .env.example.
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { FileUpIcon, PlusIcon, XIcon } from 'lucide-react'
import { useRef, useState } from 'react'
import { toast } from 'sonner'
import type { Service } from '@/api/apps'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { Confirm } from '@/components/confirm'
import { noAutofill, SecretInput } from '@/components/secret-input'
import { Section } from '@/components/section'
import { Table } from '@/components/table'
import { Tag } from '@/components/tag'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import {
	Dialog,
	DialogContent,
	DialogDescription,
	DialogFooter,
	DialogHeader,
	DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Skeleton } from '@/components/ui/skeleton'
import { Spinner } from '@/components/ui/spinner'
import { Textarea } from '@/components/ui/textarea'
import { cn } from '@/lib/utils'
import { MailSwitch } from '@/routes/apps/part/settings/MailSwitch'
import { ToneWord } from '@/routes/apps/part/tone'
import {
	envVarsQuery,
	type ResolvedVar,
	serviceVarsQuery,
	useRefreshService,
	type VarEntry,
	type VarSource,
	wsPath,
} from '@/routes/services/queries'
import { atLeast, useCurrentWorkspace } from '@/workspace'

const LAYER: Record<VarSource, string> = {
	automatic: 'Automatic',
	environment: 'Environment, shared',
	service: 'Service',
}

const NAME = /^[A-Za-z_][A-Za-z0-9_]*$/

type Row = ResolvedVar & { entry?: VarEntry; over?: boolean }

/** The variables section of the settings tab. */
export function VariablesSection({ s }: { s: Service }) {
	const w = useCurrentWorkspace()
	const admin = atLeast(w.role, 'admin')
	const resolved = useQuery(serviceVarsQuery(w.id, s.id))
	const entries = useQuery(envVarsQuery(w.id, s.environmentId))
	const refresh = useRefreshService()
	const qc = useQueryClient()
	const [shown, setShown] = useState<Record<string, string>>({})
	const [revealing, setRevealing] = useState<string | null>(null)
	const [add, setAdd] = useState(false)
	const [removing, setRemoving] = useState<VarEntry | null>(null)
	const [error, setError] = useState('')

	const mine = (e: VarEntry) => e.serviceId === s.id
	const shared = (e: VarEntry) => e.serviceId == null && (!e.limitedTo?.length || e.limitedTo.includes(s.id))
	const list = entries.data ?? []
	const entryFor = (v: ResolvedVar) =>
		list.find(
			(e) =>
				e.name === v.name && (v.source === 'service' ? mine(e) : v.source === 'environment' && shared(e)),
		)
	const rows: Row[] = (resolved.data ?? []).map((v) => ({ ...v, entry: entryFor(v) }))
	// Shared values a service value overrides, so nobody wonders why they are not used.
	for (const e of list)
		if (shared(e) && rows.some((r) => r.name === e.name && r.source === 'service'))
			rows.push({
				name: e.name,
				source: 'environment',
				value: e.value,
				secret: e.secret,
				entry: e,
				over: true,
			})
	// Removals still waiting for a deploy are no longer in the resolved list.
	for (const e of list)
		if ((mine(e) || shared(e)) && e.pending === 'deleted' && !rows.some((r) => r.entry?.id === e.id))
			rows.push({
				name: e.name,
				source: mine(e) ? 'service' : 'environment',
				secret: e.secret,
				value: e.value,
				entry: e,
			})
	rows.sort((a, b) => a.name.localeCompare(b.name) || Number(!!a.over) - Number(!!b.over))

	const done = async () => {
		await Promise.all([
			refresh(w.id, s.id, s.environmentId),
			qc.invalidateQueries({ queryKey: ['environments', w.id, s.environmentId, 'variables'] }),
		])
	}

	const reveal = async (e: VarEntry) => {
		setRevealing(e.id)
		setError('')
		try {
			const r = await api<{ value: string }>(`${wsPath(w.id)}/variables/${e.id}/reveal`, { method: 'POST' })
			setShown((x) => ({ ...x, [e.id]: r.value }))
			toast('Revealed. Revealing is recorded in Activity.')
		} catch (err) {
			setError(err instanceof Error ? err.message : 'The secret was not revealed. Try again.')
		} finally {
			setRevealing(null)
		}
	}

	const value = (r: Row) => {
		if (r.entry?.pending === 'deleted') return <span className="font-mono text-note text-ink-3">removed</span>
		if (r.secret) {
			const v = r.entry && shown[r.entry.id]
			if (v != null) return <span className="font-mono text-note break-all">{v}</span>
			return (
				<span className="inline-flex items-center gap-2">
					<span className="font-mono text-note text-ink-3">set</span>
					{admin && r.entry && (
						<Button
							size="xs"
							variant="ghost"
							disabled={revealing === r.entry.id}
							aria-label={`Reveal ${r.name}`}
							onClick={() => r.entry && reveal(r.entry)}
						>
							{revealing === r.entry.id && <Spinner data-icon="inline-start" />}
							Reveal
						</Button>
					)}
				</span>
			)
		}
		if (r.asFile) return <span className="text-note text-ink-3">Mounted as a file</span>
		return <span className="font-mono text-note break-all">{r.value ?? r.entry?.value ?? ''}</span>
	}

	return (
		<Section
			id="set-variables"
			title="Variables"
			hint="Three layers, each value shows where it comes from: automatic (made by Stackstead), shared by the environment, and the service's own. A service value wins over a shared one, and a shared one over an automatic one."
		>
			{s.kind === 'app' && <MailSwitch serviceId={s.id} />}
			<div className="mb-3 flex flex-wrap gap-2">
				<Button variant="outline" size="sm" onClick={() => setAdd(true)}>
					<PlusIcon data-icon="inline-start" />
					Add
				</Button>
			</div>
			<div className="-mx-4 overflow-x-auto border-y">
				{resolved.isPending || entries.isPending ? (
					<Skeleton className="m-4 h-16" role="status" aria-label="Loading variables" />
				) : resolved.isError || entries.isError ? (
					<div className="space-y-2 p-4">
						<FormError>{(resolved.error ?? entries.error)?.message}</FormError>
						<Button
							size="sm"
							variant="outline"
							onClick={() => {
								void resolved.refetch()
								void entries.refetch()
							}}
						>
							Try again
						</Button>
					</div>
				) : (
					<Table
						rows={rows}
						rowKey={(r) => `${r.source}:${r.name}:${r.over ? 'over' : ''}`}
						empty="No variables yet. Add one, or upload .env.example in Required variables below to list what the app needs."
						cols={[
							{
								id: 'k',
								h: 'Name',
								cell: (r) => (
									<>
										<span className={cn('font-mono text-note', r.over && 'text-ink-3 line-through')}>
											{r.name}
										</span>
										{r.entry?.asFile && (
											<span className="block text-tag text-ink-3">Mounted as a file at {r.entry.asFile}</span>
										)}
										{r.source !== 'automatic' && !r.over && replaces(r.name, !!s.settings.port) && (
											<span
												className={cn(
													'block text-tag',
													overridesLink(r.name) ? 'text-warn-ink' : 'text-ink-3',
												)}
											>
												{replaces(r.name, !!s.settings.port)}
											</span>
										)}
									</>
								),
							},
							{ id: 'v', h: 'Value', cell: value },
							{ id: 'src', h: 'Source', cell: (r) => <Tag>{LAYER[r.source] ?? r.source}</Tag> },
							{
								id: 'note',
								h: <span className="sr-only">Notes</span>,
								cell: (r) =>
									r.entry?.pending ? (
										<ToneWord tone="warn">Staged</ToneWord>
									) : r.over ? (
										<span className="text-note text-ink-3">Not used: the service sets it</span>
									) : null,
							},
							{
								id: 'act',
								h: <span className="sr-only">Actions</span>,
								className: 'text-right',
								cell: (r) =>
									r.source === 'service' && r.entry && r.entry.pending !== 'deleted' ? (
										<Button
											size="xs"
											variant="ghost"
											aria-label={`Remove ${r.name}`}
											onClick={() => setRemoving(r.entry ?? null)}
										>
											Remove
										</Button>
									) : null,
							},
						]}
					/>
				)}
			</div>
			<FormError>{error}</FormError>
			<p className="mt-2 text-note text-ink-3">
				Secrets are encrypted, shown only as set, never written to logs, and hidden from the assistant.{' '}
				{admin
					? 'As an owner or admin you can reveal one; revealing is recorded in Activity.'
					: 'Only owners and admins can reveal a secret.'}{' '}
				Shared variables are changed on the project page, for the whole environment.
			</p>

			<RequiredVars
				s={s}
				have={new Set(rows.filter((r) => !r.over && r.entry?.pending !== 'deleted').map((r) => r.name))}
			/>

			<AddVariable
				envId={s.environmentId}
				serviceId={s.id}
				owner={s.name}
				open={add}
				onOpenChange={setAdd}
				onDone={done}
				existing={list.filter(mine)}
			/>
			<Confirm
				open={!!removing}
				onOpenChange={(o) => !o && setRemoving(null)}
				title={`Remove ${removing?.name ?? 'the variable'}?`}
				desc="Staged with your other changes: the app keeps the current value until the next deploy from the dashboard."
				action="Remove"
				onConfirm={async () => {
					if (!removing) return
					await api(`${wsPath(w.id)}/variables/${removing.id}`, { method: 'DELETE' })
					toast(`Staged: remove ${removing.name}. It goes on the next deploy from the dashboard.`)
					await done()
				}}
			/>
		</Section>
	)
}

/**
 * Adds or changes a variable, staged. With serviceId it is the service's own;
 * without, it is shared by the environment (every service in it sees it).
 */
export function AddVariable({
	envId,
	serviceId,
	owner,
	open,
	onOpenChange,
	onDone,
	existing,
}: {
	envId: string
	serviceId?: string
	/** Who already has the variable: the service, or the environment. */
	owner: string
	open: boolean
	onOpenChange: (o: boolean) => void
	onDone: () => Promise<unknown>
	existing: VarEntry[]
}) {
	const w = useCurrentWorkspace()
	const [name, setName] = useState('')
	const [value, setValue] = useState('')
	const [secret, setSecret] = useState(false)
	const [asFile, setAsFile] = useState(false)
	const [path, setPath] = useState('')
	const [busy, setBusy] = useState(false)
	const [error, setError] = useState('')
	const was = existing.find((e) => e.name === name)
	const reset = () => {
		setName('')
		setValue('')
		setSecret(false)
		setAsFile(false)
		setPath('')
		setError('')
	}
	const save = async () => {
		setBusy(true)
		setError('')
		try {
			await api(`${wsPath(w.id)}/environments/${envId}/variables`, {
				method: 'POST',
				body: {
					...(serviceId ? { serviceId } : {}),
					name,
					value,
					secret,
					...(asFile ? { asFile: path || `/run/secrets/${name.toLowerCase()}` } : {}),
				},
			})
			toast(
				serviceId
					? `Staged ${name}. The app sees it after the next deploy from the dashboard.`
					: `Staged ${name}, shared in ${owner}. The parts that read it see it after the next deploy from the dashboard.`,
			)
			await onDone()
			reset()
			onOpenChange(false)
		} catch (e) {
			setError(e instanceof Error ? e.message : 'The variable was not saved. Try again.')
		} finally {
			setBusy(false)
		}
	}
	return (
		<Dialog
			open={open}
			onOpenChange={(o) => {
				if (!o) reset()
				onOpenChange(o)
			}}
		>
			<DialogContent className="sm:max-w-md">
				<DialogHeader>
					<DialogTitle>Add or change a variable</DialogTitle>
					<DialogDescription>
						Staged with your other changes. The app sees it after you deploy from the dashboard.
					</DialogDescription>
				</DialogHeader>
				<div className="space-y-3">
					<div className="space-y-1.5">
						<Label htmlFor="var-name">Name</Label>
						<Input
							id="var-name"
							className="font-mono"
							{...noAutofill}
							value={name}
							onChange={(e) => setName(e.target.value.replace(/[^A-Za-z0-9_]/g, '_'))}
							placeholder="SMTP_HOST"
						/>
						{was && (
							<p className="text-note text-ink-3">
								{owner} already has {name}; saving replaces its value.
							</p>
						)}
					</div>
					<div className="space-y-1.5">
						<Label htmlFor="var-value">Value</Label>
						{asFile ? (
							<Textarea
								id="var-value"
								{...noAutofill}
								rows={4}
								className="font-mono text-note"
								value={value}
								onChange={(e) => setValue(e.target.value)}
							/>
						) : secret ? (
							<SecretInput
								id="var-value"
								className="font-mono"
								value={value}
								onChange={(e) => setValue(e.target.value)}
							/>
						) : (
							<Input
								id="var-value"
								className="font-mono"
								value={value}
								onChange={(e) => setValue(e.target.value)}
								{...noAutofill}
							/>
						)}
					</div>
					<div className="flex items-center gap-2">
						<Checkbox id="var-secret" checked={secret} onCheckedChange={(c) => setSecret(!!c)} />
						<Label htmlFor="var-secret" className="text-ui font-normal">
							Secret (encrypted, shown only as set, hidden from logs and the assistant)
						</Label>
					</div>
					<div className="flex items-center gap-2">
						<Checkbox id="var-file" checked={asFile} onCheckedChange={(c) => setAsFile(!!c)} />
						<Label htmlFor="var-file" className="text-ui font-normal">
							Mount as a file instead of an environment variable
						</Label>
					</div>
					{asFile && (
						<div className="space-y-1.5">
							<Label htmlFor="var-path">Path inside the app</Label>
							<Input
								id="var-path"
								className="font-mono"
								{...noAutofill}
								value={path}
								onChange={(e) => setPath(e.target.value)}
								placeholder={`/run/secrets/${name.toLowerCase() || 'name'}`}
							/>
							<p className="text-note text-ink-3">
								For apps that read a key or certificate from a file. The file is read only.
							</p>
						</div>
					)}
					<FormError>{error}</FormError>
				</div>
				<DialogFooter>
					<Button variant="ghost" onClick={() => onOpenChange(false)}>
						Cancel
					</Button>
					<Button disabled={!NAME.test(name) || busy} onClick={save}>
						{busy && <Spinner data-icon="inline-start" />}
						Stage variable
					</Button>
				</DialogFooter>
			</DialogContent>
		</Dialog>
	)
}

/** Names the app needs; a deploy from the dashboard is blocked while one is missing from every layer. */
function RequiredVars({ s, have }: { s: Service; have: Set<string> }) {
	const w = useCurrentWorkspace()
	const refresh = useRefreshService()
	const names = s.settings.requiredVars ?? []
	const missing = names.filter((n) => !have.has(n))
	const [name, setName] = useState('')
	const [busy, setBusy] = useState(false)
	const [error, setError] = useState('')
	const file = useRef<HTMLInputElement>(null)

	const save = async (body: { names: string[]; envExample?: string }, what: (n: string[]) => string) => {
		setBusy(true)
		setError('')
		try {
			const r = await api<{ requiredVars: string[] | null }>(
				`${wsPath(w.id)}/services/${s.id}/required-vars`,
				{
					method: 'PUT',
					body,
				},
			)
			toast.success(what(r.requiredVars ?? []))
			await refresh(w.id, s.id, s.environmentId)
		} catch (e) {
			setError(e instanceof Error ? e.message : 'The list was not saved. Try again.')
		} finally {
			setBusy(false)
		}
	}

	return (
		<div className="mt-5">
			<div className="mb-2 flex flex-wrap items-center justify-between gap-2">
				<div>
					<p className="text-ui font-medium">Required variables</p>
					<p className="text-note text-ink-3">
						A deploy from the dashboard is blocked while one of these is missing from every layer.
					</p>
				</div>
				<Button size="sm" variant="outline" disabled={busy} onClick={() => file.current?.click()}>
					<FileUpIcon data-icon="inline-start" />
					Upload .env.example
				</Button>
				<input
					ref={file}
					type="file"
					accept=".example,.env,.txt,text/plain"
					className="hidden"
					aria-label=".env.example file"
					onChange={(e) => {
						const f = e.target.files?.[0]
						if (f)
							void f
								.text()
								.then((text) =>
									save(
										{ names, envExample: text },
										(next) =>
											`Took the names from .env.example (${next.length - names.length} new). Values in the file were ignored.`,
									),
								)
						e.target.value = ''
					}}
				/>
			</div>
			{names.length === 0 ? (
				<p className="rounded-lg border border-dashed px-3 py-4 text-center text-ui text-ink-3">
					No required variables yet. Upload the app's .env.example: only the names are taken, the values are
					ignored.
				</p>
			) : (
				<>
					<ul className="flex flex-wrap gap-1.5">
						{names.map((n) => (
							<li key={n} className="inline-flex items-center gap-1.5 rounded border px-1.5 py-0.5 text-note">
								<span className="font-mono">{n}</span>
								{have.has(n) ? <ToneWord tone="ok">set</ToneWord> : <ToneWord tone="err">missing</ToneWord>}
								<button
									type="button"
									aria-label={`Stop requiring ${n}`}
									className="text-ink-3 hover:text-ink"
									disabled={busy}
									onClick={() =>
										save({ names: names.filter((x) => x !== n) }, () => `${n} is no longer required.`)
									}
								>
									<XIcon className="size-3" />
								</button>
							</li>
						))}
					</ul>
					{missing.length > 0 && (
						<p className="mt-2 text-ui">
							<ToneWord tone="err">Blocks the deploy</ToneWord>{' '}
							<span className="text-ink-3">
								Missing {missing.join(', ')}. Add them above, or as shared variables of the environment.
							</span>
						</p>
					)}
				</>
			)}
			<form
				className="mt-2 flex flex-wrap gap-2"
				onSubmit={(e) => {
					e.preventDefault()
					const n = name.trim()
					if (!NAME.test(n) || names.includes(n)) return
					void save({ names: [...names, n] }, () => `${n} is now required.`).then(() => setName(''))
				}}
			>
				<Input
					aria-label="Required variable name"
					className="h-8 w-56 font-mono text-note"
					placeholder="SMTP_HOST"
					value={name}
					onChange={(e) => setName(e.target.value.replace(/[^A-Za-z0-9_]/g, '_'))}
				/>
				<Button
					type="submit"
					size="sm"
					variant="ghost"
					className="h-8"
					disabled={busy || !NAME.test(name.trim())}
				>
					Add name
				</Button>
			</form>
			<FormError>{error}</FormError>
		</div>
	)
}

const LINKED_ADDRESSES = ['DATABASE_URL', 'POSTGRES_URL', 'POSTGRESQL_URL', 'PG_URL', 'REDIS_URL']

/** A variable of this name takes the place of a linked database's address: shown amber (#899). */
export function overridesLink(name: string): boolean {
	return LINKED_ADDRESSES.includes(name)
}

/**
 * Says when a person's variable takes the place of one Stackstead sets
 * (#529), so it is not replaced without a word.
 */
export function replaces(name: string, hasPort: boolean): string {
	if ((name === 'PORT' || name === 'PUBLIC_URL') && hasPort) return 'Replaces the one Stackstead sets.'
	if (overridesLink(name))
		return 'Replaces the address Stackstead sets when a database is linked: the app may not reach it.'
	return ''
}
