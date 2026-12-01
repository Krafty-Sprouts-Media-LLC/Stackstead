// The width of an element, kept current as it changes. V7's pages lay themselves
// out by the room they have (the chosen item beside a list, or under its row),
// and a part of the page that must exist only once reads it here rather than
// rendering in both places and hiding one with CSS.
import { type RefObject, useEffect, useState } from 'react'

/** The element's width in pixels; 0 until it is measured (and always 0 where nothing lays out, as in tests). */
export function useWidth(ref: RefObject<HTMLElement | null>): number {
	const [width, setWidth] = useState(0)
	useEffect(() => {
		const el = ref.current
		if (!el || typeof ResizeObserver === 'undefined') return
		const ro = new ResizeObserver(() => setWidth(el.getBoundingClientRect().width))
		ro.observe(el)
		setWidth(el.getBoundingClientRect().width)
		return () => ro.disconnect()
	}, [ref])
	return width
}
