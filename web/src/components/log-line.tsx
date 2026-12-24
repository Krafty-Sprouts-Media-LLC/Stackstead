// One line of a log on the dark console (redesign/v10 diagnostics.js .log81, operations.js ownLog10):
// shared by an app's Logs and Stackstead's own logs, so both read the same.
import { Glyph } from '@/components/glyph'
import { clock, dayOf } from '@/components/logs7'
import { cn } from '@/lib/utils'

/** What a line needs to be shown. */
export interface LineOf {
	at: string
	level?: string
	text: string
}

/** A line's level as the panel names it: the ones that say nothing are information. */
export const levelOf = (r: { level?: string }): 'error' | 'warn' | 'info' =>
	r.level === 'error' || r.level === 'warn' ? r.level : 'info'

/** A quiet line in the console, in place of the log. */
export const QUIET = 'px-5.5 py-2.5 font-sans text-console-mute @max-dash-m/page:px-4'

/** One line (redesign/v10 .log81): its time, part, level and words. Pressing it opens its context, by
 * the arrow for a keyboard; choosing some of its words with the pointer does not. */
export function LogLine({
	r,
	who,
	old,
	times,
	wrap,
	onOpen,
}: {
	r: LineOf
	/** Its part; none where one program writes every line. */
	who?: string
	/** A line of a copy that stopped. */
	old?: boolean
	times: boolean
	wrap: boolean
	onOpen: () => void
}) {
	const level = levelOf(r)
	return (
		// biome-ignore lint/a11y/noStaticElementInteractions: the arrow button is the way in for a keyboard.
		// biome-ignore lint/a11y/useKeyWithClickEvents: as above.
		<div
			data-match={old ? 'log-line-old' : `log-line-${level}`}
			onClick={() => !window.getSelection()?.toString() && onOpen()}
			className={cn(
				'grid cursor-pointer items-baseline gap-3 px-5.5 py-1.75 hover:bg-console-hover @max-dash-m/page:px-4 @max-stage:gap-x-2.5 @max-stage:gap-y-1',
				who === undefined
					? times
						? 'grid-cols-line-own @max-stage:grid-cols-line-s'
						: 'grid-cols-line-own-bare @max-stage:grid-cols-line-s'
					: times
						? 'grid-cols-line @max-stage:grid-cols-line-m @max-stage-s:grid-cols-line-s'
						: 'grid-cols-line-bare @max-stage:grid-cols-line-s',
				level === 'error' && 'bg-console-err-soft text-console-err',
				level === 'warn' && 'text-console-warn',
				old && 'shadow-log-old',
			)}
		>
			{times && (
				<time
					dateTime={r.at}
					data-tip={`${dayOf(r.at)}, ${clock(r.at)}`}
					className={cn('text-console-mute tabular-nums', who !== undefined && '@max-stage-s:col-span-full')}
				>
					{clock(r.at)}
				</time>
			)}
			{who !== undefined && <b className="truncate font-normal text-console-part">{who}</b>}
			<em
				className={cn(
					'font-sans text-tag font-medium uppercase not-italic',
					level === 'info' && 'text-console-mute',
				)}
			>
				{level}
			</em>
			<span
				data-match="log-words"
				className={cn(
					'min-w-0 @max-stage:col-span-full @max-stage:row-start-2',
					times && who !== undefined && '@max-stage-s:row-start-3',
					wrap ? 'wrap-anywhere whitespace-pre-wrap' : 'truncate whitespace-pre',
				)}
			>
				{r.text}
			</span>
			<button
				type="button"
				aria-label={`Lines around ${clock(r.at)}${who === undefined ? '' : ` in ${who}`}`}
				className="self-start text-console-mute hover:text-console-ink"
				onClick={(e) => {
					e.stopPropagation()
					onOpen()
				}}
			>
				<Glyph name="right" size="sm" />
			</button>
		</div>
	)
}
