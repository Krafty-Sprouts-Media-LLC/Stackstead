// HrefLink: a plain anchor the router follows, for the old pieces still using
// it (the bell, the assistant's dock). The second sidebar menu that lived here
// is gone: every v6 page lists its own sections.
import { useNavigate } from '@tanstack/react-router'
import type { MouseEvent, ReactNode } from 'react'

/** A link to an address the router knows, as a plain anchor that navigates in place. */
export function HrefLink({
	href,
	className,
	children,
	title,
	current,
	'data-match': match,
	'aria-label': label,
	'data-tip': tip,
	'data-tip-side': side,
	onPick,
}: {
	href: string
	className?: string
	children: ReactNode
	title?: string
	current?: boolean
	/** The name the V7 match check finds it by (e2e/match.mjs). */
	'data-match'?: string
	'aria-label'?: string
	/** What it says under the pointer, and on which side: a folded row's name. */
	'data-tip'?: string
	'data-tip-side'?: string
	/** Runs as it is followed, such as closing the panel it is in. */
	onPick?: () => void
}) {
	const navigate = useNavigate()
	const go = (e: MouseEvent) => {
		if (e.metaKey || e.ctrlKey || e.shiftKey || e.button !== 0) return
		e.preventDefault()
		onPick?.()
		navigate({ href })
	}
	return (
		<a
			href={href}
			onClick={go}
			className={className}
			title={title}
			aria-label={label}
			data-tip={tip}
			data-tip-side={side}
			data-match={match}
			aria-current={current ? 'page' : undefined}
		>
			{children}
		</a>
	)
}
