// The five states the dashboard shows. Colour only ever means one of these,
// and it never appears alone: there is always a word as well.

/** ok: healthy; warn: needs attention; err: broken; idle: off or waiting; run: in progress. */
export type Tone = 'ok' | 'warn' | 'err' | 'idle' | 'run'

/** Dot colour per tone. */
export const DOT: Record<Tone, string> = {
	ok: 'bg-emerald-500',
	warn: 'bg-amber-500',
	err: 'bg-rose-500',
	idle: 'bg-zinc-400',
	run: 'bg-accent-500 pulse-dot',
}

/** Text colour per tone, readable in light and dark. */
export const TEXT: Record<Tone, string> = {
	ok: 'text-emerald-700 dark:text-emerald-400',
	warn: 'text-amber-700 dark:text-amber-400',
	err: 'text-rose-700 dark:text-rose-400',
	idle: 'text-zinc-600 dark:text-zinc-400',
	run: 'text-accent-700 dark:text-accent-300',
}

/** Panel background and border per tone, for verdict lines. */
export const PANEL: Record<Tone, string> = {
	ok: 'border-emerald-200 bg-emerald-50/60 dark:border-emerald-900/60 dark:bg-emerald-950/20',
	warn: 'border-amber-200 bg-amber-50/70 dark:border-amber-900/60 dark:bg-amber-950/20',
	err: 'border-rose-200 bg-rose-50/70 dark:border-rose-900/60 dark:bg-rose-950/20',
	idle: 'border-zinc-200 bg-zinc-50 dark:border-zinc-800 dark:bg-zinc-900',
	run: 'border-accent-200 bg-accent-50/60 dark:border-accent-900 dark:bg-accent-950/20',
}

/** Shared muted text. */
export const MUTED = 'text-zinc-500 dark:text-zinc-400'
