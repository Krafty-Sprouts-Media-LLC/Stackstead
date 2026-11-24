// The branch an environment follows: pushes to it deploy the environment's
// services that build from Git. Owners and admins change it.
import { useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { toast } from 'sonner'
import type { Environment } from '@/api/apps'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { Section } from '@/components/section'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Field, Rows } from '@/routes/apps/part/settings/words'

/** The Git branch panel of an environment. */
export function EnvironmentBranch({ ws, env, admin }: { ws: string; env: Environment; admin: boolean }) {
	const qc = useQueryClient()
	const current = env.gitBranch ?? 'main'
	const [branch, setBranch] = useState(current)
	const [error, setError] = useState('')
	const [busy, setBusy] = useState(false)
	const save = async () => {
		setBusy(true)
		setError('')
		try {
			await api(`/api/v1/workspaces/${ws}/environments/${env.id}/branch`, {
				method: 'PUT',
				body: { branch: branch.trim() },
			})
			await qc.invalidateQueries({ queryKey: ['projects', ws] })
			toast.success(`${env.name} now follows ${branch.trim()}.`)
		} catch (e) {
			setError((e as Error).message)
		} finally {
			setBusy(false)
		}
	}
	return (
		<Section
			title="Git branch"
			hint={`Pushes to this branch deploy the services in ${env.name} that build from Git.`}
			action={
				admin && (
					<Button size="sm" disabled={busy || !branch.trim() || branch.trim() === current} onClick={save}>
						Save
					</Button>
				)
			}
		>
			<Rows>
				<Field label="Branch this environment follows" htmlFor={`branch-${env.id}`}>
					{admin ? (
						<Input
							id={`branch-${env.id}`}
							className="h-8 w-64 font-mono text-note"
							value={branch}
							onChange={(e) => setBranch(e.target.value)}
						/>
					) : (
						<span className="font-mono text-note">{current}</span>
					)}
				</Field>
			</Rows>
			<FormError>{error}</FormError>
		</Section>
	)
}
