// The version a person reads: the tag, then the digest shortened like a commit.
import { describe, expect, it } from 'vitest'
import {
	deployVersion,
	isBuiltTag,
	isUpdatingWords,
	runningWords,
	shortTag,
	updateWords,
	versionLabel,
} from '@/lib/version'

const DIGEST = 'e831a13f71cc350cde748aa7a0e952744cf842bf0e08eba0a3c49fe61d2445e9'

const SHA = '4f1c2a9d0e8b7c6a5f4e3d2c1b0a99887766554'.padEnd(40, '0')

describe('a built part’s tag, <sha>@sha256:... (#1800)', () => {
	it('is its first 7 characters, never the digest', () => {
		expect(versionLabel(`${SHA}@sha256:${DIGEST}`)).toBe('4f1c2a9')
		expect(deployVersion({ tag: `${SHA}@sha256:${DIGEST}`, source: 'registry' })).toBe('4f1c2a9')
	})
	it('isBuiltTag tells a commit tag from any other', () => {
		expect(isBuiltTag(`${SHA}@sha256:${DIGEST}`)).toBe(true)
		expect(isBuiltTag(SHA)).toBe(true)
		expect(isBuiltTag('18-trixie')).toBe(false)
		expect(isBuiltTag(`${SHA}0`)).toBe(false)
	})
	it('shortTag shortens a bare sha too, and leaves other tags alone', () => {
		expect(shortTag(SHA)).toBe('4f1c2a9')
		expect(shortTag('18-trixie@sha256:abc')).toBe('18-trixie')
		expect(shortTag('latest')).toBe('latest')
	})
})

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

describe('updateWords (#1638)', () => {
	it('names an image update by its part and version, by state', () => {
		const label = 'Updated to Redis 8.12.2'
		expect(updateWords({ label, state: 'running' })).toBe('Updating Redis to 8.12.2')
		expect(updateWords({ label, status: 'succeeded' })).toBe('Updated Redis to 8.12.2')
		expect(updateWords({ label, status: 'failed' })).toBe('Update Redis to 8.12.2')
	})
	it('reads the label that names where it came from', () => {
		const label = 'Update redis 8.12.1 → 8.12.2'
		expect(updateWords({ label, state: 'running' })).toBe(label)
		expect(updateWords({ label, state: 'succeeded' })).toBe('Updated redis to 8.12.2')
	})
	it('leaves any other deploy alone', () => {
		expect(updateWords({ label: 'Rolled back to the last one', state: 'running' })).toBeNull()
		expect(updateWords({ label: '', state: 'running' })).toBeNull()
	})
	it('puts it in deployVersion and the top bar, never a commit or the app name', () => {
		const d = {
			tag: 'redis:8',
			source: 'git',
			commit: '388ac71f0aa1',
			label: 'Updated to Redis 8.12.2',
			status: 'running',
		}
		expect(deployVersion(d)).toBe('Updating Redis to 8.12.2')
		expect(runningWords({ projectName: 'wheelsinquirer', label: d.label })).toBe('Updating Redis')
		expect(runningWords({ projectName: 'wheelsinquirer', label: '' })).toBe('wheelsinquirer deploying')
	})
})

describe('isUpdatingWords (#1638)', () => {
	it('says what a running update does, in either label form', () => {
		expect(isUpdatingWords('Update PostgreSQL 18.1 → 18.2')).toBe('is updating PostgreSQL 18.1 → 18.2')
		expect(isUpdatingWords('Updated to Redis 8.12.2')).toBe('is updating Redis to 8.12.2')
	})
	it('leaves any other deploy alone', () => {
		expect(isUpdatingWords('Rolled back to the last one')).toBeNull()
		expect(isUpdatingWords(null)).toBeNull()
	})
})
