// Demo state (demo v2's B.state): the hash route, the current workspace and a
// mutable copy of its sample data, theme, guidance hints, chart range, staged
// setting changes, and the assistant dock. One context, read with useApp().
import { createContext, type ReactNode, useCallback, useContext, useEffect, useMemo, useState } from 'react'
import { toast } from 'sonner'
import { DATA, WORKSPACES } from './data/sample'
import type { Range } from './data/series'
import type { Project, Server, Service, WorkspaceData, WorkspaceMeta } from './data/types'

/** The current address: #/service/booking-api/settings?env=x -> page "service", parts [..], q {env}. */
export interface Route {
	parts: string[]
	page: string
	q: Record<string, string>
}

function parseRoute(): Route {
	const h = window.location.hash.replace(/^#\/?/, '')
	const [path, qs] = h.split('?')
	const parts = path.split('/').filter(Boolean)
	return { parts, page: parts[0] || 'home', q: Object.fromEntries(new URLSearchParams(qs || '')) }
}

/** A setting changed in the dashboard but not deployed yet (ZaneOps-style staged change). */
export interface Pending {
	svc: string
	field: string
	from: string
	to: string
}

/**
 * Called with the staged changes when they are deployed, so a page that keeps
 * its own settings (backup settings) can keep what went live. Most settings in
 * the demo go back to their sample value after a deploy; these do not.
 */
export const onApplied = new Set<(applied: Pending[], wsId: string, ws: WorkspaceData) => void>()

export interface ChatMessage {
	from: 'you' | 'assistant'
	text: string
}

interface AppState {
	route: Route
	go: (hash: string) => void
	wsId: string
	meta: WorkspaceMeta
	workspaces: WorkspaceMeta[]
	switchWs: (id: string) => void
	ws: WorkspaceData
	/** Change the current workspace's sample data (fix an issue, add a run...). */
	update: (fn: (w: WorkspaceData) => void) => void
	svc: (id: string) => Service | undefined
	server: (id: string) => Server | undefined
	project: (id: string) => Project | undefined
	dark: boolean
	toggleDark: () => void
	hints: boolean
	toggleHints: () => void
	range: Range
	setRange: (r: Range) => void
	pending: Pending[]
	stage: (p: Pending) => void
	discardPending: () => void
	applyPending: () => void
	dockOpen: boolean
	/** Opens the assistant dock, optionally asking a question straight away. */
	ask: (question?: string) => void
	closeDock: () => void
	chat: ChatMessage[]
	send: (text: string) => void
	paletteOpen: boolean
	setPaletteOpen: (open: boolean) => void
}

const Ctx = createContext<AppState | null>(null)

/** The demo state. */
export function useApp(): AppState {
	const s = useContext(Ctx)
	if (!s) throw new Error('useApp outside AppProvider')
	return s
}

/** A canned assistant answer: the demo has no model behind it. */
function answer(q: string, ws: WorkspaceData): string {
	const t = q.toLowerCase()
	if (t.includes('booking') || t.includes('slow'))
		return 'Booking API has been slow since 09:10: 95% of requests take up to 1.8 s instead of 0.4 s. Its CPU sits at the 1-core limit and memory at 91%. I prepared a change (2 cores, 1.5 GB, a second replica) that is waiting in Approvals. It restarts with no downtime and can be undone in one click.'
	if (t.includes('backup') || t.includes('upload'))
		return 'The uploads backup for Bakery Shop fails because the Backblaze bucket is full (100 of 100 GB). Pruning 2 snapshots past the retention policy frees 4.2 GB, then the backup can run. Use "Fix it" on the attention item and I will do exactly that and show each step.'
	if (t.includes('disk'))
		return 'edge-01 is 81% full and will be full in about 21 days at the current rate. Most of it is build cache and unused images. Cleaning them frees about 15.7 GB and touches nothing that is running. The clean-up is waiting for your approval.'
	return `Here is what I see across ${ws.services.length} services: ${ws.services.filter((s) => s.status === 'healthy').length} are healthy, ${ws.issues.length} things need attention and ${ws.approvals.length} proposed fixes wait for approval. Ask me about any of them, or about a specific app or server.`
}

export function AppProvider({ children }: { children: ReactNode }) {
	const [route, setRoute] = useState<Route>(parseRoute)
	const [wsId, setWsId] = useState('hp')
	const [data, setData] = useState<Record<string, WorkspaceData>>(() => structuredClone(DATA))
	const [dark, setDark] = useState(() => window.matchMedia('(prefers-color-scheme: dark)').matches)
	const [hints, setHints] = useState(true)
	const [range, setRange] = useState<Range>('24h')
	const [pending, setPending] = useState<Pending[]>([])
	const [dockOpen, setDockOpen] = useState(false)
	const [chat, setChat] = useState<ChatMessage[]>([])
	const [paletteOpen, setPaletteOpen] = useState(false)

	useEffect(() => {
		if (!window.location.hash) window.location.hash = '#/home'
		const on = () => {
			setRoute(parseRoute())
			window.scrollTo(0, 0)
		}
		window.addEventListener('hashchange', on)
		return () => window.removeEventListener('hashchange', on)
	}, [])
	useEffect(() => {
		document.documentElement.classList.toggle('dark', dark)
	}, [dark])

	const ws = data[wsId]
	const update = useCallback(
		(fn: (w: WorkspaceData) => void) =>
			setData((d) => {
				const copy = structuredClone(d)
				fn(copy[wsId])
				return copy
			}),
		[wsId],
	)

	const send = useCallback(
		(text: string) => {
			setChat((c) => [...c, { from: 'you', text }, { from: 'assistant', text: answer(text, ws) }])
		},
		[ws],
	)

	const value = useMemo<AppState>(
		() => ({
			route,
			go: (h) => {
				window.location.hash = h
			},
			wsId,
			meta: WORKSPACES[wsId],
			workspaces: Object.values(WORKSPACES),
			switchWs: (id) => {
				setWsId(id)
				setPending([])
				setChat([])
				window.location.hash = '#/home'
				toast(`Switched to ${WORKSPACES[id].name}. You only see this workspace's resources.`)
			},
			ws,
			update,
			svc: (id) => ws.services.find((s) => s.id === id),
			server: (id) => ws.servers.find((s) => s.id === id),
			project: (id) => ws.projects.find((p) => p.id === id),
			dark,
			toggleDark: () => setDark((d) => !d),
			hints,
			toggleHints: () => {
				setHints((h) => !h)
				toast(hints ? 'Guidance hints are off. Compact expert view.' : 'Guidance hints are on. Every screen explains itself.')
			},
			range,
			setRange,
			pending,
			stage: (p) =>
				setPending((list) => {
					const rest = list.filter((x) => !(x.svc === p.svc && x.field === p.field))
					const was = list.find((x) => x.svc === p.svc && x.field === p.field)
					const from = was ? was.from : p.from
					return from === p.to ? rest : [...rest, { ...p, from }]
				}),
			discardPending: () => {
				setPending([])
				toast('Discarded. Settings are back to what is running.')
			},
			applyPending: () => {
				const n = pending.length
				onApplied.forEach((f) => f(pending, wsId, ws))
				setPending([])
				update((w) => {
					w.activity.unshift({ t: 'now', day: 'Today', actor: 'user', who: 'Kingsley', what: `deployed ${n} setting change${n === 1 ? '' : 's'}`, target: pending[0]?.svc ?? '' })
				})
				toast.success('Changes are live. A snapshot was saved for rollback.')
			},
			dockOpen,
			ask: (q) => {
				setDockOpen(true)
				if (q) send(q)
			},
			closeDock: () => setDockOpen(false),
			chat,
			send,
			paletteOpen,
			setPaletteOpen,
		}),
		[route, wsId, ws, update, dark, hints, range, pending, dockOpen, chat, send, paletteOpen],
	)
	return <Ctx.Provider value={value}>{children}</Ctx.Provider>
}
