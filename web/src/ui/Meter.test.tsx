// Meter: exposes its value to assistive technology and clamps to 0..100.
import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { Meter } from './Meter'

describe('Meter', () => {
	it('is a meter with its value', () => {
		render(<Meter pct={42} label="Disk used" />)
		expect(screen.getByRole('meter', { name: 'Disk used' })).toHaveAttribute('aria-valuenow', '42')
	})

	it('clamps values outside 0..100', () => {
		render(<Meter pct={130} label="Memory used" />)
		expect(screen.getByRole('meter')).toHaveAttribute('aria-valuenow', '100')
	})
})
