// The frame for signed-out screens, v6 (redesign/v6/views/signin.js): setup,
// sign in, the two-step code, an invitation, a password link. No card: the
// product mark, a title and its lead, the form in one narrow column, and this
// control server's address under it.
import { CircleAlertIcon, CircleCheckIcon, InfoIcon, TriangleAlertIcon } from 'lucide-react'
import type { ReactNode } from 'react'
import { PRODUCT_NAME } from '@/brand'
import { StacksteadTile } from '@/components/mark'
import { cn } from '@/lib/utils'

/** A narrow centred column with a title, an optional lead and a footer line. */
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
				<div className="w-full max-w-95">
					<div className="mb-5.5 flex items-center justify-center gap-2.5">
						<StacksteadTile className="size-7.5" />
						<span className="text-base font-semibold">{PRODUCT_NAME}</span>
					</div>
					<h1 className="text-title-s font-semibold tracking-tight">{title}</h1>
					{desc && <p className="mt-1.5 text-ink-3">{desc}</p>}
					<div className="mt-5">{children}</div>
					{footer && <div className="mt-3.5 text-center text-note text-ink-3">{footer}</div>}
					<p className="mt-5 text-center font-mono text-note break-all text-ink-3">{window.location.host}</p>
				</div>
			</main>
		</div>
	)
}

const NOTE = {
	ok: ['bg-ok-soft', 'text-ok-ink', CircleCheckIcon],
	bad: ['bg-err-soft', 'text-err-ink', CircleAlertIcon],
	warn: ['bg-warn-soft', 'text-warn-ink', TriangleAlertIcon],
	info: ['bg-brand-soft', 'text-brand', InfoIcon],
} as const

/** A soft box with an icon: what happened, in one or two lines. A bad one is announced. */
export function AuthNote({ tone, children }: { tone: keyof typeof NOTE; children: ReactNode }) {
	const [bg, ink, Icon] = NOTE[tone]
	return (
		<div
			role={tone === 'bad' ? 'alert' : undefined}
			className={cn('flex items-start gap-2 rounded-lg px-3 py-2.5 text-note', bg)}
		>
			<Icon className={cn('mt-px size-4 shrink-0', ink)} aria-hidden />
			<span className="min-w-0">{children}</span>
		</div>
	)
}

/** A small centred link line under a form. */
export function AuthLinks({ children }: { children: ReactNode }) {
	return <p className="text-center text-note">{children}</p>
}

/** The minimum password length the control server accepts (auth.ValidatePassword). */
export const MIN_PASSWORD = 12

/** A password field's live length hint. */
export function PasswordHint({ value }: { value: string }) {
	const n = value.length
	if (n === 0) return <>At least {MIN_PASSWORD} characters.</>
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
		<div className="grid gap-3.5">
			<AuthNote tone="warn">{title}</AuthNote>
			<p className="text-note text-ink-3">{text}</p>
			{action && <div>{action}</div>}
		</div>
	)
}
