// The sections of the app, server or control server on screen, as its page lists them in its
// tabs, handed to the frame so its second column (redesign/v10 navigation.js resource82) lists
// the very same links: the same names, addresses, roles and marks, in one place. The page keeps
// its tabs until it is rebuilt to v10 (HANDOFF.md, steps 4 and 5); the frame only repeats them.
import { createContext, type ReactNode, useContext, useEffect, useMemo, useState } from 'react'
import type { GlyphName } from '@/components/glyph'

/** One section: its name, where it goes, whether it is the page shown, and what marks it. */
export interface FrameSection {
	id: string
	name: string
	href: string
	current: boolean
	icon: GlyphName
	/** A dot beside it: a deploy runs (run), or changes wait for a deploy (warn). */
	dot?: 'run' | 'warn'
	/** What the dot means, read out. */
	note?: string
	/** Listed under "Configuration" (redesign/v10 resource82: variables, addresses, settings). */
	setup?: boolean
}

/** What a page hands the frame: its sections, under the name its tabs carry. */
export interface FrameSections {
	label: string
	items: FrameSection[]
}

type Register = (s: FrameSections | null) => void

const SetCtx = createContext<Register | null>(null)
const GetCtx = createContext<FrameSections | null>(null)

/** Holds the sections the page on screen hands the frame. */
export function FrameSectionsProvider({ children }: { children: ReactNode }) {
	const [sections, setSections] = useState<FrameSections | null>(null)
	return (
		<SetCtx.Provider value={setSections}>
			<GetCtx.Provider value={sections}>
				<FrameSettingsProvider>{children}</FrameSettingsProvider>
			</GetCtx.Provider>
		</SetCtx.Provider>
	)
}

/** The sections the page on screen handed the frame, if any. */
export function useShownSections(): FrameSections | null {
	return useContext(GetCtx)
}

/** The icon each kind of section has in the column (redesign/v10 navigation.js tabIcons82). */
const ICONS: Record<string, GlyphName> = {
	overview: 'dashboard',
	deployments: 'rocket',
	alerts: 'bell',
	metrics: 'chart',
	logs: 'logs',
	terminal: 'terminal',
	files: 'files',
	database: 'database',
	variables: 'braces',
	domains: 'globe',
	environments: 'layers',
	way: 'list',
	settings: 'gear',
	activity: 'pulse',
}

/** A section's icon by its id, the overview's grid for one it does not know. */
export const sectionIcon = (id: string): GlyphName => ICONS[id] ?? 'right'

/**
 * Hands the page's sections to the frame while the page is shown, and takes them back when it
 * goes. Returns whether a frame lists them (false in a page drawn alone, as in a test).
 */
export function useFrameSections(sections: FrameSections): boolean {
	const set = useContext(SetCtx)
	// The sections are plain data: their text is the key, so a new render with the same
	// sections does not hand them over again.
	const key = JSON.stringify(sections)
	const stable = useMemo(() => JSON.parse(key) as FrameSections, [key])
	useEffect(() => {
		if (!set) return
		set(stable)
		return () => set(null)
	}, [set, stable])
	return set != null
}

// --- Settings (redesign/v10 preferences.js prefsMenu82) ---------------------------------------
// On a Settings page the column lists the settings groups instead of the page's sections, and, for
// an app, its parts. The page hands them over the same way.

/** One group of settings in the column. */
export interface SettingsGroupLink {
	id: string
	name: string
	href: string
	icon: GlyphName
	current: boolean
	/** Something in it differs from its default. */
	changed?: boolean
	danger?: boolean
}

/** One part of an app, with settings of its own. */
export interface SettingsPartLink {
	id: string
	name: string
	href: string
	icon: GlyphName
	tone: 'ok' | 'warn' | 'err' | 'run' | 'off'
	word: string
	current: boolean
}

/** What a Settings page hands the frame. */
export interface FrameSettings {
	/** Out of Settings: "Back to Telema". */
	back: { name: string; href: string }
	/** Over the groups: "App settings", or the part whose groups they are. */
	heading: string
	/** From a part's settings to the app's. */
	up?: { name: string; href: string }
	/** An app's settings, or one part's (#2196): whose the groups are, said over them in one box. */
	own?: { name: string; sub: string; app?: string; icon?: GlyphName }
	groups: SettingsGroupLink[]
	parts?: SettingsPartLink[]
}

interface SettingsHold {
	menu: FrameSettings | null
	setMenu: (m: FrameSettings | null) => void
	/** Counts the presses on the menu's links: each one ends a search (redesign/v10 ACT.prefLink82). */
	picks: number
	pick: () => void
}

const SettingsCtx = createContext<SettingsHold | null>(null)

/** Holds the settings groups the page on screen hands the frame. */
function FrameSettingsProvider({ children }: { children: ReactNode }) {
	const [menu, setMenu] = useState<FrameSettings | null>(null)
	const [picks, setPicks] = useState(0)
	const hold = useMemo(() => ({ menu, setMenu, picks, pick: () => setPicks((n) => n + 1) }), [menu, picks])
	return <SettingsCtx.Provider value={hold}>{children}</SettingsCtx.Provider>
}

/** The settings groups on screen, if the page is a Settings page, and what a press on one does. */
export function useShownSettings(): { menu: FrameSettings | null; pick: () => void } {
	const hold = useContext(SettingsCtx)
	return { menu: hold?.menu ?? null, pick: hold?.pick ?? (() => {}) }
}

/** Hands the page's settings groups to the frame while it is shown. `listed` is false in a page drawn alone. */
export function useFrameSettings(menu: FrameSettings): { listed: boolean; picks: number } {
	const hold = useContext(SettingsCtx)
	const set = hold?.setMenu
	const key = JSON.stringify(menu)
	const stable = useMemo(() => JSON.parse(key) as FrameSettings, [key])
	useEffect(() => {
		if (!set) return
		set(stable)
		return () => set(null)
	}, [set, stable])
	return { listed: hold != null, picks: hold?.picks ?? 0 }
}
