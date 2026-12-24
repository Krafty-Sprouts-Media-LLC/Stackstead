// V7's toast (the v7 drawing app.js toast(), .toast in app.css): an icon by its
// tone, a bold line and a smaller one under it, in a lifted card at the
// screen's lower right. Shown through sonner, which places and times it.
import { toast } from 'sonner'
import { Glyph, type GlyphName } from '@/components/glyph'

/** What a toast says about: done (ok), a warning, a step to take (brand), or a failure (bad). */
export type ToastTone = 'ok' | 'warn' | 'brand' | 'bad'

const ICON: Record<ToastTone, [GlyphName, string]> = {
	ok: ['okc', 'text-ok-ink'],
	warn: ['warn', 'text-warn-ink'],
	brand: ['sparkle', 'text-brand'],
	bad: ['alert', 'text-err-ink'],
}

/** The card itself. */
export function Toast7({ text, sub, tone = 'ok' }: { text: string; sub?: string; tone?: ToastTone }) {
	const [icon, colour] = ICON[tone]
	// How far an upload is ("42%.") leads its line, in its own span.
	const pct = sub?.match(/^(\d+%\.) (.*)$/s)
	return (
		<div
			data-match="toast"
			role={tone === 'bad' ? 'alert' : 'status'}
			className="flex min-h-auto w-82.5 items-start gap-2.5 rounded-13 bg-surface px-3.5 py-3 font-sans text-ink shadow-float"
		>
			<Glyph name={icon} className={colour} />
			<div className="min-w-0">
				<b data-match="toast-b" className="block leading-toast font-semibold">
					{text}
				</b>
				{sub && (
					<span data-match="toast-s" className="mt-px block text-more leading-bar text-ink-3">
						{pct ? (
							<>
								<span data-match="toast-pct">{pct[1]}</span> {pct[2]}
							</>
						) : (
							sub
						)}
					</span>
				)}
			</div>
		</div>
	)
}

/**
 * Shows a toast; the same id replaces one still showing (an upload's
 * progress), and `keep` holds it until it is replaced.
 */
export function say(text: string, sub?: string, tone: ToastTone = 'ok', id?: string, keep = false) {
	return toast.custom(() => <Toast7 text={text} sub={sub} tone={tone} />, {
		id,
		duration: keep ? Number.POSITIVE_INFINITY : tone === 'bad' ? 8000 : 4200,
		unstyled: true,
	})
}
