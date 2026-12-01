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
	'data-v7': v7,
}: {
	href: string
	className?: string
	children: ReactNode
	title?: string
	current?: boolean
	/** The name the V7 match check finds it by (e2e/v7-match.mjs). */
	'data-v7'?: string
}) {
	const navigate = useNavigate()
	const go = (e: MouseEvent) => {
		if (e.metaKey || e.ctrlKey || e.shiftKey || e.button !== 0) return
		e.preventDefault()
		navigate({ href })
	}
	return (
		<a
			href={href}
			onClick={go}
			className={className}
			title={title}
			data-v7={v7}
			aria-current={current ? 'page' : undefined}
		>
			{children}
		</a>
	)
}
