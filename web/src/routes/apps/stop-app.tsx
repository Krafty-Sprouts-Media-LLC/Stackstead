// Stop and Start of an app's copy, or of one part of it (#2192): Stop asks first and says what is
// kept; Start is at once. Owners and admins.
import { useQueryClient } from '@tanstack/react-query'
import { type ReactNode, useState } from 'react'
import { toast } from 'sonner'
import { api } from '@/api/client'
import { Confirm, useLast } from '@/components/confirm'
import { useCurrentWorkspace } from '@/workspace'

/** What is stopped or started: a copy of an app, or one part. */
export type StopTarget = { of: 'environments' | 'services'; id: string; name: string }

export function useStop(): {
	ask: (t: StopTarget) => void
	start: (t: StopTarget) => Promise<void>
	starting: boolean
	dialog: ReactNode
} {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const [target, setTarget] = useState<StopTarget | null>(null)
	const [starting, setStarting] = useState(false)
	const shown = useLast(target)
	const send = (t: StopTarget, what: 'stop' | 'start') =>
		api(`/api/v1/workspaces/${w.id}/${t.of}/${t.id}/${what}`, { method: 'POST' })
	const refresh = () =>
		Promise.all(
			['projects', 'services', 'uptime', 'alerts'].map((k) =>
				qc.invalidateQueries({ queryKey: [k, w.id] }),
			),
		)
	const name = shown?.name ?? 'it'
	return {
		ask: setTarget,
		starting,
		start: async (t) => {
			setStarting(true)
			try {
				await send(t, 'start')
				toast.success(`${t.name} is starting`, { description: 'As it ran before.' })
				await refresh()
			} catch (e) {
				toast.error(e instanceof Error ? e.message : `${t.name} was not started. Try again.`)
			} finally {
				setStarting(false)
			}
		},
		dialog: (
			<Confirm
				open={!!target}
				onOpenChange={(o) => !o && setTarget(null)}
				title={`Stop ${name}?`}
				desc={
					shown?.of === 'services'
						? `Only ${name} stops; the other parts keep running. Its settings, files and addresses are kept. A push does not start it: only Start does.`
						: `Every part stops, its databases last, and visitors are told the site is not running. Its settings, files, databases, addresses and backups are kept. A push does not start it: only Start does.`
				}
				action={`Stop ${name}`}
				onConfirm={async () => {
					if (!target) return
					await send(target, 'stop')
					toast.success(`${target.name} is stopping`, { description: 'Everything it has is kept.' })
					setTarget(null)
					await refresh()
				}}
			/>
		),
	}
}
