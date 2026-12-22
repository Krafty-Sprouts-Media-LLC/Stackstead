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
			<GetCtx.Provider value={sections}>{children}</GetCtx.Provider>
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
	metrics: 'chart',
	logs: 'logs',
	terminal: 'terminal',
	files: 'files',
	database: 'database',
	variables: 'braces',
	domains: 'globe',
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
