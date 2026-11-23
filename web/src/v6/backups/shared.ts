// What the Backups screens share: how a coverage state looks, where a
// service's backups are, and a policy in words.
import type { CoverageState, Policy, ServiceCoverage } from '@/api/backups'
import type { DotTone } from '../dot'

/** How a coverage state looks. */
export const STATE_DOT: Record<CoverageState, DotTone> = {
	covered: 'ok',
	'one-place': 'warn',
	late: 'err',
	failing: 'err',
	none: 'off',
}

/** Where a service's backups are, on its own page. */
export const serviceBackups = (ws: string, c: Pick<ServiceCoverage, 'kind' | 'serviceId'>) =>
	`/w/${ws}/${c.kind === 'database' ? 'databases' : 'services'}/${c.serviceId}/backups`

/** "Every day at 03:00 UTC" or "Every hour". */
export const scheduleWords = (p: Pick<Policy, 'every' | 'at'>) =>
	p.every === 'hour' ? 'Every hour' : `Every day at ${p.at} UTC`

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
