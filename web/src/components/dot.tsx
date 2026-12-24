// v6's state dot (the v6 drawing, app.css .dot): a small round mark whose colour is
// the state, pulsing while something runs.
import { cn } from '@/lib/utils'

/** A state's tone: ok, warn, bad (err), live (running), or off. */
export type DotTone = 'ok' | 'warn' | 'err' | 'run' | 'off'

const TONE: Record<DotTone, string> = {
	ok: 'bg-ok',
	warn: 'bg-warn',
	err: 'bg-err',
	run: 'bg-brand pulse-dot',
	off: 'bg-line-strong',
}

/** A state dot. */
export function Dot({ tone, className }: { tone: DotTone; className?: string }) {
	return (
		<span
			aria-hidden="true"
			className={cn('inline-block size-2 shrink-0 rounded-pill', TONE[tone], className)}
		/>
	)
}
