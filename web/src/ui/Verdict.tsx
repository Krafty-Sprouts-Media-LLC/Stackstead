// The plain-language verdict line: the first thing a non-expert reads on a
// record page ("This server is online and has plenty of room.").
import type { ReactNode } from 'react'
import { DOT, PANEL, type Tone } from './tone'

/** Props for Verdict. */
export type VerdictProps = { tone: Tone; children: ReactNode; action?: ReactNode }

/** A tinted line with a dot, a sentence and an optional action. */
export function Verdict({ tone, children, action }: VerdictProps) {
	return (
		<div className={`flex flex-wrap items-center gap-3 rounded-lg border px-4 py-3 ${PANEL[tone]}`}>
			<span aria-hidden="true" className={`h-2 w-2 shrink-0 rounded-full ${DOT[tone]}`} />
			<p className="min-w-0 flex-1 text-[13px] leading-relaxed">{children}</p>
			{action}
		</div>
	)
}
