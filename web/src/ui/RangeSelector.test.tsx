// RangeSelector: the five time ranges the metrics API accepts.
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { RangeSelector } from './RangeSelector'

describe('RangeSelector', () => {
	it('offers the API ranges and reports the choice', async () => {
		const onChange = vi.fn()
		render(<RangeSelector value="24h" onChange={onChange} />)
		expect(screen.getAllByRole('radio').map((r) => r.getAttribute('value'))).toEqual([
			'1h',
			'6h',
			'24h',
			'7d',
			'30d',
		])
		expect(screen.getByRole('group', { name: 'Time range' })).toBeInTheDocument()
		expect(screen.getByRole('radio', { name: '24h' })).toBeChecked()
		await userEvent.click(screen.getByRole('radio', { name: '7d' }))
		expect(onChange).toHaveBeenCalledWith('7d')
	})
})
