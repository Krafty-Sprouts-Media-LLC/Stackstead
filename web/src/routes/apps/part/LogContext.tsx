// One line of the log with the lines around it, in a panel at the side (redesign/v10 diagnostics.js
// inspect81 "Log context"): from the same part, just before and after, the chosen one marked; a link
// to it, and Ask why. A line the server gives a cursor reads its neighbours there; a line only
// Stackstead kept (a stopped copy's) shows the ones already on the page.
import { useQuery } from '@tanstack/react-query'
import { useEffect, useRef } from 'react'
import { copy } from '@/components/copy'
import { Glyph } from '@/components/glyph'
import { clock, dayOf } from '@/components/logs7'
import { buttonVariants } from '@/components/ui/button'
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { cn } from '@/lib/utils'

/** What the panel needs of a line. */
export interface ContextLine {
	at: string
	text: string
	level?: string
	cursor?: string
}

/** The panel; closed while `line` is null. */
export function LogContext({
	part,
	aroundKey,
	around,
	line,
	near,
	link,
	onAsk,
	onClose,
}: {
	/** Who wrote it: the part's name, or "the helper log". */
	part: string
	/** Reads the lines around a cursor, and the key its answers are kept under. */
	aroundKey: unknown[]
	around: (cursor: string) => Promise<{ lines: ContextLine[] }>
	line: ContextLine | null
	/** The part's lines on the page around it, oldest first, for a line with no cursor. */
	near: ContextLine[]
	/** The address that opens Logs at this line; without it there is no Copy link. */
	link?: string
	/** Asks the assistant about the line; absent where the assistant is off. */
	onAsk?: () => void
	onClose: () => void
}) {
	const q = useQuery({
		queryKey: [...aroundKey, line?.cursor],
		enabled: !!line?.cursor,
		queryFn: () => around(line?.cursor ?? ''),
	})
	const chosen = useRef<HTMLLIElement>(null)
	const lines: ContextLine[] = line?.cursor
		? [...(q.data?.lines ?? [])].sort((a, b) => Date.parse(a.at) - Date.parse(b.at))
		: near
	const is = (l: ContextLine) =>
		line?.cursor ? l.cursor === line.cursor : l.at === line?.at && l.text === line?.text
	const ready = lines.length > 0
	useEffect(() => {
		if (ready) chosen.current?.scrollIntoView?.({ block: 'center' })
	}, [ready])
	return (
		<Sheet open={!!line} onOpenChange={(o) => !o && onClose()}>
			<SheetContent className="w-full! max-w-xl! gap-0">
				<SheetHeader className="border-b border-line">
					<SheetTitle>Log context</SheetTitle>
					<SheetDescription>
						{line && `Lines around ${dayOf(line.at)}, ${clock(line.at)} in ${part}`}
					</SheetDescription>
				</SheetHeader>
				<div className="scroll-thin min-h-0 flex-1 overflow-auto p-4">
					{line?.cursor && q.isPending && <p className="text-ink-3">Reading the lines around it…</p>}
					{line?.cursor && q.isError && (
						<p className="text-err-ink">The lines around it could not be read. Try again.</p>
					)}
					<ol className="grid gap-0.5">
						{lines.map((l, i) => (
							<li
								// biome-ignore lint/suspicious/noArrayIndexKey: two lines can be identical, and they keep their order.
								key={i}
								ref={is(l) ? chosen : undefined}
								aria-current={is(l) ? 'true' : undefined}
								className={cn(
									'rounded-9 px-3 py-2 font-mono text-fine leading-relaxed whitespace-pre-wrap wrap-anywhere',
									l.level === 'error' && 'text-err-ink',
									l.level === 'warn' && 'text-warn-ink',
									is(l) && 'bg-brand-soft',
								)}
							>
								<time dateTime={l.at} className="block text-tag text-ink-3">
									{clock(l.at)}
								</time>
								{l.text}
							</li>
						))}
					</ol>
				</div>
				<footer className="flex flex-wrap gap-2 border-t border-line p-4">
					{link && (
						<button
							type="button"
							className={buttonVariants({ variant: 'outline', size: 'sm' })}
							onClick={() => copy(link)}
						>
							<Glyph name="link" size="sm" />
							Copy link
						</button>
					)}
					<button
						type="button"
						disabled={!ready}
						className={buttonVariants({ variant: 'outline', size: 'sm' })}
						onClick={() => copy(lines.map((l) => `${clock(l.at)} ${l.text}`).join('\n'))}
					>
						<Glyph name="copy" size="sm" />
						Copy lines
					</button>
					{onAsk && (
						<button
							type="button"
							className={cn(buttonVariants({ variant: 'ghost', size: 'sm' }), 'text-brand')}
							onClick={onAsk}
						>
							<Glyph name="sparkle" size="sm" />
							Ask why
						</button>
					)}
				</footer>
			</SheetContent>
		</Sheet>
	)
}
