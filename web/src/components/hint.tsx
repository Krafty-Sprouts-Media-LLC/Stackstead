// v6's ⓘ hint (redesign/v6 .hint): a small info mark beside a label that shows
// one or two plain sentences on hover or focus.
import { InfoIcon } from 'lucide-react'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'

/** An info mark with its sentence as a tooltip (a new line starts a second part); the sentence is also its accessible name. */
export function InfoHint({ text }: { text: string }) {
	return (
		<Tooltip>
			<TooltipTrigger
				render={
					<span
						role="note"
						aria-label={text.replace(/\n/g, ' ')}
						// biome-ignore lint/a11y/noNoninteractiveTabindex: the hint must be reachable by keyboard to be read.
						tabIndex={0}
						className="inline-grid size-4.5 shrink-0 cursor-help place-items-center rounded-full text-ink-3 outline-none hover:text-brand focus-visible:text-brand"
					/>
				}
			>
				<InfoIcon className="size-3.75" aria-hidden="true" />
			</TooltipTrigger>
			<TooltipContent className="max-w-72 whitespace-pre-line">{text}</TooltipContent>
		</Tooltip>
	)
}
