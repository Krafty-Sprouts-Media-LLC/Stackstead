// The version a person reads: the tag, then the digest shortened like a commit.
import { describe, expect, it } from 'vitest'
import { deployVersion, versionLabel } from '@/lib/version'

const DIGEST = 'e831a13f71cc350cde748aa7a0e952744cf842bf0e08eba0a3c49fe61d2445e9'

describe('versionLabel', () => {
	it('shows the tag then the short digest, not the full digest', () => {
		expect(versionLabel(`latest@sha256:${DIGEST}`)).toBe('latest · e831a13')
	})
	it('shows the short digest of a pinned part too', () => {
		expect(versionLabel(`8@sha256:56a1737794e36c3ebe8a4544a8ab421af3ab1a6488fb2238aec228c404933fed`)).toBe(
			'8 · 56a1737',
		)
	})
	it('shows a plain tag as it is', () => {
		expect(versionLabel('v1.5.1')).toBe('v1.5.1')
	})
	it('shows a Git deploy by its short commit', () => {
		expect(versionLabel('latest', '4f2a9c81d0aa')).toBe('4f2a9c8')
	})
	it('shows only the digest when the tag has no name', () => {
		expect(versionLabel(`@sha256:${DIGEST}`)).toBe('e831a13')
	})
})

describe('deployVersion', () => {
	it('shows the commit of a Git deploy', () => {
		expect(deployVersion({ tag: `latest@sha256:${DIGEST}`, source: 'git', commit: '4f2a9c81d0aa' })).toBe(
			'4f2a9c8',
		)
	})
	it('shows the tag and digest of an image deploy, even with a commit left on it', () => {
		expect(deployVersion({ tag: `latest@sha256:${DIGEST}`, source: 'image', commit: '4f2a9c81d0aa' })).toBe(
			'latest · e831a13',
		)
	})
})
