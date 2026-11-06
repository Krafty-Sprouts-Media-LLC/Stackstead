// Test setup: DOM matchers (toBeInTheDocument, ...), cleanup between tests,
// and stand-ins for browser APIs jsdom lacks: the router restores scroll
// (scrollTo) and the code field checks what is under the caret
// (elementFromPoint).
import '@testing-library/jest-dom/vitest'
import { cleanup } from '@testing-library/react'
import { afterEach, vi } from 'vitest'

window.scrollTo = () => {}
document.elementFromPoint = () => null

afterEach(() => {
	cleanup()
	vi.unstubAllGlobals()
})
