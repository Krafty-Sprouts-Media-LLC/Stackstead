// How a coverage state looks on the pages not yet v6 (a service's and a
// project's Backups section). Goes when they move to v6.
import type { CoverageState } from '@/api/backups'
import type { Tone } from '@/components/kit'

export const STATE_TONE: Record<CoverageState, Tone> = {
	covered: 'ok',
	'one-place': 'warn',
	late: 'err',
	failing: 'err',
	none: 'idle',
}
