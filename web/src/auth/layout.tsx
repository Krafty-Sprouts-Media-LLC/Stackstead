// The frame for signed-out screens, v10 (redesign/v10 core/views/signin.js door11, welcome.css .door11):
// setup, sign in, the two-step code, a forgotten password, a password link, an invitation. A dark side
// with the product's mark and this control server's address; beside it the form: an icon, a title and
// its lead, the fields, and a line under them. On a narrow screen the side goes and the form stays.
import type { ComponentProps, ReactNode } from 'react'
import { PRODUCT_NAME } from '@/brand'
import { Glyph, type GlyphName } from '@/components/glyph'
import { BrandMark, Layers } from '@/components/mark'
import { Button } from '@/components/ui/button'
import { Field, FieldDescription, FieldError, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Spinner } from '@/components/ui/spinner'
import { cn } from '@/lib/utils'

function Brand({ className }: { className?: string }) {
	return (
		<div className={cn('flex items-center gap-2.75 text-door-brand font-switch tracking-tile', className)}>
			<BrandMark />
			<span>{PRODUCT_NAME}</span>
		</div>
	)
}

/** A signed-out page: its icon, title, an optional lead, the form, and a line under it. */
export function AuthLayout({
	icon,
	title,
	desc,
	children,
	footer,
}: {
	icon: GlyphName
	title: ReactNode
	desc?: ReactNode
	children: ReactNode
	footer?: ReactNode
}) {
	return (
		<div data-v7="door" className="grid min-h-dvh bg-surface text-ink door:grid-cols-door">
			<aside
				aria-hidden
				data-v7="door-side"
				className="door-dots hidden flex-col justify-between gap-7.5 bg-rail px-10.5 py-9 text-rail-bright door:flex"
			>
				<Brand />
				<Layers className="w-4/5 max-w-72.5 self-center" />
				<p data-v7="door-host" className="font-mono text-note text-rail-text">
					{window.location.host}
				</p>
			</aside>
			<main className="grid justify-items-center px-5 py-7.5 max-door:content-start door:items-center door:px-6 door:py-11">
				<div data-v7="door-form" className="w-full max-w-98 wrap-anywhere">
					<Brand className="mb-2 door:hidden" />
					<span
						data-v7="door-icon"
						className="hidden size-10.5 place-items-center rounded-12 bg-brand-soft text-brand door:grid"
					>
						<Glyph name={icon} />
					</span>
					<h1 data-v7="door-title" className="mt-4.5 text-door font-door tracking-title8">
						{title}
					</h1>
					{desc && (
						<p data-v7="door-lead" className="mt-1.75 text-ink-2">
							{desc}
						</p>
					)}
					<div data-v7="door-fields" className="mt-6 grid gap-4">
						{children}
					</div>
					{footer && (
						<div data-v7="door-foot" className="mt-5 text-center text-more text-ink-3">
							{footer}
						</div>
					)}
					<p className="mt-6.5 text-center font-mono text-note text-ink-3 door:hidden">
						{window.location.host}
					</p>
				</div>
			</main>
		</div>
	)
}

const NOTE = {
	ok: ['bg-ok-soft', 'text-ok-ink', 'okc'],
	bad: ['bg-err-soft', 'text-err-ink', 'alert'],
	warn: ['bg-warn-soft', 'text-warn-ink', 'info'],
} as const satisfies Record<string, [string, string, GlyphName]>

/** A soft box with an icon: what happened, in one or two lines. A bad one is announced. */
export function AuthNote({ tone, children }: { tone: keyof typeof NOTE; children: ReactNode }) {
	const [bg, ink, icon] = NOTE[tone]
	return (
		<div
			role={tone === 'bad' ? 'alert' : undefined}
			data-v7="door-note"
			className={cn('flex items-start gap-2.5 rounded-10 px-3.5 py-3.25 text-more', bg)}
		>
			<Glyph name={icon} className={cn('mt-px shrink-0', ink)} />
			<span className="min-w-0">{children}</span>
		</div>
	)
}

/** What to know, in small quiet words. */
export function AuthText({ children }: { children: ReactNode }) {
	return (
		<p data-v7="door-text" className="text-more text-ink-3">
			{children}
		</p>
	)
}

/** One labelled box, with a hint or what is wrong under it. */
export function AuthField({
	id,
	label,
	hint,
	error,
	className,
	...input
}: { id: string; label: string; hint?: ReactNode; error?: ReactNode } & Omit<
	ComponentProps<typeof Input>,
	'id'
>) {
	const note = error || hint ? `${id}-note` : undefined
	return (
		<Field data-invalid={input['aria-invalid'] || undefined} className="gap-1.75">
			<FieldLabel htmlFor={id} data-v7="door-label" className="text-more font-badge-s text-ink">
				{label}
			</FieldLabel>
			<Input
				id={id}
				data-v7="door-input"
				aria-describedby={note}
				className={cn('h-10.5 rounded-9 px-2.75', className)}
				{...input}
			/>
			{error ? (
				<FieldError id={note} className="text-note">
					{error}
				</FieldError>
			) : (
				hint && (
					<FieldDescription id={note} data-v7="door-hint" className="text-note text-ink-3">
						{hint}
					</FieldDescription>
				)
			)}
		</Field>
	)
}

/** The page's one button, as wide as the form. */
export function AuthGo({
	busy,
	disabled,
	className,
	children,
	...rest
}: { busy?: boolean } & ComponentProps<typeof Button>) {
	return (
		<Button
			data-v7="door-go"
			disabled={disabled || busy}
			className={cn('h-auto min-h-10.5 w-full py-2 text-sline whitespace-normal', className)}
			{...rest}
		>
			{busy && <Spinner data-icon="inline-start" />}
			{children}
		</Button>
	)
}

/** The class of a link in these pages. */
export const AUTH_LINK = 'font-medium text-brand underline-offset-3 hover:underline'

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
		<>
			<AuthNote tone="warn">
				<b className="font-name">{title}</b>. {text}
			</AuthNote>
			{action}
		</>
	)
}
