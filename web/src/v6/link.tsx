// A plain anchor that the router follows (so the page does not reload), with
// every anchor attribute passed through. Ctrl, Cmd, Shift and middle clicks
// keep the browser's own behaviour.
import { useNavigate } from '@tanstack/react-router'
import type { AnchorHTMLAttributes, MouseEvent } from 'react'

/** An in-app link by its full path. */
export function Go({ href, onClick, ...rest }: AnchorHTMLAttributes<HTMLAnchorElement> & { href: string }) {
	const navigate = useNavigate()
	const go = (e: MouseEvent<HTMLAnchorElement>) => {
		onClick?.(e)
		if (e.defaultPrevented || e.metaKey || e.ctrlKey || e.shiftKey || e.button !== 0) return
		e.preventDefault()
		navigate({ href })
	}
	return <a href={href} onClick={go} {...rest} />
}
