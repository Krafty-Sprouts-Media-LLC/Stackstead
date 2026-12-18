// What the Backups screens share: how a coverage state looks, where a
// service's backups are, and a policy in words.
import type { CoverageState, Policy } from '@/api/backups'
import type { DotTone } from '@/components/dot'
import { clock } from '@/lib/format'

/** How a coverage state looks. */
export const STATE_DOT: Record<CoverageState, DotTone> = {
	covered: 'ok',
	'one-place': 'warn',
	late: 'err',
	failing: 'err',
	none: 'off',
}

/** The short word a narrow column shows for a part's state; the reason is said where there is room. */
export const STATE_SHORT: Record<CoverageState, string> = {
	covered: 'Backed up',
	'one-place': 'One place',
	late: 'Late',
	failing: 'Failed',
	none: 'Not backed up',
}

export const WEEKDAYS = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday']

/** 1st, 2nd, 3rd, 4th ... 21st, 22nd, 23rd. */
export function ordinal(n: number) {
	const tens = n % 100
	if (tens >= 11 && tens <= 13) return `${n}th`
	return `${n}${['th', 'st', 'nd', 'rd'][n % 10] ?? 'th'}`
}

/** A policy's schedule in words: "Every 6 hours", "Mon, Wed, Fri at 02:00 UTC", "Every Sunday at 04:00 UTC". */
export function scheduleWords(
	p: Pick<Policy, 'every' | 'at'> & Partial<Pick<Policy, 'hours' | 'at2' | 'days' | 'monthDay'>>,
) {
	const hours = p.hours ?? 1
	switch (p.every) {
		case 'hour':
			return hours > 1 ? `Every ${hours} hours` : 'Every hour'
		case 'week':
			return `Every ${WEEKDAYS[p.days?.[0] ?? 0]} at ${p.at} UTC`
		case 'month':
			return `Every month on the ${p.monthDay === -1 ? 'last day' : ordinal(p.monthDay || 1)} at ${p.at} UTC`
		default: {
			const at = p.at2 ? `${p.at} and ${p.at2}` : p.at
			const days = p.days ?? []
			if (days.length === 0 || days.length === 7) return `Every day at ${at} UTC`
			return `${days.map((d) => WEEKDAYS[d].slice(0, 3)).join(', ')} at ${at} UTC`
		}
	}
}

/** "Next: Sun 6 Dec, 04:00 UTC", or "" when it is not known. */
export function nextWords(next: string | undefined) {
	if (!next) return ''
	const d = new Date(next)
	if (Number.isNaN(d.getTime()) || d.getUTCFullYear() < 2000) return ''
	const month = d.toLocaleString('en-GB', { month: 'short', timeZone: 'UTC' })
	const hm = `${String(d.getUTCHours()).padStart(2, '0')}:${String(d.getUTCMinutes()).padStart(2, '0')}`
	return `Next: ${WEEKDAYS[d.getUTCDay()].slice(0, 3)} ${d.getUTCDate()} ${month}, ${hm} UTC`
}

/**
 * The server's words when it refused a change that removes restore points
 * until confirmed (#1271), without the closing "Confirm to …" sentence; ''
 * for any other error.
 */
export function askedToConfirm(e: unknown) {
	const m = e instanceof Error ? e.message : ''
	const i = m.search(/ Confirm to [^.]*\.$/)
	return i > 0 && m.includes('restore points') ? m.slice(0, i) : ''
}

/**
 * How many restore points the server's words say would go: a yes is sent
 * with it, so the server asks again when more would go by then (#1290).
 * undefined when the words give no count.
 */
export function removesIn(words: string) {
	const m = words.match(/about (\d+) points? there/)
	if (m) return Number(m[1])
	return words.includes('None of the points') ? 0 : undefined
}

/** The keep kinds each schedule makes points for: a weekly plan makes no daily points. */
export const KEEPS_THAT_FIT: Record<Policy['every'], ('hourly' | 'daily' | 'weekly' | 'monthly')[]> = {
	hour: ['hourly', 'daily', 'weekly', 'monthly'],
	day: ['hourly', 'daily', 'weekly', 'monthly'],
	week: ['weekly', 'monthly'],
	month: ['monthly'],
}

/**
 * The keeps after a schedule change (#1271): the person's numbers stay as
 * they are (a kind that no longer fits is hidden and saved as 0, and comes
 * back with its number when the schedule fits it again), and a suggestion
 * only for a kind that fits and keeps nothing yet. Never fewer points.
 */
export function keepsForSchedule(
	every: Policy['every'],
	k: { keepHourly: string; keepDaily: string; keepWeekly: string; keepMonthly: string },
) {
	const [h, d, w, m] = SUGGESTED_KEEPS[every]
	const fits = KEEPS_THAT_FIT[every]
	const one = (kind: (typeof fits)[number], now: string, suggest: number) =>
		!fits.includes(kind) || Number(now) > 0 ? now : String(suggest)
	return {
		keepHourly: one('hourly', k.keepHourly, h),
		keepDaily: one('daily', k.keepDaily, d),
		keepWeekly: one('weekly', k.keepWeekly, w),
		keepMonthly: one('monthly', k.keepMonthly, m),
	}
}

/** The restore points worth keeping for each schedule: a weekly plan makes no daily points. */
export const SUGGESTED_KEEPS: Record<
	Policy['every'],
	[hourly: number, daily: number, weekly: number, monthly: number]
> = {
	hour: [24, 7, 4, 6],
	day: [0, 7, 4, 6],
	week: [0, 0, 8, 6],
	month: [0, 0, 0, 12],
}

/** "7 daily, 4 weekly, 6 monthly". */
export function keepWords(p: Pick<Policy, 'keepHourly' | 'keepDaily' | 'keepWeekly' | 'keepMonthly'>) {
	return (
		[
			[p.keepHourly, 'hourly'],
			[p.keepDaily, 'daily'],
			[p.keepWeekly, 'weekly'],
			[p.keepMonthly, 'monthly'],
		] as const
	)
		.filter(([n]) => Number(n) > 0)
		.map(([n, w]) => `${n} ${w}`)
		.join(', ')
}

/** A link styled as a small outline button. */
export const LINK_BUTTON =
	'inline-flex h-7 items-center rounded-lg border border-line-strong bg-surface px-2.5 text-ui font-medium hover:bg-sunken'

/** A UTC "03:00" in the viewer's own time. */
export function localTime(utc: string) {
	const [h, m] = utc.split(':').map(Number)
	const d = new Date()
	d.setUTCHours(h, m || 0, 0, 0)
	return clock(d.toISOString())
}
