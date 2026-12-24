// The Backups page restore-test box (v6 / Phase 8 rest): last result, counts,
// and when the next run is due. Tone follows pass / fail / skip.
import type { ReactNode } from 'react'
import type { RestoreTestLast } from '@/api/backups'
import { Glyph } from '@/components/glyph'
import { Panel } from '@/components/panel'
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
	passed: { glyph: 'okc', ink: 'text-ok-ink' },
	failed: { glyph: 'alert', ink: 'text-err-ink' },
	skipped: { glyph: 'minus', ink: 'text-ink-2' },
} as const

/** The panel both states share (redesign/v10 .nightly81). */
function Box({ title, state, children }: { title: ReactNode; state: string; children: ReactNode }) {
	return (
		<Panel title={title} label="Restore test" match="restore-test">
			<p
				data-state={state}
				className="px-5.5 pb-4.25 text-more leading-relaxed text-ink-3 @max-dash-m/page:px-4"
			>
				{children}
			</p>
		</Panel>
	)
}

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
	return (
		<Box
			state={last.state}
			title={
				<>
					<Glyph name={tone.glyph} className={cn('shrink-0', tone.ink)} />
					{title}
				</>
			}
		>
			{body}
		</Box>
	)
}

/** Empty / never-run: still explain what restore tests are, without Coming soon. */
export function RestoreTestPending({ setting }: { setting: string }) {
	if (setting === 'never')
		return (
			<Box title="Restore tests" state="off">
				Off. Turn them on in Settings, Backups, so a backup is checked before you need it.
			</Box>
		)
	return (
		<Box title="Restore tests" state="pending">
			{setting === 'month' ? 'Every month' : 'Every week'}, a backup restored into a throwaway copy, opened
			and counted, so you know it works before you need it. None has run yet.
		</Box>
	)
}
