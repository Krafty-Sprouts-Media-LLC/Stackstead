// Back up now (#1095): one press starts a backup of every part given; while
// it runs the button says "Backing up… n s" and can't be pressed again; once
// it ends, "Backed up, 1.2 MB, just now · See it", or why it failed. The
// state comes from the coverage list (ServiceCoverage.now), which is read
// every 2 s while something runs, so every page that shows the button agrees.
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useEffect, useState } from 'react'
import { toast } from 'sonner'
import { type BackupNow, post, type ServiceCoverage } from '@/api/backups'
import { Go } from '@/components/link'
import { ago, size } from '@/lib/format'

/** What several parts' Back up now says together. */
export type BackUpNowState =
	| { state: 'idle' }
	| { state: 'running'; since: string; waitingForKey?: boolean }
	| { state: 'done'; at: string; bytes: number }
	| { state: 'failed'; at: string; reason: string }

/**
 * The parts' combined state: running while any part runs (since the first
 * began); otherwise failed if any failed, else done when any ended lately.
 */
export function backUpNowOf(parts: Pick<ServiceCoverage, 'now'>[]): BackUpNowState {
	const nows = parts.map((p) => p.now).filter((n): n is BackupNow => !!n)
	const running = nows.filter((n) => n.state === 'running' && n.since)
	if (running.length) {
		return {
			state: 'running',
			since: running.map((n) => n.since as string).sort()[0],
			// Every running part waits for its server to be given the backup key (#1629).
			...(running.every((n) => n.waitingForKey) && { waitingForKey: true }),
		}
	}
	const ended = nows.filter((n) => n.at)
	if (!ended.length) return { state: 'idle' }
	const at = ended
		.map((n) => n.at as string)
		.sort()
		.at(-1) as string
	const failed = ended.find((n) => n.state === 'failed')
	if (failed) return { state: 'failed', at, reason: failed.reason || 'A part did not back up.' }
	return { state: 'done', at, bytes: ended.reduce((s, n) => s + (n.bytes ?? 0), 0) }
}

/** "4 s", "1 min 12 s". */
export function elapsedWords(since: string, now = Date.now()) {
	const s = Math.max(0, Math.floor((now - Date.parse(since)) / 1000))
	return s < 60 ? `${s} s` : `${Math.floor(s / 60)} min ${s % 60} s`
}

/** The time since a moment, ticking every second while shown. */
function useElapsed(since: string | null) {
	const [now, setNow] = useState(() => Date.now())
	useEffect(() => {
		if (!since) return
		const t = setInterval(() => setNow(Date.now()), 1000)
		return () => clearInterval(t)
	}, [since])
	return since ? elapsedWords(since, now) : ''
}

/**
 * Back up now for the given parts, with its running and ended states.
 * `button` draws the control itself so each page keeps its own look.
 */
export function BackUpNow({
	ws,
	parts,
	name,
	seeHref,
	button,
}: {
	ws: string
	/** The parts to back up, from the coverage list (only those with a policy start). */
	parts: Pick<ServiceCoverage, 'serviceId' | 'now' | 'policyId'>[]
	/** The app or part, for the notice when one is already running. */
	name: string
	/** Where See it goes: the backups of these parts. */
	seeHref: string
	button: (p: { label: string; disabled: boolean; onClick: () => void }) => React.ReactNode
}) {
	const qc = useQueryClient()
	// Pressed: shown as running at once, before the list says so.
	const [pressedAt, setPressedAt] = useState<string | null>(null)
	const st = backUpNowOf(parts)
	const ids = parts.filter((p) => p.policyId).map((p) => p.serviceId)
	const start = useMutation({
		mutationFn: () =>
			Promise.all(
				ids.map((id) =>
					post<{ alreadyQueued?: boolean }>(`/api/v1/workspaces/${ws}/services/${id}/backup/run`),
				),
			),
		onMutate: () => setPressedAt(new Date().toISOString()),
		onSuccess: (r) => {
			if (r.every((x) => x.alreadyQueued)) toast.info(`A backup of ${name} is already running.`)
			qc.invalidateQueries({ queryKey: ['backups', ws] })
		},
		onError: (e: Error) => {
			setPressedAt(null)
			toast.error(e.message)
		},
	})
	// The press counts as running until the list shows this backup running
	// or ended after it (a few seconds at most).
	const pressedShown =
		pressedAt &&
		st.state !== 'running' &&
		!(st.state !== 'idle' && st.at >= pressedAt) &&
		Date.now() - Date.parse(pressedAt) < 10_000
	const since = st.state === 'running' ? st.since : pressedShown ? pressedAt : null
	const elapsed = useElapsed(since)
	if (since) {
		if (st.state === 'running' && st.waitingForKey)
			return <>{button({ label: 'Waiting for the key', disabled: true, onClick: () => {} })}</>
		return <>{button({ label: `Backing up… ${elapsed}`, disabled: true, onClick: () => {} })}</>
	}
	const ended = st.state === 'done' || st.state === 'failed' ? st : null
	return (
		<>
			{ended && (
				<span
					role="status"
					className={ended.state === 'failed' ? 'text-note text-err-ink' : 'text-note text-ink-2'}
				>
					{ended.state === 'done'
						? `Backed up${ended.bytes ? `, ${size(ended.bytes)}` : ''}, ${ago(ended.at)}`
						: `Backup failed: ${ended.reason.replace(/\.$/, '')}`}
					{' · '}
					<Go href={seeHref} className="font-medium text-brand hover:underline">
						See it
					</Go>
				</span>
			)}
			{button({
				label: 'Back up now',
				disabled: ids.length === 0 || start.isPending,
				onClick: () => start.mutate(),
			})}
		</>
	)
}
