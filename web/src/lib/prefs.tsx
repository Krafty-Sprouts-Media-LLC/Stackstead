// Personal display preferences kept in this browser: whether guidance hints
// show. (Light or dark lives in theme.tsx.)
import { createContext, type ReactNode, useContext, useEffect, useState } from 'react'

const KEY = 'stackstead.hints'

type Prefs = { hints: boolean; setHints: (on: boolean) => void }

const PrefsContext = createContext<Prefs>({ hints: true, setHints: () => {} })

/** Holds the preferences and saves changes to localStorage. */
export function PrefsProvider({ children }: { children: ReactNode }) {
	const [hints, setHints] = useState(() => localStorage.getItem(KEY) !== 'off')
	useEffect(() => {
		localStorage.setItem(KEY, hints ? 'on' : 'off')
	}, [hints])
	return <PrefsContext value={{ hints, setHints }}>{children}</PrefsContext>
}

/** The current preferences. */
export function usePrefs(): Prefs {
	return useContext(PrefsContext)
}
