// A dialog taller than the window scrolls inside itself instead of running
// off the screen, so its title and its buttons stay reachable (#360).
import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { Field } from '@/routes/backups/form'
import { Dialog, DialogContent, DialogTitle } from './dialog'

describe('dialog', () => {
	it('is no taller than the window and scrolls inside', async () => {
		render(
			<Dialog open>
				<DialogContent>
					<DialogTitle>Add storage</DialogTitle>
				</DialogContent>
			</Dialog>,
		)
		const box = (await screen.findByRole('dialog')) as HTMLElement
		expect(box.className).toMatch(/max-h-\[calc\(100dvh-2rem\)\]/)
		expect(box.className).toMatch(/overflow-y-auto/)
	})

	it("a form field keeps its label on its box when its neighbour has a hint", () => {
		render(<Field label="Bucket" value="" onChange={() => {}} />)
		expect(screen.getByLabelText('Bucket').parentElement?.className).toMatch(/content-start/)
	})
})
