// An open tab after an update (#2510): it loads the new dashboard by itself,
// but never over something being typed.
import { act, fireEvent, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { reloadPage } from '@/lib/reload'
import { ME, mockApi, renderAt } from '@/test/app'

vi.mock('@/lib/reload', () => ({ reloadPage: vi.fn() }))

let running = 'v3.3.4'
beforeEach(() => {
	running = 'v3.3.4'
	vi.mocked(reloadPage).mockClear()
	sessionStorage.clear()
	mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: ME },
		'GET /api/v1/control': () => ({ body: { name: 'control-01', running, newerReady: false } }),
		'GET /api/v1/workspaces/w1/activity?limit=50': { body: { items: [] } },
	})
})
afterEach(() => localStorage.clear())

/** The window is looked at again, which asks which version runs. */
const back = () =>
	act(async () => {
		window.dispatchEvent(new Event('visibilitychange'))
	})
const LINE = /A new version of Stackstead is running/

describe('a new version under an open page', () => {
	it('loads the new dashboard at once when nothing is typed', async () => {
		renderAt('/w1/activity')
		await screen.findByRole('searchbox', { name: 'Search activity' })
		await back()
		expect(reloadPage).not.toHaveBeenCalled()
		running = 'v3.3.5'
		await back()
		await waitFor(() => expect(reloadPage).toHaveBeenCalledTimes(1))
	})

	it('waits with a line and a button while something is typed', async () => {
		renderAt('/w1/activity')
		await userEvent.type(await screen.findByRole('searchbox', { name: 'Search activity' }), 'blog')
		await back()
		running = 'v3.3.5'
		await back()
		expect(await screen.findByText(LINE)).toBeInTheDocument()
		expect(reloadPage).not.toHaveBeenCalled()
		await userEvent.click(screen.getByRole('button', { name: 'Reload' }))
		expect(reloadPage).toHaveBeenCalledTimes(1)
	})

	it('does the same when a file of the old dashboard is gone, once', async () => {
		renderAt('/w1/activity')
		await screen.findByRole('searchbox', { name: 'Search activity' })
		fireEvent(window, new Event('vite:preloadError'))
		await waitFor(() => expect(reloadPage).toHaveBeenCalledTimes(1))
		// Still missing after the reload: a line, never a page that reloads for ever.
		fireEvent(window, new Event('vite:preloadError'))
		expect(await screen.findByText(LINE)).toBeInTheDocument()
		expect(reloadPage).toHaveBeenCalledTimes(1)
	})
})
