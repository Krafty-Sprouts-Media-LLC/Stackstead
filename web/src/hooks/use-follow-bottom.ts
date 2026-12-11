// A log box that follows its newest line while the viewer is at the bottom, and
// lets go while they scroll up (#1796). Scroll back to the bottom and it follows again.
import { useCallback, useLayoutEffect, useRef } from 'react'

/** How close to the end still counts as the bottom, in pixels. */
const NEAR = 24

/**
 * Give the box's ref and onScroll; `text` changing brings the newest line into view if it was at the
 * bottom. `key` names what the log is of: when it changes, a new log opens at the bottom.
 */
export function useFollowBottom<T extends HTMLElement>(text: string, key = '') {
	const box = useRef<T>(null)
	const atBottom = useRef(true)
	const last = useRef(key)
	const onScroll = useCallback(() => {
		const el = box.current
		if (el) atBottom.current = el.scrollHeight - el.scrollTop - el.clientHeight <= NEAR
	}, [])
	// biome-ignore lint/correctness/useExhaustiveDependencies: runs when the text or the log's key changes
	useLayoutEffect(() => {
		if (last.current !== key) {
			last.current = key
			atBottom.current = true
		}
		const el = box.current
		if (el && atBottom.current) el.scrollTop = el.scrollHeight
	}, [text, key])
	return { box, onScroll }
}
