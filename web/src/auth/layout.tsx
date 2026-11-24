// The frame for signed-out screens, v6 (setup, sign in, the two-step code, an
// invitation, a password link): v6's quiet page, the product mark, one card,
// and this control server's address under it.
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
		<div className="flex min-h-dvh flex-col bg-bg text-ink">
			<main className="flex flex-1 flex-col items-center justify-center px-4 py-10">
				<div className="w-full max-w-100">
					<div className="mb-7 flex items-center justify-center gap-2.5">
						<span className="grid size-9 place-items-center rounded-lg bg-brand text-brand-ink">
							<LayersIcon className="size-5" aria-hidden />
						</span>
						<span className="text-lg font-semibold tracking-tight">{PRODUCT_NAME}</span>
					</div>
					<div className="rounded-2xl bg-surface p-7 shadow-xs ring-1 ring-line">
						<h1 className="text-xl font-semibold tracking-tight">{title}</h1>
						{desc && <p className="mt-1.5 text-ui text-ink-2">{desc}</p>}
						<div className="mt-6">{children}</div>
					</div>
					{footer && <div className="mt-5 text-center text-ui text-ink-3">{footer}</div>}
					<p className="mt-6 text-center font-mono text-tag text-ink-3">{window.location.origin}</p>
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
			<span className="text-warn-ink">
				{left} more character{left === 1 ? '' : 's'} needed.
			</span>
		)
	}
	return <span className="text-ok-ink">Long enough.</span>
}

/** A form-level error, announced to screen readers. */
export function FormError({ children }: { children: ReactNode }) {
	if (!children) return null
	return (
		<p role="alert" className="text-ui text-err-ink">
			{children}
		</p>
	)
}

/** A link that no longer works, or a step that cannot go on: what happened and what to do. */
export function Notice({ title, text, action }: { title: string; text: ReactNode; action?: ReactNode }) {
	return (
		<div className="text-center">
			<p className="font-semibold">{title}</p>
			<p className="mt-1.5 text-ui text-ink-2">{text}</p>
			{action && <div className="mt-5 flex justify-center">{action}</div>}
		</div>
	)
}
