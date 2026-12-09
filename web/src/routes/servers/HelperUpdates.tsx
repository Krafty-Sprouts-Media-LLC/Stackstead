// Helper updates, for instance admins on the Servers page (v6): how the rollout
// of a new helper version is going (one server first, then up to a quarter at
// a time; a server that cannot update is skipped, a second one stops it), with
// Pause and Resume. It covers every
// server on the installation. Hidden when the control server does not roll
// out helpers (the endpoint answers not found) or no helper is connected.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { PauseIcon, PlayIcon } from 'lucide-react'
import { toast } from 'sonner'
import { ApiError, api } from '@/api/client'
import { useMe } from '@/auth/session'
import type { DotTone } from '@/components/dot'
import { Section } from '@/components/section'
import { StateWord } from '@/components/state'
import { Tag } from '@/components/tag'
import { Button } from '@/components/ui/button'
import { Progress } from '@/components/ui/progress'
import { Spinner } from '@/components/ui/spinner'
import { version } from '@/routes/servers/parts'

/** GET /api/v1/admin/helper-updates (internal/fleet RolloutStatus). */
export type HelperUpdateStatus = {
	target: string
	updated: number
	total: number
	waiting: number
	stopped: boolean
	paused: boolean
	reason?: string
	/** Servers that could not update, skipped until a resume (#110). */
	failed?: number
	lastFailure?: string
	/** Servers that keep their version while a move holds them (#1607). */
	held?: number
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
			<Section title="Helper updates" className="mb-5">
				<div className="flex flex-wrap items-center gap-3 text-ui">
					<span className="text-ink-2">
						Could not load how helper updates are going. Servers keep running their current helper.
					</span>
					<Button size="sm" variant="outline" onClick={() => status.refetch()}>
						Try again
					</Button>
				</div>
			</Section>
		)
	}
	const r = status.data
	// A development build (version dev) is never rolled out to helpers.
	if (!r.total || !r.target || r.target === 'dev') return null
	const done = r.updated >= r.total && !r.stopped
	const [tone, word]: [DotTone, string] = r.stopped
		? ['err', 'Stopped']
		: r.paused
			? ['off', 'Paused']
			: done
				? ['ok', 'Finished']
				: ['run', 'Updating']
	const busy = act.isPending

	return (
		<Section
			title="Helper updates"
			hint="Only instance admins see this. It covers every server on this installation, in every workspace."
			className="mb-5"
			action={
				<div className="flex flex-wrap items-center gap-2">
					<Tag>Instance admin</Tag>
					{r.stopped || r.paused ? (
						<Button size="sm" variant="outline" disabled={busy} onClick={() => act.mutate('resume')}>
							{busy ? <Spinner data-icon="inline-start" /> : <PlayIcon data-icon="inline-start" />}
							Resume
						</Button>
					) : done ? undefined : (
						<Button size="sm" variant="outline" disabled={busy} onClick={() => act.mutate('pause')}>
							{busy ? <Spinner data-icon="inline-start" /> : <PauseIcon data-icon="inline-start" />}
							Pause
						</Button>
					)}
				</div>
			}
		>
			<div className="space-y-2 text-ui">
				<div className="flex flex-wrap items-center gap-2">
					<span className="font-medium">Helper {version(r.target)}</span>
					<StateWord tone={tone}>{word}</StateWord>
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
					<p className="text-err-ink">
						Stopped: {r.reason || 'a server could not update'}. Resume when fixed.
					</p>
				)}
				{!r.stopped && Boolean(r.failed) && (
					<p className="text-warn-ink">
						{r.failed === 1 ? '1 server' : `${r.failed} servers`} could not update and{' '}
						{r.failed === 1 ? 'was' : 'were'} skipped: {r.lastFailure}. Resume tries again.
					</p>
				)}
				{!done && Boolean(r.held) && (
					<p className="text-ink-2">
						{r.held === 1
							? '1 server keeps its version while a move holds it.'
							: `${r.held} servers keep their version while a move holds them.`}
					</p>
				)}
				{r.paused && !r.stopped && (
					<p className="text-ink-2">Paused. Servers keep running their current helper until you resume.</p>
				)}
				<p className="text-note text-ink-3">
					A server that is offline updates when it comes back. A helper that fails to start goes back to the
					version it had.
				</p>
			</div>
		</Section>
	)
}
