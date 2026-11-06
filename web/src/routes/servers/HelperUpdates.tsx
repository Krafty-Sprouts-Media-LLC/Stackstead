// Helper updates, for instance admins on the Servers page: how the rollout of
// a new helper version is going (one server first, then up to a quarter at a
// time; stopped by the first failure), with Pause and Resume. It covers every
// server on the installation. Hidden when the control server does not roll
// out helpers (the endpoint answers not found) or no helper is connected.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { PauseIcon, PlayIcon } from 'lucide-react'
import { toast } from 'sonner'
import { ApiError, api } from '@/api/client'
import { useMe } from '@/auth/session'
import { Hint, Panel, Status, Tag, type Tone } from '@/components/kit'
import { Button } from '@/components/ui/button'
import { Progress } from '@/components/ui/progress'
import { Spinner } from '@/components/ui/spinner'
import { version } from './parts'

/** GET /api/v1/admin/helper-updates (internal/fleet RolloutStatus). */
export type HelperUpdateStatus = {
	target: string
	updated: number
	total: number
	waiting: number
	stopped: boolean
	paused: boolean
	reason?: string
}

const KEY = ['helper-updates']

/** The rollout card; renders nothing for people who are not instance admins. */
export function HelperUpdates() {
	const me = useMe()
	const admin = Boolean(me.data?.user.instanceAdmin)
	const qc = useQueryClient()
	const status = useQuery({
		queryKey: KEY,
		queryFn: () => api<HelperUpdateStatus>('/api/v1/admin/helper-updates'),
		enabled: admin,
		refetchInterval: 15_000,
	})
	const act = useMutation({
		mutationFn: (what: 'pause' | 'resume') => api(`/api/v1/admin/helper-updates/${what}`, { method: 'POST' }),
		onSuccess: async (_, what) => {
			await qc.invalidateQueries({ queryKey: KEY })
			toast(
				what === 'pause'
					? 'Paused. Servers that are updating finish; no new ones start.'
					: 'Resumed. The next stage starts now.',
			)
		},
		onError: (err) => toast.error(err.message),
	})

	if (!admin || status.isPending) return null
	if (status.isError) {
		if (status.error instanceof ApiError && status.error.status === 404) return null
		return (
			<section aria-label="Helper updates" className="mb-5">
				<Panel title="Helper updates">
					<div className="flex flex-wrap items-center gap-3 text-[13px]">
						<span className="text-muted-foreground">
							Could not load how helper updates are going. Servers keep running their current helper.
						</span>
						<Button size="sm" variant="outline" onClick={() => status.refetch()}>
							Try again
						</Button>
					</div>
				</Panel>
			</section>
		)
	}
	const r = status.data
	// A development build (version dev) is never rolled out to helpers.
	if (!r.total || !r.target || r.target === 'dev') return null
	const done = r.updated >= r.total && !r.stopped
	const [tone, word]: [Tone, string] = r.stopped
		? ['err', 'Stopped']
		: r.paused
			? ['idle', 'Paused']
			: done
				? ['ok', 'Finished']
				: ['run', 'Updating']
	const busy = act.isPending

	return (
		<section aria-label="Helper updates" className="mb-5">
			<Panel
				title={
					<span className="inline-flex flex-wrap items-center gap-2">
						Helper updates <Tag>Instance admin</Tag>
					</span>
				}
				hint="Only instance admins see this. It covers every server on this installation, in every workspace."
				actions={
					r.stopped || r.paused ? (
						<Button size="sm" variant="outline" disabled={busy} onClick={() => act.mutate('resume')}>
							{busy ? <Spinner data-icon="inline-start" /> : <PlayIcon data-icon="inline-start" />}
							Resume
						</Button>
					) : done ? undefined : (
						<Button size="sm" variant="outline" disabled={busy} onClick={() => act.mutate('pause')}>
							{busy ? <Spinner data-icon="inline-start" /> : <PauseIcon data-icon="inline-start" />}
							Pause
						</Button>
					)
				}
			>
				<div className="space-y-2 text-[13px]">
					<div className="flex flex-wrap items-center gap-2">
						<span className="font-medium">Helper {version(r.target)}</span>
						<Status tone={tone}>{word}</Status>
					</div>
					{done ? (
						<p>
							All {r.total} server{r.total === 1 ? '' : 's'} run {version(r.target)}.
						</p>
					) : (
						<p>
							Updating in stages: one server first, then up to a quarter at a time. {r.updated} of {r.total}{' '}
							server
							{r.total === 1 ? '' : 's'} updated.
						</p>
					)}
					<Progress value={(r.updated / r.total) * 100} aria-label="Servers updated" />
					{r.stopped && (
						<p className="text-destructive">
							Stopped: {r.reason || 'a server could not update'}. Resume when fixed.
						</p>
					)}
					{r.paused && !r.stopped && (
						<p className="text-muted-foreground">
							Paused. Servers keep running their current helper until you resume.
						</p>
					)}
					<Hint>
						A server that is offline updates when it comes back. A helper that fails to start goes back to the
						version it had.
					</Hint>
				</div>
			</Panel>
		</section>
	)
}
