// A state shown as a coloured dot plus a word. The word carries the meaning;
// the dot is decoration, hidden from screen readers.
import { DOT, TEXT, type Tone } from './tone'

/** Props for Status. */
export type StatusProps = { tone: Tone; label: string }

/** A dot and a word, for example "Online" in green. */
export function Status({ tone, label }: StatusProps) {
	return (
		<span
			className={`inline-flex items-center gap-1.5 whitespace-nowrap text-[13px] font-medium ${TEXT[tone]}`}
		>
			<span aria-hidden="true" className={`h-2 w-2 shrink-0 rounded-full ${DOT[tone]}`} />
			{label}
		</span>
	)
}
