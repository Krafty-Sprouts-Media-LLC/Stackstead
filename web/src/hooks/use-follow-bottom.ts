// A log box that follows its newest line while the viewer is at the bottom, and
// lets go while they scroll up (#1796). Scroll back to the bottom and it follows again.
import { useCallback, useEffect, useRef } from 'react'

/** How close to the end still counts as the bottom, in pixels. */
const NEAR = 24

/** Give the box's ref and onScroll; `text` changing brings the newest line into view if it was at the bottom. */
export function useFollowBottom<T extends HTMLElement>(text: string) {
	const box = useRef<T>(null)
	const atBottom = useRef(true)
	const onScroll = useCallback(() => {
		const el = box.current
		if (el) atBottom.current = el.scrollHeight - el.scrollTop - el.clientHeight <= NEAR
	}, [])
	// biome-ignore lint/correctness/useExhaustiveDependencies: runs when the text changes
	useEffect(() => {
		const el = box.current
		if (el && atBottom.current) el.scrollTop = el.scrollHeight
	}, [text])
	return { box, onScroll }
}
