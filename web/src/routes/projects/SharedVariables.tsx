// Shared variables of an environment (demo v4 projects, Shared variables):
// every service in the environment sees them, unless the service sets the
// same name itself. Secrets show only "set"; owners and admins can reveal
// one, which is recorded in Activity. Changes are staged until the next
// deploy from the dashboard.
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { PlusIcon } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'
import type { Environment } from '@/api/apps'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { Confirm } from '@/components/confirm'
import { Hint, Panel, SimpleTable, Status } from '@/components/kit'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { Spinner } from '@/components/ui/spinner'
import { atLeast, useCurrentWorkspace } from '@/workspace'
import { envVarsQuery, type VarEntry, wsPath } from '../services/queries'
import { AddVariable } from '../services/settings/Variables'

/** The shared variables panel for one environment. */
export function SharedVariables({ env }: { env: Environment }) {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const admin = atLeast(w.role, 'admin')
	const canChange = atLeast(w.role, 'developer')
	const q = useQuery(envVarsQuery(w.id, env.id))
	const [shown, setShown] = useState<Record<string, string>>({})
	const [revealing, setRevealing] = useState<string | null>(null)
	const [adding, setAdding] = useState(false)
	const [removing, setRemoving] = useState<VarEntry | null>(null)
	const [error, setError] = useState('')
	const shared = (q.data ?? [])
		.filter((v) => v.serviceId == null)
		.sort((a, b) => a.name.localeCompare(b.name))

	const done = () =>
		Promise.all([
			qc.invalidateQueries({ queryKey: ['environments', w.id, env.id, 'variables'] }),
			qc.invalidateQueries({ queryKey: ['staged', w.id, env.id] }),
			qc.invalidateQueries({ queryKey: ['services', w.id] }),
		])

	const reveal = async (v: VarEntry) => {
		setRevealing(v.id)
		setError('')
		try {
			const r = await api<{ value: string }>(`${wsPath(w.id)}/variables/${v.id}/reveal`, { method: 'POST' })
			setShown((x) => ({ ...x, [v.id]: r.value }))
			toast('Revealed. Revealing is recorded in Activity.')
		} catch (e) {
			setError(e instanceof Error ? e.message : 'The secret was not revealed. Try again.')
		} finally {
			setRevealing(null)
		}
	}

	const value = (v: VarEntry) => {
		if (v.pending === 'deleted')
			return <span className="font-mono text-[12px] text-muted-foreground">removed</span>
		if (v.secret) {
			if (shown[v.id] != null) return <span className="font-mono text-[12px] break-all">{shown[v.id]}</span>
			return (
				<span className="inline-flex items-center gap-2">
					<span className="font-mono text-[12px] text-muted-foreground">set</span>
					{admin && (
						<Button
							size="xs"
							variant="ghost"
							disabled={revealing === v.id}
							aria-label={`Reveal ${v.name}`}
							onClick={() => reveal(v)}
						>
							{revealing === v.id && <Spinner data-icon="inline-start" />}
							Reveal
						</Button>
					)}
				</span>
			)
		}
		if (v.asFile)
			return <span className="text-[12px] text-muted-foreground">Mounted as a file at {v.asFile}</span>
		return <span className="font-mono text-[12px] break-all">{v.value ?? ''}</span>
	}

	return (
		<section aria-label="Shared variables" className="mt-5">
			<Panel
				title="Shared variables"
				hint={`Every service in ${env.name} sees these, unless it sets the same name itself. Changes are staged until the next deploy from the dashboard.`}
				pad={false}
				actions={
					canChange && (
						<Button variant="outline" size="sm" onClick={() => setAdding(true)}>
							<PlusIcon data-icon="inline-start" />
							Add
						</Button>
					)
				}
			>
				{q.isPending ? (
					<Skeleton className="m-4 h-16" role="status" aria-label="Loading shared variables" />
				) : q.isError ? (
					<div className="space-y-2 p-4">
						<FormError>{q.error.message}</FormError>
						<Button size="sm" variant="outline" onClick={() => void q.refetch()}>
							Try again
						</Button>
					</div>
				) : (
					<SimpleTable<VarEntry>
						dense
						rows={shared}
						rowKey={(v) => v.id}
						empty={`No shared variables in ${env.name}. Add one that every service here needs, such as APP_ENV or a mail server.`}
						cols={[
							{ id: 'k', h: 'Name', cell: (v) => <span className="font-mono text-[12px]">{v.name}</span> },
							{ id: 'v', h: 'Value', cell: value },
							{
								id: 'note',
								h: <span className="sr-only">Notes</span>,
								cell: (v) => (v.pending ? <Status tone="warn">Staged</Status> : null),
							},
							{
								id: 'act',
								h: <span className="sr-only">Actions</span>,
								className: 'text-right',
								cell: (v) =>
									canChange && v.pending !== 'deleted' ? (
										<Button
											size="xs"
											variant="ghost"
											aria-label={`Remove ${v.name}`}
											onClick={() => setRemoving(v)}
										>
											Remove
										</Button>
									) : null,
							},
						]}
					/>
				)}
				<div className="px-4 py-2">
					<FormError>{error}</FormError>
					<Hint>
						Secrets are encrypted and shown only as set.{' '}
						{admin
							? 'As an owner or admin you can reveal one; revealing is recorded in Activity.'
							: 'Only owners and admins can reveal a secret.'}
					</Hint>
				</div>
			</Panel>
			{canChange && (
				<>
					<AddVariable
						envId={env.id}
						owner={env.name}
						open={adding}
						onOpenChange={setAdding}
						onDone={done}
						existing={shared}
					/>
					<Confirm
						open={!!removing}
						onOpenChange={(o) => !o && setRemoving(null)}
						title={`Remove ${removing?.name ?? 'the variable'}?`}
						desc={`Staged with your other changes: services in ${env.name} keep the current value until the next deploy from the dashboard.`}
						action="Remove"
						onConfirm={async () => {
							if (!removing) return
							await api(`${wsPath(w.id)}/variables/${removing.id}`, { method: 'DELETE' })
							toast(`Staged: remove ${removing.name}. It goes on the next deploy from the dashboard.`)
							await done()
						}}
					/>
				</>
			)}
		</section>
	)
}
