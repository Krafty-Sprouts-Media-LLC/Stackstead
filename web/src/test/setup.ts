// Test setup: DOM matchers (toBeInTheDocument, ...), cleanup between tests,
// and stand-ins for browser APIs jsdom lacks: the router restores scroll
// (scrollTo), the code field checks what is under the caret
// (elementFromPoint), and the sidebar asks whether this is a phone
// (matchMedia; answered "no").
import '@testing-library/jest-dom/vitest'
import { cleanup } from '@testing-library/react'
import { afterEach, vi } from 'vitest'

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
