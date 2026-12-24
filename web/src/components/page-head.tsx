// The heading of a list page (redesign/v10 views.js title8): the page's name, how many things it
// lists, and its one action or its find box at the right.
import type { ReactNode } from 'react'
import { Amount } from '@/components/panel'

/** The page's name, its count and what it offers. */
export function PageHead({
	title,
	count,
	children,
}: {
	title: string
	/** How many things the page lists; left out while they are not read. */
	count?: number
	children?: ReactNode
}) {
	return (
		<header
			data-match="title"
			className="mb-5.5 flex flex-wrap items-center justify-between gap-3 max-page:mb-4"
		>
			<h1 className="flex items-center gap-3.75 text-page font-title8 tracking-title8 max-page:text-page-s">
				{title}
				{count != null && <Amount>{count}</Amount>}
			</h1>
			{children}
		</header>
	)
}

/** What a panel says when it lists nothing (redesign/v10 .empty8). */
export function PanelNote({ children, status }: { children: ReactNode; status?: boolean }) {
	return (
		<div
			data-match="note"
			role={status ? 'status' : undefined}
			className="border-t border-line px-3.75 py-6.25 text-center text-ink-3"
		>
			{children}
		</div>
	)
}

/** A panel's bar of filters and tools, in place of a heading (redesign/v10 .panel8>header with a .switch8). */
export function PanelBar({ children, match }: { children: ReactNode; match?: string }) {
	return (
		<header
			data-match={match}
			className="flex min-h-16.25 flex-wrap items-center justify-between gap-2.5 px-5.5 py-3.25 max-page:min-h-14.25 @max-dash-m/page:px-4"
		>
			{children}
		</header>
	)
}
