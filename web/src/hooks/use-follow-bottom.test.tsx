import { render } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { useFollowBottom } from './use-follow-bottom'

function Box({ text, k }: { text: string; k: string }) {
	const { box, onScroll } = useFollowBottom<HTMLDivElement>(text, k)
	return <div ref={box} onScroll={onScroll} data-testid="b" />
}

describe('useFollowBottom (#1796)', () => {
	it('a new key opens at the bottom, even when the viewer had scrolled up', () => {
		const { getByTestId, rerender } = render(<Box text="a" k="one" />)
		const el = getByTestId('b')
		Object.defineProperty(el, 'scrollHeight', { configurable: true, value: 1000 })
		Object.defineProperty(el, 'clientHeight', { configurable: true, value: 220 })
		el.scrollTop = 100
		el.dispatchEvent(new Event('scroll'))
		rerender(<Box text="ab" k="one" />)
		expect(el.scrollTop).toBe(100)
		rerender(<Box text="other" k="two" />)
		expect(el.scrollTop).toBe(1000)
	})
})
