// An open tab after an update (#2510). A tab keeps the dashboard it was loaded with, which may read
// the new control server's answers wrongly. When the version that runs changes under it, or a file
// of the old dashboard is gone, the page loads again: at once when nothing is being typed, written
// or run on it, else a line says so and leaves the moment to the person.
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useRef, useState } from 'react'
import { controlInfoQuery } from '@/api/updates'
import { Glyph } from '@/components/glyph'
import { Button } from '@/components/ui/button'
import { reloadPage } from '@/lib/reload'

/** How often an open tab asks which version runs. */
const EVERY = 60_000
/** A page that reloaded for a missing file does not do it again within this. */
const AGAIN = 5 * 60_000
const KEY = 'stackstead.reloaded'

/** Whether this tab reloaded for a missing file just now; notes this time when not. */
function justReloaded(): boolean {
	try {
		if (Date.now() - Number(sessionStorage.getItem(KEY) ?? 0) < AGAIN) return true
		sessionStorage.setItem(KEY, String(Date.now()))
		return false
	} catch {
		return true // nothing can be kept: never risk a page that reloads for ever
	}
}

/** What a reload would lose, besides what was typed: an open panel or dialog, or a terminal. */
const OPEN = '[role="dialog"], [role="alertdialog"], .xterm'

export function NewVersion({ path }: { path: string }) {
	const qc = useQueryClient()
	const info = useQuery({ ...controlInfoQuery, refetchInterval: EVERY })
	const running = info.data?.running
	const loadedWith = useRef<string | undefined>(undefined)
	const typedOn = useRef<string | undefined>(undefined)
	const [behind, setBehind] = useState(false)
	const [stuck, setStuck] = useState(false)

	// Typing counts until the person goes to another page.
	useEffect(() => {
		const onInput = () => {
			typedOn.current = path
		}
		document.addEventListener('input', onInput, true)
		return () => document.removeEventListener('input', onInput, true)
	}, [path])

	useEffect(() => {
		if (!running) return
		if (loadedWith.current === undefined) loadedWith.current = running
		else if (running !== loadedWith.current) setBehind(true)
	}, [running])

	useEffect(() => {
		const onMissing = () => {
			setStuck(justReloaded())
			setBehind(true)
		}
		window.addEventListener('vite:preloadError', onMissing)
		return () => window.removeEventListener('vite:preloadError', onMissing)
	}, [])

	useEffect(() => {
		if (!behind || stuck) return
		if (typedOn.current === path || document.querySelector(OPEN) || qc.isMutating() > 0) return
		reloadPage()
	}, [behind, stuck, path, qc])

	if (!behind) return null
	return (
		<div
			role="status"
			className="flex shrink-0 flex-wrap items-center gap-2.5 border-b border-line bg-brand-soft px-gutter py-2 text-note text-ink"
		>
			<Glyph name="refresh" size="sm" className="text-brand" />
			<span>A new version of Stackstead is running. Reload to use it.</span>
			<Button size="sm" variant="outline" onClick={reloadPage}>
				Reload
			</Button>
		</div>
	)
}
