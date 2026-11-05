import { act, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { applyTheme, savedTheme, ThemeProvider, useTheme } from './theme'

let systemDark = false
beforeEach(() => {
	systemDark = false
	vi.stubGlobal('matchMedia', () => ({
		matches: systemDark,
		addEventListener: () => {},
		removeEventListener: () => {},
	}))
})
afterEach(() => {
	vi.unstubAllGlobals()
	localStorage.clear()
	document.documentElement.className = ''
})

function Probe() {
	const { resolvedTheme, setTheme } = useTheme()
	return (
		<button type="button" onClick={() => setTheme(resolvedTheme === 'dark' ? 'light' : 'dark')}>
			{resolvedTheme}
		</button>
	)
}

describe('theme', () => {
	it('follows the system until a choice is saved', () => {
		systemDark = true
		expect(savedTheme()).toBe('system')
		expect(applyTheme('system')).toBe('dark')
		expect(document.documentElement).toHaveClass('dark')
	})

	it('saves a choice and applies it', () => {
		render(
			<ThemeProvider>
				<Probe />
			</ThemeProvider>,
		)
		expect(screen.getByRole('button')).toHaveTextContent('light')
		act(() => screen.getByRole('button').click())
		expect(screen.getByRole('button')).toHaveTextContent('dark')
		expect(document.documentElement).toHaveClass('dark')
		expect(savedTheme()).toBe('dark')
	})
})
