// Status: state is always a dot plus a word, never colour alone.
import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { Status } from './Status'

describe('Status', () => {
	it('always renders the word', () => {
		for (const tone of ['ok', 'warn', 'err', 'idle', 'run'] as const) {
			const { unmount } = render(<Status tone={tone} label={`State ${tone}`} />)
			expect(screen.getByText(`State ${tone}`)).toBeVisible()
			unmount()
		}
	})

	it('hides the dot from screen readers, since the word already says it', () => {
		const { container } = render(<Status tone="ok" label="Online" />)
		expect(container.querySelector('[aria-hidden="true"]')).not.toBeNull()
	})
})
