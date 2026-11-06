// The frame for signed-out screens (setup, sign in, invite, password link),
// from the approved design (docs/prototype/demo-v4/src/pages/auth): a quiet
// background, the product mark, one card, and this control server's address.
import { LayersIcon } from 'lucide-react'
import type { ReactNode } from 'react'
import { PRODUCT_NAME } from '@/brand'

/** A centred card with a title, an optional description and a footer line. */
export function AuthLayout({
	title,
	desc,
	children,
	footer,
}: {
	title: ReactNode
	desc?: ReactNode
	children: ReactNode
	footer?: ReactNode
}) {
	return (
		<div className="flex min-h-dvh flex-col bg-muted/40">
			<main className="flex flex-1 flex-col items-center justify-center px-4 py-10">
				<div className="w-full max-w-[400px]">
					<div className="mb-6 flex items-center justify-center gap-2.5">
						<span className="grid size-9 place-items-center rounded-lg bg-cobalt-600 text-white">
							<LayersIcon className="size-5" aria-hidden />
						</span>
						<span className="text-lg font-semibold tracking-tight">{PRODUCT_NAME}</span>
					</div>
					<div className="rounded-xl border bg-card p-6 shadow-sm">
						<h1 className="text-lg font-semibold tracking-tight">{title}</h1>
						{desc && <p className="mt-1 text-[13px] text-muted-foreground">{desc}</p>}
						<div className="mt-5">{children}</div>
					</div>
					{footer && <div className="mt-4 text-center text-[13px] text-muted-foreground">{footer}</div>}
					<p className="mt-6 text-center font-mono text-[11px] text-muted-foreground">
						{window.location.origin}
					</p>
				</div>
			</main>
		</div>
	)
}

/** The minimum password length the control server accepts (auth.ValidatePassword). */
export const MIN_PASSWORD = 12

/** A password field's live length hint. */
export function PasswordHint({ value }: { value: string }) {
	const n = value.length
	if (n === 0) return <>At least {MIN_PASSWORD} characters. A short sentence you will remember works well.</>
	if (n < MIN_PASSWORD) {
		const left = MIN_PASSWORD - n
		return (
			<span className="text-amber-700 dark:text-amber-400">
				{left} more character{left === 1 ? '' : 's'} needed.
			</span>
		)
	}
	return <span className="text-emerald-700 dark:text-emerald-400">Long enough.</span>
}

/** A form-level error, announced to screen readers. */
export function FormError({ children }: { children: ReactNode }) {
	if (!children) return null
	return (
		<p role="alert" className="text-[13px] text-destructive">
			{children}
		</p>
	)
}
