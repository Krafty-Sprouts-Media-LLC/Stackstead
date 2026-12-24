// The page's one tooltip, as the drawing has it (the v7 drawing app.js showTip, #tip):
// any element with data-tip shows its words on hover or focus, above it (below
// when there is no room), kept 8px inside the window. A first line under 42
// letters is the short kind; later lines are quieter. data-tip-side="right" is for the folded
// menu's icons: beside them, and for the pointer only, since the keyboard opens that menu whole.
import { useEffect, useRef, useState } from 'react'
import { cn } from '@/lib/utils'

type Shown = { lines: string[]; x: number; y: number; on: boolean }

/** Mount once, near the root. */
export function TipLayer() {
	const el = useRef<HTMLDivElement>(null)
	const [tip, setTip] = useState<Shown>({ lines: [], x: 0, y: 0, on: false })
	const target = useRef<Element | null>(null)

	useEffect(() => {
		// What it names may change while it shows: a pressed pin says Unpin, a menu that opened needs no label.
		const watch = new MutationObserver(() => {
			const t = target.current
			if (t?.getAttribute('data-tip')) show(t)
			else hide()
		})
		const show = (t: Element) => {
			const text = t.getAttribute('data-tip')
			if (!text) return
			if (t !== target.current) {
				watch.disconnect()
				watch.observe(t, { attributes: true, attributeFilter: ['data-tip'] })
			}
			target.current = t
			setTip({ lines: text.split('\n'), x: 0, y: 0, on: false })
		}
		const hide = () => {
			watch.disconnect()
			target.current = null
			setTip((s) => ({ ...s, on: false }))
		}
		const over = (e: Event) => {
			const t = (e.target as Element | null)?.closest?.('[data-tip]')
			if (t) {
				if (t !== target.current) show(t)
			} else if (target.current) hide()
		}
		const focus = (e: Event) => {
			const t = (e.target as Element | null)?.closest?.('[data-tip]')
			if (t && t.getAttribute('data-tip-side') !== 'right') show(t)
		}
		document.addEventListener('mouseover', over)
		document.addEventListener('focusin', focus)
		document.addEventListener('focusout', hide)
		document.addEventListener('scroll', hide, true)
		return () => {
			watch.disconnect()
			document.removeEventListener('mouseover', over)
			document.removeEventListener('focusin', focus)
			document.removeEventListener('focusout', hide)
			document.removeEventListener('scroll', hide, true)
		}
	}, [])

	// Place it once its words are in, so its own size is known.
	useEffect(() => {
		const t = target.current
		const box = el.current
		if (!t || !box || tip.on || tip.lines.length === 0) return
		const r = t.getBoundingClientRect()
		const w = box.offsetWidth
		const h = box.offsetHeight
		const beside = t.getAttribute('data-tip-side') === 'right'
		const x = beside ? r.right + 12 : Math.max(8, Math.min(innerWidth - w - 8, r.left + r.width / 2 - w / 2))
		let y = beside ? r.top + (r.height - h) / 2 : r.top - h - 8
		if (y < 8) y = r.bottom + 8
		setTip((s) => ({ ...s, x, y, on: true }))
	}, [tip])

	const short = tip.lines.length === 1 && (tip.lines[0]?.length ?? 0) < 42
	return (
		<div
			ref={el}
			role="tooltip"
			data-match="tip"
			style={{ left: tip.x, top: tip.y }}
			className={cn(
				'pointer-events-none fixed z-95 max-w-72.5 translate-y-0.75 rounded-9 bg-ink px-2.75 py-2.25 text-note leading-tip text-surface opacity-0 shadow-pop transition-tip',
				short && 'px-2.25 py-1.25 text-xs font-medium',
				tip.on && 'translate-y-0 opacity-100',
			)}
		>
			{tip.lines.map((l, i) => (
				// biome-ignore lint/suspicious/noArrayIndexKey: the lines of one tip never move.
				<p key={i} className={cn(i > 0 && 'mt-1.25 text-xs opacity-72')}>
					{l}
				</p>
			))}
		</div>
	)
}
