// The frame for signed-out screens, v10 (redesign/v10-refresh refresh-access.js accessPage10, refresh.css
// .gate10): setup, sign in, the two-step code, a forgotten password, a password link, an invitation. A
// dark side with the product's picture and this control server's address; beside it the light or dark
// colours, an icon, a title and its lead, the fields, and a link under them. On a narrow screen the side
// goes and the form stays.
import { type ComponentProps, type ReactNode, useState } from 'react'
import { PRODUCT_NAME } from '@/brand'
import { Glyph, type GlyphName } from '@/components/glyph'
import { BrandMark } from '@/components/mark'
import { Button } from '@/components/ui/button'
import { Field, FieldDescription, FieldError, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Spinner } from '@/components/ui/spinner'
import { useTheme } from '@/lib/theme'
import { cn } from '@/lib/utils'
import { DoorArt } from './door-art'

function Brand({ className }: { className?: string }) {
	return (
		<div className={cn('flex items-center gap-2.75 font-door tracking-door-brand', className)}>
			<BrandMark />
			<span>{PRODUCT_NAME}</span>
		</div>
	)
}

function ThemeButton() {
	const { resolvedTheme, setTheme } = useTheme()
	const dark = resolvedTheme === 'dark'
	return (
		<Button
			variant="ghost"
			size="icon"
			aria-label={dark ? 'Use light colours' : 'Use dark colours'}
			title={dark ? 'Light colours' : 'Dark colours'}
			onClick={() => setTheme(dark ? 'light' : 'dark')}
		>
			<Glyph name={dark ? 'sun' : 'moon'} />
		</Button>
	)
}

/** A signed-out page: its icon, title, an optional lead, the form, and a line under it. */
export function AuthLayout({
	icon,
	title,
	desc,
	say = 'Your apps, on your servers.',
	children,
	footer,
}: {
	icon: GlyphName
	title: ReactNode
	desc?: ReactNode
	/** The words under the picture. */
	say?: string
	children: ReactNode
	footer?: ReactNode
}) {
	return (
		<div className="grid min-h-dvh bg-surface tracking-body text-ink door:grid-cols-door">
			<aside
				aria-hidden
				data-match="door-side"
				className="door-ground sticky top-0 hidden h-dvh flex-col items-start justify-between overflow-hidden p-door-side text-rail-bright door:flex"
			>
				<Brand className="text-door-brand" />
				<div className="w-full self-center text-center">
					<DoorArt className="mx-auto mb-4 block max-h-door-art w-full max-w-157.5" />
					<p data-match="door-say" className="text-door-say font-semibold tracking-door-say">
						{say}
					</p>
					<p
						data-match="door-say-2"
						className="mx-auto mt-3.25 max-w-95 text-sec leading-start text-door-ink"
					>
						Deploy, monitor and recover your services from one place.
					</p>
				</div>
				<p data-match="door-host" className="flex items-center gap-2.75 text-more text-door-ink-2">
					<Glyph name="shield" size="sm" />
					{window.location.host}
				</p>
			</aside>
			<main className="flex min-h-dvh min-w-0 flex-col px-door-form py-7">
				<div className="mb-7.5 flex items-center justify-end">
					<Brand className="mr-auto text-door-brand-s door:hidden" />
					<ThemeButton />
				</div>
				<div data-match="door-form" className="m-auto grid w-full max-w-103.75 gap-4.5 wrap-anywhere">
					<span
						data-match="door-icon"
						className="grid size-12 place-items-center rounded-14 bg-brand-soft text-brand"
					>
						<Glyph name={icon} size="lg" />
					</span>
					<h1 data-match="door-title" className="text-door font-hello tracking-title8">
						{title}
					</h1>
					{desc && (
						<p data-match="door-lead" className="-mt-2 mb-1.5 leading-start text-ink-2">
							{desc}
						</p>
					)}
					{children}
					{footer && <div className="text-center">{footer}</div>}
				</div>
				<p className="mt-10 text-center text-fine text-ink-2 door:hidden">{window.location.host}</p>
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
			data-match="door-note"
			className={cn('flex items-start gap-2.5 rounded-12 px-3.5 py-3.25 text-more', bg)}
		>
			<Glyph name={icon} className={cn('mt-px shrink-0', ink)} />
			<span className="min-w-0">{children}</span>
		</div>
	)
}

/** What to know, in small quiet words. */
export function AuthText({ children }: { children: ReactNode }) {
	return (
		<p data-match="door-text" className="leading-start text-ink-2">
			{children}
		</p>
	)
}

/** One labelled box, with a hint or what is wrong under it. A password can be shown while it is typed. */
export function AuthField({
	id,
	label,
	hint,
	error,
	className,
	type,
	...input
}: { id: string; label: string; hint?: ReactNode; error?: ReactNode } & Omit<
	ComponentProps<typeof Input>,
	'id'
>) {
	const [shown, setShown] = useState(false)
	const secret = type === 'password'
	const note = error || hint ? `${id}-note` : undefined
	return (
		<Field data-invalid={input['aria-invalid'] || undefined} className="gap-1.75">
			<FieldLabel htmlFor={id} data-match="door-label" className="leading-normal font-badge-s! text-ink">
				{label}
			</FieldLabel>
			<div className="relative">
				<Input
					id={id}
					data-match="door-input"
					aria-describedby={note}
					type={secret && shown ? 'text' : type}
					className={cn(
						'h-11 rounded-9 px-2.75 py-0 leading-normal font-row tracking-none shadow-field',
						secret && 'pr-10.5',
						className,
					)}
					{...input}
				/>
				{secret && (
					<button
						type="button"
						aria-label={shown ? `Hide ${label.toLowerCase()}` : `Show ${label.toLowerCase()}`}
						onClick={() => setShown(!shown)}
						className="absolute top-1 right-1.25 grid size-8.75 place-items-center rounded-lg text-ink-2 hover:text-ink"
					>
						<Glyph name={shown ? 'eyeoff' : 'eye'} size="sm" />
					</button>
				)}
			</div>
			{error ? (
				<FieldError id={note} className="text-more">
					{error}
				</FieldError>
			) : (
				hint && (
					<FieldDescription id={note} data-match="door-hint" className="text-fine text-ink-2">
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
			data-match="door-go"
			disabled={disabled || busy}
			className={cn('mt-1.25 h-auto min-h-11 w-full rounded-8! py-2 whitespace-normal', className)}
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
