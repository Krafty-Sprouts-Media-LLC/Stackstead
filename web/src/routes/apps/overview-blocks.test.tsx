import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { VisitorsBlock } from '@/routes/apps/overview-blocks'

describe('overview blocks', () => {
	it('says visitor counts are coming, rather than drawing numbers', () => {
		render(<VisitorsBlock />)
		expect(screen.getByText('Visitors')).toBeTruthy()
		expect(screen.getByText('Coming soon')).toBeTruthy()
	})
})
