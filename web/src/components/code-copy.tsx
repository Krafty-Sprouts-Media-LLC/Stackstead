// An ID, or a name the server uses, with Copy (#2493; the drawing redesign/ids .code52): selected whole
// with one press, and it breaks anywhere rather than run past its box.
import { copy } from '@/components/copy'
import { Glyph } from '@/components/glyph'
import { cn } from '@/lib/utils'

/** `quiet` is the small grey form under a name. */
export function CodeCopy({ text, quiet, className }: { text: string; quiet?: boolean; className?: string }) {
	return (
		<span data-match="code" className={cn('inline-flex max-w-full items-center gap-0.5', className)}>
			<code
				className={cn(
					'min-w-0 font-mono wrap-anywhere select-all',
					quiet ? 'text-fine text-ink-3' : 'text-more',
				)}
			>
				{text}
			</code>
			<button
				type="button"
				aria-label={`Copy ${text}`}
				data-tip="Copy"
				onClick={() => copy(text, 'Copied.')}
				className="grid size-6.5 shrink-0 place-items-center rounded-8 text-ink-3 hover:bg-fill hover:text-ink"
			>
				<Glyph name="copy" size="sm" />
			</button>
		</span>
	)
}
