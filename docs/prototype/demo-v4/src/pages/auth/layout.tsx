// The frame for signed-out screens (setup, sign in, invite, password link):
// a quiet background, the product mark, one card, and the control server's
// address underneath. A small labelled strip switches demo states.
import { LayersIcon } from 'lucide-react'
import type { ReactNode } from 'react'
import { cn } from '@/lib/utils'
import { useApp } from '../../state'

/** The current demo state from ?state=, or the default. */
export function useDemoState<T extends string>(fallback: T): T {
	const { route } = useApp()
	return (route.q.state as T) ?? fallback
}

export function AuthLayout({
	title,
	desc,
	children,
	states,
	footer,
}: {
	title: ReactNode
	desc?: ReactNode
	children: ReactNode
	/** Demo only: [state, label] variants of this screen. */
	states?: [string, string][]
	footer?: ReactNode
}) {
	const { route, go, toggleDark, dark } = useApp()
	const current = route.q.state ?? states?.[0]?.[0]
	const base = `#/${route.parts.join('/')}`
	return (
		<div className="flex min-h-dvh flex-col bg-muted/40">
			{states && (
				<div className="flex flex-wrap items-center justify-center gap-1.5 border-b border-dashed bg-background/80 px-4 py-2 text-[12px]">
					<span className="font-medium text-muted-foreground">Demo states:</span>
					{states.map(([s, label]) => (
						<button
							key={s}
							type="button"
							onClick={() => go(s === states[0][0] ? base : `${base}?state=${s}`)}
							className={cn(
								'rounded px-2 py-0.5',
								current === s ? 'bg-primary text-primary-foreground' : 'text-muted-foreground hover:bg-muted hover:text-foreground',
							)}
						>
							{label}
						</button>
					))}
					<span className="mx-1 text-muted-foreground/50">|</span>
					<button type="button" onClick={toggleDark} className="rounded px-2 py-0.5 text-muted-foreground hover:bg-muted">
						{dark ? 'Light' : 'Dark'}
					</button>
					<a href="#/home" className="rounded px-2 py-0.5 text-muted-foreground hover:bg-muted">
						Back to the dashboard demo
					</a>
				</div>
			)}
			<main className="flex flex-1 flex-col items-center justify-center px-4 py-10">
				<div className="w-full max-w-[400px]">
					<div className="mb-6 flex items-center justify-center gap-2.5">
						<span className="grid size-9 place-items-center rounded-lg bg-cobalt-600 text-white">
							<LayersIcon className="size-5" />
						</span>
						<span className="text-lg font-semibold tracking-tight">Stackstead</span>
					</div>
					<div className="rounded-xl border bg-card p-6 shadow-sm">
						<h1 className="text-lg font-semibold tracking-tight">{title}</h1>
						{desc && <p className="mt-1 text-[13px] text-muted-foreground">{desc}</p>}
						<div className="mt-5">{children}</div>
					</div>
					{footer && <div className="mt-4 text-center text-[13px] text-muted-foreground">{footer}</div>}
					<p className="mt-6 text-center font-mono text-[11px] text-muted-foreground">control-01 · https://49-12-188-31.sslip.io</p>
				</div>
			</main>
		</div>
	)
}

/** A password field's live length hint (at least 12 characters). */
export function PasswordHint({ value }: { value: string }) {
	const n = value.length
	if (n === 0) return <>At least 12 characters. A short sentence you will remember works well.</>
	if (n < 12) return <span className="text-amber-700 dark:text-amber-400">{12 - n} more character{12 - n === 1 ? '' : 's'} needed.</span>
	return <span className="text-emerald-700 dark:text-emerald-400">Long enough.</span>
}
