// A PostgreSQL part's databases (#733), in its Settings under Who reaches
// it: its main one, which every linked part gets as DATABASE_URL, and each
// other one, its own address (DATABASE_URL_<NAME>) for the parts linked to
// it. All are backed up and restored with the part. Add a database needs
// an admin (database.add); linking a part to one needs a developer
// (database.link with its name).
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { LinkIcon, PlusIcon, XIcon } from 'lucide-react'
import { useId, useState } from 'react'
import { toast } from 'sonner'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { Confirm, useLast } from '@/components/confirm'
import { Table } from '@/components/table'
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
import { Spinner } from '@/components/ui/spinner'
import type { DatabaseCtx } from '@/routes/apps/part/database/Connect'
import { atLeast } from '@/workspace'

/** One of a part's other databases and the parts linked to it. */
export type OtherDatabase = { name: string; variable: string; parts: { id: string; name: string }[] }

type List = { main: string; most: number; databases: OtherDatabase[] }

const NAME = /^[a-z][a-z0-9_]{0,39}$/

/** Why a name cannot be a new database's, or ''. */
export function nameProblem(name: string, taken: string[]): string {
	if (!name) return ''
	if (!NAME.test(name)) return 'Start with a small letter; use only small letters, digits and _, at most 40.'
	if (name === 'postgres' || name.startsWith('template'))
		return `PostgreSQL keeps the name ${name} for itself.`
	if (taken.includes(name)) return `There is already a database called ${name}.`
	return ''
}

type Row = { name: string; main: boolean; variable: string; parts: { id: string; name: string }[] }

export function PartDatabases({ c }: { c: DatabaseCtx }) {
	const qc = useQueryClient()
	const key = ['part-databases', c.w.id, c.s.id]
	const q = useQuery({
		queryKey: key,
		queryFn: () => api<List>(`/api/v1/workspaces/${c.w.id}/databases/${c.s.id}/databases`),
	})
	const [adding, setAdding] = useState(false)
	const [linking, setLinking] = useState<OtherDatabase | null>(null)
	const [unlinking, setUnlinking] = useState<{ db: string; part: { id: string; name: string } } | null>(null)
	const lastUnlink = useLast(unlinking)
	const lastLink = useLast(linking)
	const admin = atLeast(c.w.role, 'admin')
	const canLink = atLeast(c.w.role, 'developer')
	const refresh = () =>
		Promise.all([
			qc.invalidateQueries({ queryKey: key }),
			qc.invalidateQueries({ queryKey: ['projects', c.w.id, c.s.projectId, 'map'] }),
		])
	const link = (database: string, serviceIds: string[], unlink?: boolean) =>
		api(`/api/v1/workspaces/${c.w.id}/databases/${c.s.id}/link`, {
			method: 'POST',
			body: unlink ? { serviceIds, database, unlink: true } : { serviceIds, database },
		}).then(refresh)

	const list = q.data
	const rows: Row[] = list
		? [
				{ name: list.main, main: true, variable: 'DATABASE_URL', parts: [] },
				...list.databases.map((d) => ({ ...d, main: false })),
			]
		: []
	const apps = (c.env?.services ?? []).filter((x) => x.kind === 'app')

	return (
		<section aria-label="Databases in it">
			<div className="mb-3 flex items-start justify-between gap-3">
				<div className="min-w-0">
					<h2 className="text-sm font-semibold tracking-tight">Databases in it</h2>
					<p className="mt-1 max-w-170 text-note text-ink-3">
						{`Every linked part gets ${list?.main ?? 'its main database'} as DATABASE_URL. Each other database is its own address, for the parts linked to it. All of them are backed up and restored with ${c.s.name}.`}
					</p>
				</div>
				{admin && list && (
					<Button size="sm" variant="outline" className="shrink-0" onClick={() => setAdding(true)}>
						<PlusIcon data-icon="inline-start" />
						Add a database
					</Button>
				)}
			</div>
			{q.isPending ? (
				<p role="status" className="text-ink-2">
					Looking at its databases…
				</p>
			) : q.isError ? (
				<div className="space-y-3">
					<FormError>{q.error.message}</FormError>
					<Button size="sm" variant="outline" onClick={() => q.refetch()}>
						Try again
					</Button>
				</div>
			) : (
				<div className="overflow-x-auto">
					<Table
						label="Databases in it"
						rows={rows}
						rowKey={(r) => r.name}
						empty=""
						cols={[
							{
								id: 'name',
								h: 'Database',
								cell: (r) => <span className="font-mono font-medium">{r.name}</span>,
							},
							{
								id: 'gets',
								h: 'Address',
								cell: (r) => <span className="font-mono text-note">{r.variable}</span>,
							},
							{
								id: 'parts',
								h: 'Parts linked',
								cell: (r) =>
									r.main ? (
										<span className="text-note text-ink-3">Every linked part</span>
									) : r.parts.length === 0 ? (
										<span className="text-note text-ink-3">None yet</span>
									) : (
										<span className="flex flex-wrap gap-1.5">
											{r.parts.map((p) => (
												<span
													key={p.id}
													className="inline-flex items-center gap-1 rounded-md border px-1.5 py-0.5 text-note"
												>
													{p.name}
													{canLink && (
														<button
															type="button"
															aria-label={`Unlink ${p.name} from ${r.name}`}
															className="text-ink-3 hover:text-ink"
															onClick={() => setUnlinking({ db: r.name, part: p })}
														>
															<XIcon className="size-3" />
														</button>
													)}
												</span>
											))}
										</span>
									),
							},
							{
								id: 'actions',
								h: <span className="sr-only">Actions</span>,
								className: 'text-right',
								cell: (r) =>
									canLink &&
									!r.main && (
										<Button
											size="sm"
											variant="outline"
											aria-label={`Link a part to ${r.name}`}
											onClick={() => setLinking(r)}
										>
											<LinkIcon data-icon="inline-start" />
											Link a part
										</Button>
									),
							},
						]}
					/>
				</div>
			)}
			{admin && list && (
				<AddDialog
					c={c}
					open={adding}
					onOpenChange={setAdding}
					taken={[list.main, ...list.databases.map((d) => d.name)]}
					onAdded={refresh}
				/>
			)}
			{canLink && (
				<LinkToDialog
					db={lastLink}
					open={!!linking}
					onOpenChange={(o) => !o && setLinking(null)}
					candidates={apps.filter((a) => !lastLink?.parts.some((p) => p.id === a.id))}
					onLink={async (ids) => {
						if (!lastLink) return
						await link(lastLink.name, ids)
						const names = apps.filter((a) => ids.includes(a.id)).map((a) => a.name)
						toast.success(
							`Linked ${names.join(', ')} to ${lastLink.name}. ${names.length === 1 ? 'It gets' : 'They get'} ${lastLink.variable} with the next deploy.`,
						)
					}}
				/>
			)}
			<Confirm
				open={!!unlinking}
				onOpenChange={(o) => !o && setUnlinking(null)}
				title={`Unlink ${lastUnlink?.part.name} from ${lastUnlink?.db}?`}
				desc={`${lastUnlink?.part.name} loses ${lastUnlink?.db}'s address with its next deploy. It keeps ${c.s.name}'s main address. The database and its data are not changed.`}
				action="Unlink"
				onConfirm={async () => {
					if (!lastUnlink) return
					await link(lastUnlink.db, [lastUnlink.part.id], true)
					toast(`Unlinked ${lastUnlink.part.name} from ${lastUnlink.db}. It changes with its next deploy.`)
				}}
			/>
		</section>
	)
}

function AddDialog({
	c,
	open,
	onOpenChange,
	taken,
	onAdded,
}: {
	c: DatabaseCtx
	open: boolean
	onOpenChange: (o: boolean) => void
	taken: string[]
	onAdded: () => Promise<unknown>
}) {
	const id = useId()
	const [name, setName] = useState('')
	const [busy, setBusy] = useState(false)
	const [error, setError] = useState('')
	const problem = nameProblem(name, taken)
	const close = (o: boolean) => {
		if (!o) {
			setName('')
			setError('')
		}
		onOpenChange(o)
	}
	return (
		<Dialog open={open} onOpenChange={close}>
			<DialogContent className="sm:max-w-md">
				<DialogHeader>
					<DialogTitle>Add a database to {c.s.name}</DialogTitle>
					<DialogDescription>
						It runs in the same PostgreSQL, owned by the same user. A part linked to it gets its own address;
						it is backed up and restored with {c.s.name}.
					</DialogDescription>
				</DialogHeader>
				<div className="grid gap-1.5">
					<label htmlFor={id} className="text-ui font-medium">
						Name
					</label>
					<Input id={id} value={name} onChange={(e) => setName(e.target.value.trim())} autoComplete="off" />
					<p className="text-note text-ink-3">
						{problem ||
							(name
								? `A part linked to it gets DATABASE_URL_${name.toUpperCase()}.`
								: 'Small letters, digits and _.')}
					</p>
				</div>
				<FormError>{error}</FormError>
				<DialogFooter>
					<Button variant="outline" onClick={() => close(false)}>
						Cancel
					</Button>
					<Button
						disabled={!name || !!problem || busy}
						onClick={async () => {
							setBusy(true)
							setError('')
							try {
								const out = await api<{ started: boolean; name: string; waiting?: string }>(
									`/api/v1/workspaces/${c.w.id}/databases/${c.s.id}/databases`,
									{ method: 'POST', body: { name } },
								)
								await onAdded()
								if (out.waiting) toast(out.waiting)
								else
									toast.success(
										out.started
											? `Made ${out.name} in ${c.s.name}.`
											: `Added ${out.name}. It is made when ${c.s.name} first starts.`,
									)
								close(false)
							} catch (err) {
								setError(err instanceof Error ? err.message : 'Could not add it. Try again.')
							} finally {
								setBusy(false)
							}
						}}
					>
						{busy && <Spinner data-icon="inline-start" />}
						Add
					</Button>
				</DialogFooter>
			</DialogContent>
		</Dialog>
	)
}

function LinkToDialog({
	db,
	open,
	onOpenChange,
	candidates,
	onLink,
}: {
	db: OtherDatabase | null | undefined
	open: boolean
	onOpenChange: (o: boolean) => void
	candidates: { id: string; name: string }[]
	onLink: (ids: string[]) => Promise<void>
}) {
	const [picked, setPicked] = useState<string[]>([])
	const [busy, setBusy] = useState(false)
	const [error, setError] = useState('')
	const close = (o: boolean) => {
		if (!o) {
			setPicked([])
			setError('')
		}
		onOpenChange(o)
	}
	return (
		<Dialog open={open} onOpenChange={close}>
			<DialogContent className="sm:max-w-md">
				<DialogHeader>
					<DialogTitle>Link a part to {db?.name}</DialogTitle>
					<DialogDescription>
						The part gets {db?.variable} at its next deploy, beside the main address.
					</DialogDescription>
				</DialogHeader>
				{candidates.length === 0 ? (
					<p className="text-ui text-ink-3">Every part is already linked to it, or there is none yet.</p>
				) : (
					<div className="grid gap-1.5 text-ui">
						{candidates.map((a) => (
							<label
								key={a.id}
								htmlFor={`link-db-${a.id}`}
								className="flex cursor-pointer items-center gap-2.5 rounded-md border p-2.5"
							>
								<Checkbox
									id={`link-db-${a.id}`}
									checked={picked.includes(a.id)}
									onCheckedChange={(on) =>
										setPicked((p) => (on ? [...p, a.id] : p.filter((x) => x !== a.id)))
									}
									aria-label={a.name}
								/>
								<span className="font-medium">{a.name}</span>
							</label>
						))}
					</div>
				)}
				<FormError>{error}</FormError>
				<DialogFooter>
					<Button variant="outline" onClick={() => close(false)}>
						Cancel
					</Button>
					<Button
						disabled={!picked.length || busy}
						onClick={async () => {
							setBusy(true)
							setError('')
							try {
								await onLink(picked)
								close(false)
							} catch (err) {
								setError(err instanceof Error ? err.message : 'Could not link. Try again.')
							} finally {
								setBusy(false)
							}
						}}
					>
						{busy && <Spinner data-icon="inline-start" />}
						Link
					</Button>
				</DialogFooter>
			</DialogContent>
		</Dialog>
	)
}
