// The protected parts a refused delete names, with the way to each Protect switch (#1425).
import { describe, expect, it } from 'vitest'
import type { Project } from '@/api/apps'
import { protectedParts } from '@/routes/apps/DeleteAppDialog'

const svc = (name: string) => ({ name }) as Project['environments'][number]['services'][number]
const env = (name: string, ...parts: string[]) =>
	({ id: name, name, services: parts.map(svc) }) as Project['environments'][number]
const app = (...environments: Project['environments']): Project =>
	({ id: 'p1', name: 'Shop', slug: 'shop', environments }) as Project

describe('protectedParts', () => {
	it('links the one part the server names to its Danger zone', () => {
		const p = app(env('production', 'db', 'web'))
		expect(
			protectedParts('w1', p, 'db is protected from deletion, so Shop is kept. Turn Protect off first.'),
		).toEqual([{ label: 'db', href: '/w1/apps/shop/settings?part=db&sec=danger' }])
	})

	it('names the copy when a part has the same name in several', () => {
		const p = app(env('production', 'db'), env('staging', 'db'))
		expect(
			protectedParts('w1', p, 'db (production), db (staging) are protected from deletion, so Shop is kept.'),
		).toEqual([
			{ label: 'db (production)', href: '/w1/apps/shop/settings?part=db&sec=danger&env=production' },
			{ label: 'db (staging)', href: '/w1/apps/shop/settings?part=db&sec=danger&env=staging' },
		])
	})

	it('finds nothing in another message or for a part the app does not have', () => {
		const p = app(env('production', 'db'))
		expect(protectedParts('w1', p, 'Something went wrong.')).toEqual([])
		expect(protectedParts('w1', p, 'cache is protected from deletion, so Shop is kept.')).toEqual([])
	})
})
