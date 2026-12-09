// The typed name in a type-to-confirm dialog copies on click (#1615).
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { toast } from 'sonner'
import { describe, expect, it, vi } from 'vitest'
import { Confirm } from './confirm'

function dialog() {
	return (
		<Confirm
			open
			onOpenChange={() => {}}
			title="Delete wheelsinquirer?"
			desc="It cannot be undone."
			action="Delete"
			typed="wheelsinquirer"
			onConfirm={vi.fn().mockResolvedValue(undefined)}
		/>
	)
}

describe('Confirm, the typed name', () => {
	it('copies the name when it is clicked, says so, and still asks for it to be typed', async () => {
		const user = userEvent.setup()
		render(dialog())
		const del = screen.getByRole('button', { name: 'Delete' })
		expect(del).toBeDisabled()
		await user.click(screen.getByRole('button', { name: 'wheelsinquirer' }))
		expect(await navigator.clipboard.readText()).toBe('wheelsinquirer')
		expect(await screen.findByText('Copied')).toBeInTheDocument()
		// Copying is not confirming: the name is still to be typed or pasted.
		expect(del).toBeDisabled()
		await user.click(screen.getByLabelText(/to confirm/))
		await user.paste('wheelsinquirer')
		expect(del).toBeEnabled()
	})

	it('copies from the keyboard', async () => {
		const user = userEvent.setup()
		render(dialog())
		screen.getByRole('button', { name: 'wheelsinquirer' }).focus()
		await user.keyboard('{Enter}')
		expect(await navigator.clipboard.readText()).toBe('wheelsinquirer')
	})

	// Over plain http there is no clipboard: it says so, and never "Copied".
	it('says it could not copy when there is no clipboard, and never says Copied', async () => {
		const user = userEvent.setup()
		render(dialog())
		vi.spyOn(navigator, 'clipboard', 'get').mockReturnValue(undefined as unknown as Clipboard)
		await user.click(screen.getByRole('button', { name: 'wheelsinquirer' }))
		expect(await screen.findByText('Could not copy; select the name and copy it')).toBeInTheDocument()
		expect(screen.queryByText('Copied')).not.toBeInTheDocument()
		vi.restoreAllMocks()
	})

	// The copy being refused (a permission, say) is not "Copied".
	it('says Copied only when the copy worked', async () => {
		const user = userEvent.setup()
		render(dialog())
		vi.spyOn(navigator.clipboard, 'writeText').mockRejectedValue(new Error('denied'))
		await user.click(screen.getByRole('button', { name: 'wheelsinquirer' }))
		expect(await screen.findByText('Could not copy; select the name and copy it')).toBeInTheDocument()
		expect(screen.queryByText('Copied')).not.toBeInTheDocument()
		vi.restoreAllMocks()
	})

	// One confirmation: the line says it, and no toast says it again.
	it('confirms once, with no toast', async () => {
		const user = userEvent.setup()
		const success = vi.spyOn(toast, 'success')
		const error = vi.spyOn(toast, 'error')
		render(dialog())
		await user.click(screen.getByRole('button', { name: 'wheelsinquirer' }))
		expect(await screen.findByText('Copied')).toBeInTheDocument()
		expect(success).not.toHaveBeenCalled()
		expect(error).not.toHaveBeenCalled()
		vi.restoreAllMocks()
	})
})
