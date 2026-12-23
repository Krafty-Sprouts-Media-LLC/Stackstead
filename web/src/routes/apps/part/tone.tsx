// The services queries still name their states in the old five tones
// (ok, warn, err, run, idle); v6's dot calls idle "off".
import type { ReactNode } from 'react'
import type { DotTone } from '@/components/dot'
import { StateWord } from '@/components/state'

const DOT: Record<string, DotTone> = { ok: 'ok', warn: 'warn', err: 'err', run: 'run', idle: 'off' }

/** An old tone as v6's, off when unknown. */
export const dot = (t: string | undefined): DotTone => (t && DOT[t]) || 'off'

/** A state word in an old tone (the services queries' words). */
export function ToneWord({
	tone,
	children,
	wrap,
}: {
	tone: string | undefined
	children: ReactNode
	/** A sentence, not a word: it wraps instead of running off a narrow panel. */
	wrap?: boolean
}) {
	return (
		<StateWord tone={dot(tone)} className={wrap ? 'items-start whitespace-normal' : undefined}>
			{children}
		</StateWord>
	)
}
