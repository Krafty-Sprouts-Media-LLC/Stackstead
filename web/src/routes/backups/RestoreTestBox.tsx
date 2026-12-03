// The Backups page restore-test box (v6 / Phase 8 rest): last result, counts,
// and when the next run is due. Tone follows pass / fail / skip.
import { CheckCircle2Icon, CircleAlertIcon, CircleMinusIcon } from 'lucide-react'
import type { RestoreTestLast } from '@/api/backups'
import { cn } from '@/lib/utils'

const DAY = 86_400_000

/** "3 days ago", "yesterday", "today". */
export function agoWords(iso: string, now = Date.now()) {
	const days = Math.round((startOfDay(now) - startOfDay(new Date(iso).getTime())) / DAY)
	if (days <= 0) return 'today'
	if (days === 1) return 'yesterday'
	return `${days} days ago`
}

/** "Next in 4 days." */
export function nextWords(next: string | null | undefined, now = Date.now()) {
	if (!next) return ''
	const days = Math.max(0, Math.round((new Date(next).getTime() - now) / DAY))
	if (days <= 0) return 'Next today.'
	if (days === 1) return 'Next in 1 day.'
	return `Next in ${days} days.`
}

function startOfDay(ms: number) {
	const d = new Date(ms)
	d.setHours(0, 0, 0, 0)
	return d.getTime()
}

function counted(last: RestoreTestLast) {
	if (last.part === 'database') {
		// Redis and Valkey have keys, not tables (#1100, #864); an older server says only "Redis".
		const redis = last.engine
			? last.engine === 'redis' || last.engine === 'valkey'
			: last.label === 'Redis' || (!!last.found.keys && !last.found.tables)
		if (redis) {
			const n = last.found.keys ?? 0
			return n === 1 ? 'its 1 key counted' : `its ${n} keys counted`
		}
		const n = last.found.tables ?? 0
		return n === 1 ? 'its 1 table counted' : `its ${n} tables counted`
	}
	const n = last.found.files ?? 0
	return n === 1 ? 'its 1 file counted' : `its ${n} files counted`
}

/** Title and body for the restore-test box. */
export function restoreTestCopy(last: RestoreTestLast, next: string | null, now = Date.now()) {
	const when = agoWords(last.endedAt, now)
	const nextLine = nextWords(next, now)
	if (last.state === 'passed') {
		return {
			title: `Restore test passed, ${when}`,
			body: `${last.app}'s ${last.label} was restored into a throwaway copy, opened, and ${counted(last)}.${last.reason ? ` ${last.reason}` : ''}${nextLine ? ` ${nextLine}` : ''}`,
		}
	}
	if (last.state === 'failed') {
		const body = last.reason || `${last.app}'s ${last.label} did not pass its restore test.`
		return {
			title: `Restore test failed, ${when}`,
			body: nextLine ? `${body.replace(/\.$/, '')}. ${nextLine}` : body,
		}
	}
	const body = last.reason || `${last.app}'s ${last.label} was not tested.`
	return {
		title: `Restore test skipped, ${when}`,
		body: nextLine ? `${body.replace(/\.$/, '')}. ${nextLine}` : body,
	}
}

const TONE = {
	passed: { box: 'bg-ok-soft', Icon: CheckCircle2Icon, ink: 'text-ok-ink' },
	failed: { box: 'bg-err-soft', Icon: CircleAlertIcon, ink: 'text-err-ink' },
	skipped: { box: 'bg-idle-soft', Icon: CircleMinusIcon, ink: 'text-ink-2' },
} as const

/** The restore-test result on the Backups page. */
export function RestoreTestBox({
	last,
	next,
	now,
}: {
	last: RestoreTestLast
	next: string | null
	now?: number
}) {
	const tone = TONE[last.state] ?? TONE.skipped
	const { title, body } = restoreTestCopy(last, next, now)
	const Icon = tone.Icon
	return (
		<div className={cn('flex items-start gap-3 rounded-card px-5 py-4', tone.box)}>
			<Icon className={cn('size-4.5 shrink-0', tone.ink)} aria-hidden="true" />
			<div className="min-w-0 flex-1">
				<p className="font-semibold text-ink">{title}</p>
				<p className="mt-0.5 text-more text-ink-2">{body}</p>
			</div>
		</div>
	)
}

/** Empty / never-run: still explain what restore tests are, without Coming soon. */
export function RestoreTestPending({ setting }: { setting: string }) {
	if (setting === 'never') {
		return (
			<div className="flex flex-wrap items-center gap-3 rounded-card bg-sunken px-5 py-4">
				<p className="min-w-60 flex-1 text-ink-2">
					<b className="font-medium text-ink">Restore tests</b> Off. Turn them on in Settings, Backups, so a
					backup is checked before you need it.
				</p>
			</div>
		)
	}
	const when = setting === 'month' ? 'Every month' : 'Every week'
	return (
		<div className="flex flex-wrap items-center gap-3 rounded-card bg-sunken px-5 py-4">
			<p className="min-w-60 flex-1 text-ink-2">
				<b className="font-medium text-ink">Restore tests</b> {when}, a backup restored into a throwaway copy,
				opened and counted, so you know it works before you need it. None has run yet.
			</p>
		</div>
	)
}
