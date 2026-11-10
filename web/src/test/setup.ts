// Test setup: DOM matchers (toBeInTheDocument, ...), cleanup between tests,
// and stand-ins for browser APIs jsdom lacks: the router restores scroll
// (scrollTo), the code field checks what is under the caret
// (elementFromPoint), and the sidebar asks whether this is a phone
// (matchMedia; answered "no"). Queries that wait (findBy...) wait up to
// 5 seconds: the first render of the app in a file is slow on a busy
// machine, and the 1 second default failed such runs (#169).
import '@testing-library/jest-dom/vitest'
import { cleanup, configure } from '@testing-library/react'
import { afterEach, vi } from 'vitest'

configure({ asyncUtilTimeout: 5000 })

window.scrollTo = () => {}
document.elementFromPoint = () => null
window.matchMedia = (query: string) =>
	({
		matches: false,
		media: query,
		onchange: null,
		addEventListener: () => {},
		removeEventListener: () => {},
		addListener: () => {},
		removeListener: () => {},
		dispatchEvent: () => false,
	}) as MediaQueryList

afterEach(() => {
	cleanup()
	vi.unstubAllGlobals()
})
