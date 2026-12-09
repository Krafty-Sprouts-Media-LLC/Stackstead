// #1616: a secret value's field shows dots until its eye is pressed, and
// tells password managers it is not a sign-in field.
import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { noAutofill, SecretInput } from '@/components/secret-input'

describe('SecretInput', () => {
	it('hides the value until the eye shows it', () => {
		render(<SecretInput aria-label="DB_PASSWORD" defaultValue="s3cret" />)
		const field = screen.getByLabelText('DB_PASSWORD')
		expect(field).toHaveAttribute('type', 'password')
		fireEvent.click(screen.getByRole('button', { name: 'Show the value' }))
		expect(field).toHaveAttribute('type', 'text')
		expect(field).toHaveValue('s3cret')
		fireEvent.click(screen.getByRole('button', { name: 'Hide the value' }))
		expect(field).toHaveAttribute('type', 'password')
	})

	it('is never filled from saved logins', () => {
		render(<SecretInput aria-label="DB_PASSWORD" />)
		const field = screen.getByLabelText('DB_PASSWORD')
		expect(field).toHaveAttribute('autocomplete', 'new-password')
		expect(field).toHaveAttribute('data-1p-ignore', 'true')
		expect(field).toHaveAttribute('data-lpignore', 'true')
		expect(field).toHaveAttribute('data-bwignore', 'true')
	})

	it('plain keeps a bare field with the caller own classes', () => {
		render(<SecretInput plain aria-label="DB_PASSWORD" className="mine" />)
		const field = screen.getByLabelText('DB_PASSWORD')
		expect(field).toHaveAttribute('class', 'mine pr-9')
		expect(field).not.toHaveAttribute('data-slot')
		expect(field).toHaveAttribute('autocomplete', 'new-password')
	})

	it('noAutofill turns autofill off for plain fields', () => {
		render(<input aria-label="Release step command" {...noAutofill} />)
		const field = screen.getByLabelText('Release step command')
		expect(field).toHaveAttribute('autocomplete', 'off')
		expect(field).toHaveAttribute('data-1p-ignore', 'true')
	})
})
