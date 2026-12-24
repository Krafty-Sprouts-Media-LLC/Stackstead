// V7's rail beside a server's terminal (the v7 drawing app.css .l7-fs, .l7-cap, .l7-note): a group of
// choices under a small heading, and a note under them. Below 1100px of screen the rows become chips
// and the heading and note go, as drawn. An app's Terminal and Files use places.tsx.
import type { ReactNode } from 'react'
import { cn } from '@/lib/utils'

/** A group of rows under its heading (the v7 drawing .l7-fs, .l7-cap). */
export function RailGroup({ cap, children, match }: { cap: string; children: ReactNode; match?: string }) {
	return (
		<div data-match={match ?? 'l7-fs'} className="grid gap-px max-rail:flex max-rail:flex-wrap max-rail:gap-1">
			<p
				data-match="l7-cap"
				className="mx-2.5 mb-1.5 text-tag font-medium tracking-cap text-ink-3 max-rail:hidden"
			>
				{cap}
			</p>
			{children}
		</div>
	)
}

/** The rail's note under its groups (the v7 drawing .l7-note). */
export function RailNote({ children, className }: { children: ReactNode; className?: string }) {
	return (
		<p
			data-match="l7-note"
			className={cn('mx-2.5 text-fine leading-normal text-ink-3 max-rail:hidden', className)}
		>
			{children}
		</p>
	)
}
