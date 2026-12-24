// Where the frame's page area stands when the page changes (#2197). It is one element for every page, so
// it would keep the last page's place: another page opens at its top, and Back and Forward return to where
// that page was left. A change of filter, tab or part on the same page moves nothing.
import { useRouter, useRouterState } from '@tanstack/react-router'
import { type RefObject, useEffect, useLayoutEffect, useRef } from 'react'

/** How long Back waits for a page to be long enough again, while it reads what it shows. */
const RETURN_MS = 2000

export function usePageScroll(box: RefObject<HTMLElement | null>) {
	const router = useRouter()
	const path = useRouterState({ select: (s) => s.location.pathname })
	const places = useRef(new Map<string, number>())
	const at = useRef(path)
	const back = useRef(false)

	useEffect(
		() =>
			router.history.subscribe(({ action }) => {
				back.current = action.type === 'BACK' || action.type === 'FORWARD' || action.type === 'GO'
			}),
		[router],
	)

	useEffect(() => {
		const el = box.current
		if (!el) return
		const keep = () => places.current.set(at.current, el.scrollTop)
		el.addEventListener('scroll', keep, { passive: true })
		return () => el.removeEventListener('scroll', keep)
	}, [box])

	useLayoutEffect(() => {
		const el = box.current
		if (!el || at.current === path) return
		at.current = path
		const to = back.current ? (places.current.get(path) ?? 0) : 0
		back.current = false
		el.scrollTop = to
		if (to === 0) return
		// The page may still be reading: go there once it is long enough, unless the person scrolls first.
		const until = Date.now() + RETURN_MS
		let frame = 0
		const stop = () => {
			cancelAnimationFrame(frame)
			for (const e of ['wheel', 'touchmove', 'keydown', 'pointerdown']) el.removeEventListener(e, stop)
		}
		const tryAgain = () => {
			if (Math.abs(el.scrollTop - to) <= 1 || Date.now() > until) return stop()
			el.scrollTop = to
			frame = requestAnimationFrame(tryAgain)
		}
		for (const e of ['wheel', 'touchmove', 'keydown', 'pointerdown'])
			el.addEventListener(e, stop, { passive: true })
		frame = requestAnimationFrame(tryAgain)
		return stop
	}, [box, path])
}
