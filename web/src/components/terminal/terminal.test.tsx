// The terminal box (Phase 9, task 5): the live bar and End, output, the
// sentence for each way a session ends, the box for a stopped command, the
// question before a long or risky paste, and the sentence after a reload.
import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { pasteQuestion, TerminalBox } from '@/components/terminal/Terminal'
import { PAGE_WORDS } from '@/components/terminal/useTerminal'
import { FakeSocket, screenLog, useFakeTerminal } from '@/test/terminal'

vi.mock('@/components/terminal/xterm', async () => ({
	makeScreen: (await import('@/test/terminal')).fakeScreen,
}))

/** What each ResizeObserver runs when the box changes. */
const observed: (() => void)[] = []

beforeEach(() => {
	useFakeTerminal()
	observed.length = 0
	vi.stubGlobal(
		'ResizeObserver',
		class {
			constructor(cb: () => void) {
				observed.push(cb)
			}
			observe() {}
			disconnect() {}
		},
	)
})

const box = () =>
	render(
		<TerminalBox
			ws="w1"
			query="app=p1&env=e1&part=web"
			intro={(o) => `A shell inside web (copy ${o.copy} of ${o.of}), as ${o.as}.`}
			label="Terminal in web"
		/>,
	)

const connected = (n = 1) => waitFor(() => expect(FakeSocket.all).toHaveLength(n))

const openIt = async () => {
	await connected()
	const s = FakeSocket.last()
	s.emit({ type: 'opened', copy: 1, of: 2, as: 'root', closesAfter: 900 })
	return s
}

describe('the terminal box', () => {
	it('opens the address for its part and shows the live bar; End sends end', async () => {
		box()
		await connected()
		// The shell starts at the size the box holds (#2492).
		expect(FakeSocket.last().url).toMatch(
			/\/api\/v1\/workspaces\/w1\/terminals\?app=p1&env=e1&part=web&cols=100&rows=30$/,
		)
		expect(screen.getByRole('status')).toHaveTextContent('Connecting…')
		const s = await openIt()
		expect(await screen.findByText(/Connected · closes after 15 minutes without input/)).toBeInTheDocument()
		await userEvent.click(screen.getByRole('button', { name: 'End' }))
		expect(s.sent).toContainEqual({ type: 'end' })
	})

	// #1799: xterm scrolls its own lines; the box around it clips, so a row rounded a pixel over
	// never draws empty scrollbars.
	it('clips the screen instead of scrolling it', async () => {
		box()
		await openIt()
		const host = await screen.findByRole('application', { name: 'Terminal' })
		expect(host).toHaveClass('overflow-hidden')
		expect(host).not.toHaveClass('overflow-auto')
	})

	it('writes the first line and the output to the screen, and sends what is typed', async () => {
		box()
		const s = await openIt()
		await waitFor(() => expect(screenLog.written).toContain('A shell inside web (copy 1 of 2), as root.'))
		s.emit({ type: 'output', data: 'root@web:/app# ' })
		await waitFor(() => expect(screenLog.written).toContain('root@web:/app# '))
		act(() => screenLog.onData?.('ls\r'))
		expect(s.sent).toContainEqual({ type: 'input', data: 'ls\r' })
		// It started at its size, so nothing changes it under the first prompt.
		expect(s.sent.filter((m) => m.type === 'resize')).toEqual([])
	})

	it.each([
		['idle', 'The session closed after 15 minutes without input. Open a new one to keep going.'],
		['limit', 'The session closed after 4 hours, the longest one stays open. Open a new one to keep going.'],
		[
			'server',
			'apps-01 went away (its helper disconnected), so the session ended. Nothing typed after that ran.',
		],
		['off', 'Terminals were switched off for apps-01, so the session ended.'],
		['access', 'Your access changed, so the session ended.'],
		['end', 'You ended the session. Open a new one to keep going.'],
	])('a session ended (%s) says why', async (reason, words) => {
		// The quiet line takes the theme's --term-quiet, whatever it is.
		document.documentElement.style.setProperty('--term-quiet', '#010203')
		box()
		const s = await openIt()
		await waitFor(() => expect(screenLog.written).toContain('A shell inside web'))
		s.emit({ type: 'closed', reason, words })
		await waitFor(() => expect(screenLog.written).toContain(words))
		expect(screen.queryByRole('button', { name: 'End' })).not.toBeInTheDocument()
		// As drawn, the sentence is the box's last, quiet line, under what was on screen.
		expect(screenLog.written).toContain(`\x1b[38;2;1;2;3m${words}\x1b[0m`)
		expect(screen.getByText('Session ended')).toBeInTheDocument()
		document.documentElement.style.removeProperty('--term-quiet')
	})

	it.each([
		['no-shell', 'This image has no shell (common for small images). Logs and Explain still work.'],
		['stopped', 'Nothing is running, so there is nothing to open a shell in.'],
		[
			'off',
			"Terminals are off for apps-01 (ada@example.com, 26 Nov 2026 09:00 UTC). An owner can switch them on in the server's Settings.",
		],
		['access', 'Opening a terminal in an app needs the developer role or higher. Your role is viewer.'],
		[
			'server',
			'apps-01 is not connected. Nothing changed on it. Check it in Servers, then open a new terminal.',
		],
		[
			'old-helper',
			"Update this server's helper to use terminals. apps-01 runs a helper from before terminals.",
		],
	])('a terminal that cannot open (%s) says why, with no terminal', async (reason, words) => {
		box()
		await connected()
		FakeSocket.last().emit({ type: 'closed', reason, words })
		expect(await screen.findByText(words)).toBeInTheDocument()
		expect(screen.queryByRole('application', { name: 'Terminal' })).not.toBeInTheDocument()
	})

	it('a dropped connection ends the session with words, and a new one can be opened', async () => {
		box()
		const s = await openIt()
		s.drop()
		expect(await screen.findByText(/The connection to Stackstead dropped/)).toBeInTheDocument()
		// As drawn, the bar keeps Clear alone; Enter in the box opens a new one.
		expect(screen.queryByRole('button', { name: 'Open a new one' })).not.toBeInTheDocument()
		fireEvent.keyDown(screen.getByRole('region', { name: /^Terminal in/ }), { key: 'Enter' })
		await connected(2)
	})

	it('Enter after the end opens a new session, as drawn', async () => {
		box()
		const s = await openIt()
		await waitFor(() => expect(screenLog.written).toContain('A shell inside web'))
		s.emit({ type: 'closed', reason: 'end', words: 'You ended the session. Open a new one to keep going.' })
		fireEvent.keyDown(screen.getByRole('application', { name: 'Terminal' }), { key: 'Enter' })
		await connected(2)
	})

	it('a stopped command shows the box; Run it anyway and Leave it answer it', async () => {
		box()
		const s = await openIt()
		s.emit({
			type: 'stopped',
			words: 'This deletes the files in the volume data (/app/storage), and nothing undoes it from here.',
			canRun: true,
		})
		const stop = await screen.findByRole('alertdialog', { name: 'Stopped before it ran' })
		expect(stop).toHaveTextContent('Stopped before it ran')
		expect(stop).toHaveTextContent(
			'This deletes the files in the volume data (/app/storage), and nothing undoes it from here.',
		)
		// The terminal is dark in both themes, so the box sets its own ink (#2004).
		expect(stop).toHaveClass('bg-term', 'text-term-ink')
		expect(within(stop).getByRole('button', { name: 'Run it anyway' })).toHaveClass(
			'bg-term-ink',
			'text-term',
		)
		await userEvent.click(within(stop).getByRole('button', { name: 'Run it anyway' }))
		expect(s.sent).toContainEqual({ type: 'runAnyway' })
		expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()

		s.emit({
			type: 'stopped',
			words: 'This deletes the table users and every row in it, and nothing undoes it from here.',
			canRun: true,
		})
		await userEvent.click(await screen.findByRole('button', { name: 'Leave it' }))
		expect(s.sent).toContainEqual({ type: 'leave' })
		expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
	})

	it('on production a developer gets only Leave it, with the reason', async () => {
		box()
		const s = await openIt()
		s.emit({
			type: 'stopped',
			words: 'This deletes every row in users, and nothing undoes it from here.',
			canRun: false,
			why: 'Only an owner or admin can run this on production.',
		})
		const stop = await screen.findByRole('alertdialog', { name: 'Stopped before it ran' })
		expect(stop).toHaveTextContent('Only an owner or admin can run this on production.')
		expect(within(stop).queryByRole('button', { name: 'Run it anyway' })).not.toBeInTheDocument()
		expect(within(stop).getByRole('button', { name: 'Leave it' })).toBeInTheDocument()
	})

	it('a refused Run it anyway brings the box back with Leave it', async () => {
		box()
		const s = await openIt()
		s.emit({
			type: 'stopped',
			words: 'This formats a disk, erasing what is on it, and nothing undoes it from here.',
			canRun: true,
		})
		await userEvent.click(await screen.findByRole('button', { name: 'Run it anyway' }))
		s.emit({ type: 'refused', words: 'Only an owner or admin can run this on production.' })
		const stop = await screen.findByRole('alertdialog', { name: 'Stopped before it ran' })
		expect(stop).toHaveTextContent('This formats a disk')
		expect(stop).toHaveTextContent('Only an owner or admin can run this on production.')
		expect(within(stop).queryByRole('button', { name: 'Run it anyway' })).not.toBeInTheDocument()
	})

	// #2492: a page still settling is narrower; the shell waits for the size it ends on.
	it('opens once, at the size the box settles on, and tells a later size', async () => {
		screenLog.fits = [null, { cols: 24, rows: 10 }, { cols: 132, rows: 40 }]
		box()
		await act(async () => {
			await vi.waitFor(() => expect(observed.length).toBeGreaterThan(0))
			observed.at(-1)?.()
			observed.at(-1)?.()
		})
		await connected()
		expect(FakeSocket.last().url).toMatch(/&cols=132&rows=40$/)
		screenLog.fits = [{ cols: 90, rows: 40 }]
		act(() => observed.at(-1)?.())
		const s = await openIt()
		expect(FakeSocket.all).toHaveLength(1)
		// It changed while the shell was starting, so the shell is told as it opens.
		expect(s.sent).toContainEqual({ type: 'resize', cols: 90, rows: 40 })
	})

	it('Ctrl+V is the browser’s, so it pastes; Ctrl+C without a selection is the shell’s', async () => {
		box()
		await openIt()
		const key = (k: string, more = {}) =>
			screenLog.onKey?.(new KeyboardEvent('keydown', { key: k, ctrlKey: true, ...more }))
		expect(key('v')).toBe(false)
		expect(key('V', { shiftKey: true })).toBe(false)
		expect(key('c')).toBe(true)
	})

	it('pasting more than 5 lines asks first', async () => {
		box()
		await openIt()
		const term = await screen.findByRole('application', { name: 'Terminal' })
		fireEvent.paste(term, { clipboardData: { getData: () => 'a\nb\nc\nd\ne\nf\n' } })
		const ask = await screen.findByRole('alertdialog', { name: 'Paste into the terminal' })
		expect(ask).toHaveTextContent('Paste 6 lines into the terminal?')
		await userEvent.click(within(ask).getByRole('button', { name: 'Paste' }))
		expect(screenLog.pasted).toEqual(['a\nb\nc\nd\ne\nf\n'])
	})

	it('after a reload, the session that was open is not opened again by itself', async () => {
		sessionStorage.setItem('stackstead.terminal.w1.app=p1&env=e1&part=web', '1')
		box()
		expect(await screen.findByText(PAGE_WORDS)).toBeInTheDocument()
		expect(FakeSocket.all).toHaveLength(0)
		const words = screen.getByText(PAGE_WORDS).parentElement as HTMLElement
		expect(words).toHaveAttribute('tabindex', '0')
		fireEvent.keyDown(words, { key: 'Enter' })
		await connected()
	})
})

describe('pasteQuestion', () => {
	it('asks about long pastes and lines on the danger list, not short ordinary ones', () => {
		expect(pasteQuestion('ls -la\npwd\n')).toBeNull()
		expect(pasteQuestion('1\n2\n3\n4\n5\n')).toBeNull()
		expect(pasteQuestion('1\n2\n3\n4\n5\n6')).toMatch(/Paste 6 lines/)
		expect(pasteQuestion('cd /app && rm -rf storage')).toMatch(
			/stops before it runs: cd \/app && rm -rf storage/,
		)
		expect(pasteQuestion('DROP TABLE users;')).toMatch(/stops before it runs/)
		expect(pasteQuestion('FLUSHALL')).toMatch(/stops before it runs/)
		expect(pasteQuestion('rm notes.txt')).toBeNull()
	})
})
