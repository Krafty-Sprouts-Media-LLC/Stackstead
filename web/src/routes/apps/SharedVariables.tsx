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
import { Section } from '@/components/section'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { Spinner } from '@/components/ui/spinner'
import { AddVariable } from '@/routes/apps/part/settings/Variables'
import { ToneWord } from '@/routes/apps/part/tone'
import { envVarsQuery, type VarEntry, wsPath } from '@/routes/services/queries'
import { atLeast, useCurrentWorkspace } from '@/workspace'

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
		if (v.pending === 'deleted') return <span className="font-mono text-note text-ink-3">removed</span>
		if (v.secret) {
			if (shown[v.id] != null) return <span className="font-mono text-note break-all">{shown[v.id]}</span>
			return (
				<span className="inline-flex items-center gap-2">
					<span className="font-mono text-note text-ink-3">set</span>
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
		if (v.asFile) return <span className="text-note text-ink-3">Mounted as a file at {v.asFile}</span>
		return <span className="font-mono text-note break-all">{v.value ?? ''}</span>
	}

	return (
		<>
			<Section
				title="Shared by every part"
				hint={`Every service in ${env.name} sees these, unless it sets the same name itself. Changes are staged until the next deploy from the dashboard.`}
				action={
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
				) : shared.length === 0 ? (
					<p className="text-ink-3">
						None yet. Add one that every part in {env.name} needs, such as APP_ENV or a mail server.
					</p>
				) : (
					// v6's variable lines (the v6 drawing tabVars): name and where it goes, its value, then its actions.
					<ul className="divide-y divide-line">
						{shared.map((v) => (
							<li key={v.id} className="grid gap-x-4 gap-y-0.5 py-3 md:flex md:items-center">
								<div className="min-w-0 md:w-57.5 md:shrink-0">
									<p className="font-mono text-ui font-medium break-all">{v.name}</p>
									<p className="text-note text-ink-3">Every part</p>
								</div>
								<div className="min-w-0 md:flex-1">{value(v)}</div>
								<div className="flex items-center gap-1.5 md:shrink-0">
									{v.pending && <ToneWord tone="warn">Staged</ToneWord>}
									{canChange && v.pending !== 'deleted' && (
										<Button
											size="xs"
											variant="ghost"
											aria-label={`Remove ${v.name}`}
											onClick={() => setRemoving(v)}
										>
											Remove
										</Button>
									)}
								</div>
							</li>
						))}
					</ul>
				)}
				<div className="py-2">
					<FormError>{error}</FormError>
					<p className="text-note text-ink-3">
						Secrets are encrypted and shown only as set.{' '}
						{admin
							? 'As an owner or admin you can reveal one; revealing is recorded in Activity.'
							: 'Only owners and admins can reveal a secret.'}
					</p>
				</div>
			</Section>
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
		</>
	)
}
