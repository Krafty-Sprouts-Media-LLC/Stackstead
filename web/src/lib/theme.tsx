// Light or dark. Follows the system until the person picks one; the pick is
// kept in this browser. The class is set before the first render (applyTheme
// in main.tsx), so the page never flashes the wrong colours, and no inline
// script is needed (a strict Content-Security-Policy stays possible).
import { createContext, type ReactNode, useContext, useEffect, useState } from 'react'

/** What the person chose. */
export type Theme = 'light' | 'dark' | 'system'

const KEY = 'stackstead.theme'
const media = () => window.matchMedia('(prefers-color-scheme: dark)')

/** The saved choice, or system. */
export function savedTheme(): Theme {
	const t = localStorage.getItem(KEY)
	return t === 'light' || t === 'dark' ? t : 'system'
}

/** Puts the .dark class on <html> for a choice, and returns what it resolved to. */
export function applyTheme(theme: Theme): 'light' | 'dark' {
	const resolved = theme === 'system' ? (media().matches ? 'dark' : 'light') : theme
	document.documentElement.classList.toggle('dark', resolved === 'dark')
	document.documentElement.style.colorScheme = resolved
	return resolved
}

type ThemeState = { theme: Theme; resolvedTheme: 'light' | 'dark'; setTheme: (t: Theme) => void }

const ThemeContext = createContext<ThemeState>({
	theme: 'system',
	resolvedTheme: 'light',
	setTheme: () => {},
})

/** Holds the choice, applies it, and follows system changes while on system. */
export function ThemeProvider({ children }: { children: ReactNode }) {
	const [theme, setThemeState] = useState<Theme>(savedTheme)
	const [resolvedTheme, setResolved] = useState(() => applyTheme(theme))

	useEffect(() => {
		setResolved(applyTheme(theme))
		if (theme !== 'system') return
		const m = media()
		const onChange = () => setResolved(applyTheme('system'))
		m.addEventListener('change', onChange)
		return () => m.removeEventListener('change', onChange)
	}, [theme])

	const setTheme = (t: Theme) => {
		if (t === 'system') localStorage.removeItem(KEY)
		else localStorage.setItem(KEY, t)
		setThemeState(t)
	}
	return <ThemeContext value={{ theme, resolvedTheme, setTheme }}>{children}</ThemeContext>
}

/** The current theme. Same shape as next-themes' useTheme, which shadcn's sonner expects. */
export function useTheme(): ThemeState {
	return useContext(ThemeContext)
}
