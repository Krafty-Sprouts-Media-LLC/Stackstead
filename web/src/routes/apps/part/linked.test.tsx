// #124: a CI deploy's run address is a link in the trigger log.
import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { Linked } from '@/routes/apps/part/TriggerLog'

describe('Linked', () => {
	it('links http and https addresses only', () => {
		render(
			<Linked text="Deployed v2 (https://github.com/org/app/actions/runs/4512) not javascript:alert(1)" />,
		)
		const a = screen.getByRole('link')
		expect(a.getAttribute('href')).toBe('https://github.com/org/app/actions/runs/4512')
		expect(screen.getAllByRole('link')).toHaveLength(1)
	})
})
