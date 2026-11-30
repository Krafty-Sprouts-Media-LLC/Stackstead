// Deleted apps on Backups (#1031): a deleted app's backups are kept for 30
// days, and until then its line here says until when and offers Restore
// into a new app. The restore builds a new app (new parts, new databases
// with new passwords) and puts the data back; it never reuses the deleted
// app, and never takes a name already in use without asking.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { useState } from 'react'
import { toast } from 'sonner'
import { projectsQuery } from '@/api/apps'
import { type DeletedApp, deletedAppsQuery } from '@/api/backups'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { Go } from '@/components/link'
import { Section } from '@/components/section'
import { StateWord } from '@/components/state'
import { Button } from '@/components/ui/button'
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
import { untilDay } from '@/routes/apps/DeleteAppDialog'
import { useAppKey } from '@/routes/apps/PartChoice'

const size = (b: number) =>
	b >= 1024 ** 3 ? `${+(b / 1024 ** 3).toFixed(1)} GB` : `${Math.max(1, Math.round(b / 1024 ** 2))} MB`

/** The name a restore suggests: the deleted app's own, or "<name> restored" when that is taken. */
export function restoredName(name: string, taken: string[]): string {
	const used = new Set(taken.map((t) => t.trim().toLowerCase()))
	if (!used.has(name.toLowerCase())) return name
	for (let i = 1; ; i++) {
		const n = i === 1 ? `${name} restored` : `${name} restored ${i}`
		if (!used.has(n.toLowerCase())) return n
	}
}

/** Restore into a new app: asks for the new app's name, then starts. */
function RestoreDialog({ ws, a, onClose }: { ws: string; a: DeletedApp | null; onClose: () => void }) {
	const qc = useQueryClient()
	const navigate = useNavigate()
	const projects = useQuery(projectsQuery(ws))
	// Untouched, the name follows the list of apps as it loads: the deleted
	// app's own, or another when that is taken.
	const [typed, setName] = useState<string | null>(null)
	const taken = (projects.data ?? []).map((p) => p.name)
	const name = typed ?? (a ? restoredName(a.name, taken) : '')
	const clash = taken.some((t) => t.trim().toLowerCase() === name.trim().toLowerCase())
	const start = useMutation({
		mutationFn: () =>
			api<{ projectId: string; name: string }>(`/api/v1/workspaces/${ws}/backups/deleted/${a?.id}/restore`, {
				method: 'POST',
				body: { name: name.trim() },
			}),
		onSuccess: async (out) => {
			await qc.invalidateQueries({ queryKey: ['projects', ws] })
			await qc.invalidateQueries({ queryKey: ['backups', ws] })
			toast.success(
				`Restoring ${a?.name} into the new app ${out.name}. Its data goes back in over the next minutes.`,
			)
			onClose()
			await navigate({ to: '/$ws/backups', params: { ws } })
		},
	})
	return (
		<Dialog
			open={!!a}
			onOpenChange={(o) => {
				if (!o) {
					start.reset()
					setName(null)
					onClose()
				}
			}}
		>
			<DialogContent className="sm:max-w-md">
				<DialogHeader>
					<DialogTitle>Restore {a?.name} into a new app</DialogTitle>
					<DialogDescription>
						A new app is made as {a?.name} was: its parts, its settings and its variables. Its databases are
						new, with new passwords, and its data goes back in from its newest backups. Secrets come back by
						name only: you set their values before its apps start. Its own domains are not moved; add them to
						the new app.
					</DialogDescription>
				</DialogHeader>
				<form
					className="grid gap-4 text-ui"
					onSubmit={(e) => {
						e.preventDefault()
						if (name.trim() && !clash) start.mutate()
					}}
				>
					<div className="grid gap-1.5">
						<label htmlFor="restore-name" className="font-medium">
							Name of the new app
						</label>
						<Input
							id="restore-name"
							value={name}
							onChange={(e) => setName(e.target.value)}
							autoComplete="off"
						/>
						{clash ? (
							<p className="text-note text-err-ink">
								An app called {name.trim()} already exists. Choose another name.
							</p>
						) : (
							name.trim().toLowerCase() !== a?.name.toLowerCase() && (
								<p className="text-note text-ink-3">
									An app called {a?.name} already exists, so the new app has another name.
								</p>
							)
						)}
					</div>
					<FormError>{start.error?.message}</FormError>
					<DialogFooter>
						<Button
							type="button"
							variant="outline"
							onClick={() => {
								setName(null)
								onClose()
							}}
						>
							Cancel
						</Button>
						<Button type="submit" disabled={!name.trim() || clash || start.isPending}>
							{start.isPending && <Spinner data-icon="inline-start" />}
							Restore into a new app
						</Button>
					</DialogFooter>
				</form>
			</DialogContent>
		</Dialog>
	)
}

/** How its newest restore into a new app went, under its line. */
function RestoreLine({ ws, a }: { ws: string; a: DeletedApp }) {
	const appKey = useAppKey()
	const r = a.restore
	if (!r) return null
	if (r.state === 'preparing')
		return (
			<p role="status" className="mt-0.5 flex items-center gap-1.5 text-note text-ink-2">
				<Spinner className="size-3" />
				Putting its data back into {r.project || 'the new app'}…
			</p>
		)
	if (r.state === 'failed')
		return (
			<p className="mt-0.5 text-note text-err-ink">
				The restore into {r.project || 'a new app'} stopped: {r.error}
			</p>
		)
	return (
		<p className="mt-0.5 text-note text-ink-2">
			Restored into{' '}
			{r.projectId && r.project ? (
				<Go href={`/${ws}/apps/${appKey(r.projectId)}`} className="font-medium hover:underline">
					{r.project}
				</Go>
			) : (
				'a new app, since deleted'
			)}
			. {r.detail}
		</p>
	)
}

/** The deleted apps whose backups are kept, with Restore into a new app; nothing when there are none. */
export function DeletedApps({ ws, admin }: { ws: string; admin: boolean }) {
	const q = useQuery(deletedAppsQuery(ws))
	const [restoring, setRestoring] = useState<DeletedApp | null>(null)
	const apps = q.data ?? []
	if (apps.length === 0) return null
	return (
		<div className="mt-9">
			<Section
				title="Deleted apps"
				badge={
					<span className="text-ui font-normal text-ink-3 tabular-nums">
						{apps.length} app{apps.length === 1 ? '' : 's'}
					</span>
				}
			>
				<ul className="divide-y divide-line">
					{apps.map((a) => (
						<li key={a.id} className="py-3">
							<div className="flex flex-wrap items-center gap-x-3.5 gap-y-2">
								<div className="min-w-50 flex-1">
									<p className="font-semibold">{a.name}</p>
									<p className="text-note text-ink-3">
										Deleted {untilDay(a.deletedAt)}
										{a.deletedBy ? ` by ${a.deletedBy}` : ''}. {a.parts.map((p) => p.name).join(', ')}:{' '}
										{a.points} restore point{a.points === 1 ? '' : 's'}
										{a.bytes ? `, ${size(a.bytes)}` : ''}.
									</p>
									<RestoreLine ws={ws} a={a} />
								</div>
								{a.state === 'removing' ? (
									<StateWord tone="off" className="text-note">
										{a.deleteNow
											? 'Its backups are being deleted, as asked'
											: 'Its 30 days ended: its backups are being deleted'}
									</StateWord>
								) : (
									<span className="text-note text-ink-2">Kept until {untilDay(a.keepUntil)}</span>
								)}
								{admin && a.state === 'kept' && (
									<Button
										size="sm"
										variant="ghost"
										disabled={a.restore?.state === 'preparing'}
										onClick={() => setRestoring(a)}
									>
										Restore into a new app
									</Button>
								)}
							</div>
						</li>
					))}
				</ul>
				<p className="mt-3 text-note text-ink-3">
					A deleted app's backups are kept for 30 days, then deleted; Activity says when.
				</p>
			</Section>
			<RestoreDialog ws={ws} a={restoring} onClose={() => setRestoring(null)} />
		</div>
	)
}
