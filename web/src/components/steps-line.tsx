// Where you are in a short job (redesign/v10 creation.css .steps10): its steps in one line, the ones
// behind you ticked, the one you are at filled.
import { Glyph } from '@/components/glyph'
import { cn } from '@/lib/utils'

/** The steps; `at` is the index of the one you are at, or past the last when all are done. */
export function StepsLine({ steps, at }: { steps: string[]; at: number }) {
	return (
		<ol
			aria-label="Progress"
			data-match="steps"
			className="m-0 flex list-none items-center gap-0 p-0 max-page:flex-wrap"
		>
			{steps.map((t, i) => (
				<li
					key={t}
					aria-current={i === at ? 'step' : undefined}
					className={cn(
						'flex items-center gap-2 text-ui font-medium max-page:gap-1.25 max-page:text-note',
						i <= at ? 'text-brand' : 'text-ink-3',
					)}
				>
					{i > 0 && (
						<i
							aria-hidden="true"
							className="mr-1.25 ml-3.25 h-px w-8 bg-line-strong max-page:mr-0 max-page:ml-1.25 max-page:w-2"
						/>
					)}
					<span
						className={cn(
							'grid size-6.5 shrink-0 place-items-center rounded-full border text-fine max-page:size-5',
							i < at && 'border-transparent bg-brand-soft',
							i === at && 'border-brand bg-brand text-brand-ink',
							i > at && 'border-line-strong bg-surface',
						)}
					>
						{i < at ? <Glyph name="check" size="sm" /> : i + 1}
					</span>
					{t}
					{i < at && <span className="sr-only"> (done)</span>}
				</li>
			))}
		</ol>
	)
}
