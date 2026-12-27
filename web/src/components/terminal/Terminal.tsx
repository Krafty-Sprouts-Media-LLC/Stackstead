// The terminal box (Phase 9, redesign/compare-phase9-terminal-v1.html, right
// side): a thin bar that says the session is live and when it closes by
// itself, with End; the terminal itself (xterm.js, loaded when it opens); and,
// only when it happens, the box for a command stopped before it ran.
//
// Copy and paste as the design, 5.6: select to copy; Ctrl+V and Ctrl+Shift+V
// paste (Cmd+V on a Mac, #2492); Ctrl+C copies when text is selected and interrupts otherwise; a
// right-click menu with Copy, Paste and Select all; bracketed paste; a
// question before pasting more than 5 lines or a line on the danger list;
// clickable links; find with Ctrl+Shift+F; the terminal fits its box.
import { type ReactNode, type RefObject, useCallback, useEffect, useRef, useState } from 'react'
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'
import { inColour } from './colour'
import type { Opened, Size } from './useTerminal'
import { useTerminal } from './useTerminal'
import type { Screen } from './xterm'

/** The box holds still for this long before its size is taken: a page still settling is narrower. */
const SETTLED_MS = 100
/** And no longer than this, whatever it does. */
const MEASURE_MS = 1000
/** What a shell gets when its box could not be measured. */
const USUAL: Size = { cols: 80, rows: 24 }

/** Pastes longer than this many lines are asked about first. */
const PASTE_LINES = 5

// The lines the control server stops before they run, roughly: a paste
// holding one is asked about first (the control server still checks it).
const RISKY =
	/(^|[;&|(]\s*)(sudo\s+)?(rm\s+(-\S*\s+)*-\S*[rR]|mkfs|dd\s.*of=\/dev\/|shutdown|reboot|halt|poweroff)|docker(-compose)?\s.*\b(rm|prune|down\s.*(-v|--volumes))\b|\b(drop\s+(database|table|schema)|truncate)\b|\bflush(all|db)\b|\bconfig\s+set\s+dir\b/i

/** Why a paste needs a question first, or null. */
export function pasteQuestion(text: string): string | null {
	const lines = text.replace(/\r\n?/g, '\n').replace(/\n$/, '').split('\n')
	const risky = lines.find((l) => RISKY.test(l))
	if (risky) return `This paste has a line Stackstead stops before it runs: ${risky.trim()}. Paste it?`
	if (lines.length > PASTE_LINES)
		return `Paste ${lines.length} lines into the terminal? Each line runs as it arrives.`
	return null
}

const isMac = () => typeof navigator !== 'undefined' && /Mac|iPhone|iPad/.test(navigator.platform)

/** Reasons after which a new session can be opened from the box. */
const REOPEN = new Set(['end', 'idle', 'limit', 'exited', 'page', 'server', 'failed'])

/** A terminal for query (app=&env=&part= or server=); intro is its first, dim line. */
export function TerminalBox({
	ws,
	query,
	intro,
	label,
	who,
	typeRef,
	short = false,
}: {
	ws: string
	query: string
	intro: (o: Opened) => string
	/** Names the terminal for screen readers: "Terminal in web". */
	label: string
	/** What the bar names at its left (the v7 drawing .t7-who): the server or part the shell is in. */
	who?: ReactNode
	/** Gets a function that types a command at the prompt without running it. */
	typeRef?: RefObject<((text: string) => void) | null>
	/** About half the screen tall, with the page going on under it (an app's); else it fills the height. */
	short?: boolean
}) {
	const host = useRef<HTMLDivElement>(null)
	const screen = useRef<Screen | null>(null)
	const write = useCallback((d: string) => screen.current?.write(d), [])
	/** What the box holds, measured before the shell starts (#2492). */
	const [size, setSize] = useState<Size | null>(null)
	// The first line says where the shell runs, before anything it writes.
	const introRef = useRef(intro)
	introRef.current = intro
	const t = useTerminal(ws, query, size, write, (o) =>
		write(`${inColour('--term-quiet', introRef.current(o))}\r\n`),
	)
	const [ask, setAsk] = useState<{ text: string; words: string } | null>(null)
	const [menu, setMenu] = useState<{ x: number; y: number } | null>(null)
	const [finding, setFinding] = useState(false)
	// Whether the screen is drawn: a session can end before it is.
	const [shown, setShown] = useState(false)
	const [needle, setNeedle] = useState('')
	const findInput = useRef<HTMLInputElement>(null)
	useEffect(() => {
		if (finding) findInput.current?.focus()
	}, [finding])
	const open = t.state.phase === 'open'
	const opened = t.state.phase === 'open' ? t.state.opened : null

	const paste = useCallback((text: string) => {
		const q = pasteQuestion(text)
		if (q) setAsk({ text, words: q })
		else screen.current?.paste(text)
	}, [])
	if (typeRef) typeRef.current = (text) => screen.current?.paste(text)
	const copy = useCallback(() => {
		const sel = screen.current?.getSelection()
		if (sel) void navigator.clipboard?.writeText(sel)
	}, [])

	// The terminal on screen, drawn and measured before the shell starts.
	const { input, resize } = t
	const drawing = t.state.phase !== 'closed'
	useEffect(() => {
		if (!drawing || !host.current || screen.current) return
		let gone = false
		const el = host.current
		let observer: ResizeObserver | undefined
		let late: ReturnType<typeof setTimeout> | undefined
		let settled: ReturnType<typeof setTimeout> | undefined
		// Its font first (#2031): xterm measures its cells once, as it opens, and measured with the
		// fallback font it draws the web font's wider letters past them, and the cursor columns early.
		void Promise.all([import('./xterm'), fontReady(el)]).then(([{ makeScreen }]) => {
			if (gone) return
			const s = makeScreen(el)
			setShown(true)
			s.onData(input)
			s.onKey((e) => {
				if (e.type !== 'keydown') return true
				const mod = isMac() ? e.metaKey : e.ctrlKey
				const key = e.key.toLowerCase()
				if (mod && key === 'c' && (e.shiftKey || isMac() || s.hasSelection())) {
					copy()
					return false
				}
				// The browser pastes (#2492): plain Ctrl+V too, which a shell would only take as "quote the next key".
				if (mod && key === 'v' && !e.altKey) return false
				if (e.ctrlKey && e.shiftKey && key === 'f') {
					setFinding(true)
					return false
				}
				return true
			})
			screen.current = s
			// The shell starts at the size the box settles on (#2191, #2492): each new size starts the
			// wait again, and one that never settles, or stays too narrow, starts all the same.
			let to: Size | null = null
			let taken = false
			const take = () => {
				if (gone) return
				taken = true
				clearTimeout(settled)
				clearTimeout(late)
				setSize(to ?? USUAL)
			}
			const refit = () => {
				const next = s.fit()
				if (!next || (to && next.cols === to.cols && next.rows === to.rows)) return
				to = next
				if (taken) {
					setSize(next)
					resize(next.cols, next.rows)
					return
				}
				clearTimeout(settled)
				settled = setTimeout(take, SETTLED_MS)
			}
			late = setTimeout(take, MEASURE_MS)
			refit()
			if (typeof ResizeObserver !== 'undefined') {
				observer = new ResizeObserver(refit)
				observer.observe(el)
			}
			s.focus()
		})
		return () => {
			gone = true
			clearTimeout(late)
			clearTimeout(settled)
			observer?.disconnect()
		}
	}, [drawing, input, resize, copy])

	// Ended for good: the terminal goes; a new session starts afresh.
	useEffect(() => {
		if (t.state.phase !== 'closed') return
		return () => {
			screen.current?.dispose()
			screen.current = null
			setShown(false)
		}
	}, [t.state.phase])
	useEffect(() => () => screen.current?.dispose(), [])

	// Pasting asks first when it should; the terminal pastes the rest. The
	// box is drawn again when a session ends or a new one starts.
	// biome-ignore lint/correctness/useExhaustiveDependencies: the phase decides whether the box (host) is drawn.
	useEffect(() => {
		// On the box around the terminal (#2031), so a paste anywhere in it is asked about.
		const el = host.current?.parentElement ?? host.current
		if (!el) return
		const onPaste = (e: ClipboardEvent) => {
			const text = e.clipboardData?.getData('text/plain') ?? ''
			if (!pasteQuestion(text)) return
			e.preventDefault()
			e.stopPropagation()
			paste(text)
		}
		el.addEventListener('paste', onPaste, true)
		return () => el.removeEventListener('paste', onPaste, true)
	}, [paste, t.state.phase])

	// Ended: its sentence is the box's last, quiet line (the v7 drawing tabTerminal7: "The session
	// ended. Open a new one."), under what was on screen, which stays to be copied.
	const closedWords = t.state.phase === 'closed' ? t.state.words : null
	const said = useRef<string | null>(null)
	useEffect(() => {
		if (!closedWords) {
			said.current = null
			return
		}
		if (said.current === closedWords || !shown || !screen.current) return
		said.current = closedWords
		write(`\r\n${inColour('--term-quiet', closedWords)}\r\n`)
	}, [closedWords, shown, write])

	/** A new session: its box is drawn and measured afresh. */
	const again = () => {
		setSize(null)
		t.reopen()
	}
	const minutes = Math.round((opened?.closesAfter ?? 900) / 60)
	const reopen = t.state.phase === 'closed' && REOPEN.has(t.state.reason)
	// Never drawn (refused, after a reload, or ended at once): the sentence alone in the box.
	const never = t.state.phase === 'closed' && (!shown || !t.state.wasOpen)
	const bar = 'h-6.5 rounded-7 px-2.5 text-note text-term-btn hover:bg-term-hover disabled:opacity-50'
	const box = cn(
		'min-h-0 flex-1 overflow-hidden font-mono text-more leading-term text-term-ink cursor-text',
		short ? 'p-5 @max-cells-s:p-3.5' : 'px-4.5 py-3.5',
	)
	return (
		<section
			aria-label={label}
			data-match="t7-panel"
			className={cn(
				'flex min-w-0 flex-col overflow-hidden rounded-panel bg-term shadow-term',
				short ? 'h-shell rounded-card! max-page:rounded-13!' : 'h-term min-h-term',
			)}
			onKeyDown={(e) => {
				// As drawn, Enter after the end opens a new session.
				if (reopen && e.key === 'Enter') again()
			}}
		>
			<div
				data-match="t7-top"
				className={cn(
					'flex flex-wrap items-center gap-3 border-b border-term-line text-note leading-bar text-term-bar',
					short ? 'px-4.5 py-3' : 'px-3.5 py-2.25',
				)}
			>
				{who}
				{t.state.phase === 'closed' ? (
					<span data-match="t7-st">
						<span className="text-term-off" aria-hidden="true">
							○
						</span>{' '}
						Session ended
					</span>
				) : open ? (
					<span data-match="t7-st">
						<span className="text-term-ok" aria-hidden="true">
							●
						</span>{' '}
						Connected · closes after {minutes} minutes without input
					</span>
				) : (
					<span data-match="t7-st" role="status">
						Connecting…
					</span>
				)}
				<span className="flex-1" />
				<button type="button" data-match="t7-b" className={bar} onClick={() => screen.current?.clear()}>
					Clear
				</button>
				{/* Ended, the bar keeps Clear alone, as drawn: Enter in the box opens a new session. */}
				{t.state.phase !== 'closed' && (
					<button type="button" data-match="t7-b-end" className={bar} onClick={t.end} disabled={!open}>
						End
					</button>
				)}
			</div>
			{finding && (
				<form
					className="flex items-center gap-2 border-b border-term-ink/10 px-4 py-1.5 text-note"
					onSubmit={(e) => {
						e.preventDefault()
						screen.current?.find(needle)
					}}
				>
					<input
						aria-label="Find in the terminal"
						className="h-6 min-w-0 flex-1 rounded-md bg-term-ink/10 px-2 text-term-ink outline-none"
						value={needle}
						ref={findInput}
						onChange={(e) => setNeedle(e.target.value)}
						onKeyDown={(e) => {
							if (e.key === 'Escape') {
								setFinding(false)
								screen.current?.focus()
							}
						}}
					/>
					<button type="submit" className="h-6 rounded-md bg-term-ink/10 px-2.5">
						Next
					</button>
					<button
						type="button"
						className="h-6 rounded-md bg-term-ink/10 px-2.5"
						onClick={() => screen.current?.find(needle, true)}
					>
						Previous
					</button>
					<button
						type="button"
						className="h-6 rounded-md bg-term-ink/10 px-2.5"
						onClick={() => {
							setFinding(false)
							screen.current?.focus()
						}}
					>
						Close
					</button>
				</form>
			)}
			{/* The box, and what opens over it (the menu, a stopped line, a question before pasting). */}
			<div className="relative flex min-h-0 flex-1 flex-col">
				{never ? (
					// Focusable, so Enter here opens a new session, as it does in an ended terminal.
					<div data-match="t7-box" className={box} tabIndex={reopen ? 0 : undefined}>
						<p role="status" data-match="t7-t" className="whitespace-pre-wrap text-term-quiet">
							{closedWords}
						</p>
					</div>
				) : (
					<div
						role="application"
						aria-label="Terminal"
						data-match="t7-box"
						className={box}
						onContextMenu={(e) => {
							e.preventDefault()
							const r = e.currentTarget.getBoundingClientRect()
							setMenu({ x: e.clientX - r.left, y: e.clientY - r.top })
						}}
						onClick={() => setMenu(null)}
						onKeyDown={() => setMenu(null)}
					>
						{/* xterm opens inside the box's padding (#2031): its fit counts its parent's whole
						    height, padding and all, so in the padded box itself the last rows fell below it. */}
						<div ref={host} className="size-full" />
					</div>
				)}
				{t.state.phase === 'closed' && !never && (
					<p role="status" data-match="t7-sr" className="sr-only">
						{closedWords}
					</p>
				)}
				{menu && (
					<div
						role="menu"
						aria-label="Terminal"
						className="absolute z-10 grid min-w-36 rounded-lg bg-surface p-1 text-ui text-ink shadow-lg ring-1 ring-line"
						style={{ left: menu.x, top: menu.y }}
					>
						{(
							[
								['Copy', copy],
								[
									'Paste',
									() =>
										void navigator.clipboard
											?.readText()
											.then(paste)
											.catch(() => undefined),
								],
								['Select all', () => screen.current?.selectAll()],
							] as [string, () => void][]
						).map(([name, act]) => (
							<button
								key={name}
								type="button"
								role="menuitem"
								className="rounded-md px-2.5 py-1 text-left hover:bg-fill-2"
								onClick={() => {
									setMenu(null)
									act()
									screen.current?.focus()
								}}
							>
								{name}
							</button>
						))}
					</div>
				)}
				{t.stopped && (
					<div
						role="alertdialog"
						aria-label="Stopped before it ran"
						className="absolute inset-x-3 bottom-3 rounded-lg border border-err/60 bg-term px-3 py-2.5 font-sans text-term-ink text-ui shadow-lg"
					>
						<p>
							<b className="block font-semibold text-term-err">Stopped before it ran</b>
							{t.stopped.words}
						</p>
						{!t.stopped.canRun && t.stopped.why && <p className="mt-1 opacity-80">{t.stopped.why}</p>}
						<div className="mt-2 flex gap-2">
							{t.stopped.canRun && (
								<button
									type="button"
									className="h-7 rounded-md bg-term-ink px-2.5 font-semibold text-term"
									onClick={t.runAnyway}
								>
									Run it anyway
								</button>
							)}
							<button
								type="button"
								className="h-7 rounded-md bg-term-ink/10 px-2.5 text-term-ink"
								onClick={() => {
									t.leave()
									screen.current?.focus()
								}}
							>
								Leave it
							</button>
						</div>
					</div>
				)}
				{ask && (
					<div
						role="alertdialog"
						aria-label="Paste into the terminal"
						className="absolute inset-x-3 bottom-3 rounded-lg bg-surface px-3 py-2.5 text-ui text-ink shadow-lg ring-1 ring-line"
					>
						<p>{ask.words}</p>
						<div className="mt-2 flex gap-2">
							<Button
								size="sm"
								onClick={() => {
									screen.current?.paste(ask.text)
									setAsk(null)
									screen.current?.focus()
								}}
							>
								Paste
							</Button>
							<Button
								size="sm"
								variant="outline"
								onClick={() => {
									setAsk(null)
									screen.current?.focus()
								}}
							>
								Cancel
							</Button>
						</div>
					</div>
				)}
			</div>
		</section>
	)
}

/** Resolves once the font the terminal's box asks for has loaded, or could not; at once where the browser cannot say. */
export function fontReady(el: HTMLElement): Promise<void> {
	const fonts = typeof document !== 'undefined' ? document.fonts : undefined
	if (!fonts?.load) return Promise.resolve()
	const b = getComputedStyle(el)
	return fonts.load(`${b.fontSize} ${b.fontFamily}`).then(
		() => undefined,
		() => undefined,
	)
}
