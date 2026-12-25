import { describe, expect, it } from 'vitest'
import { copyNamed, copyQuery, type Project } from '@/api/apps'
import { partHref } from '@/routes/apps/PartChoice'

// Copies come sorted by name, so `develop` is before production (#2219, #2223).
const app = {
	id: 'p1',
	slug: 'shop',
	environments: [
		{ id: 'd', name: 'develop', production: false, services: [{ id: 'dw', name: 'web' }] },
		{ id: 'p', name: 'production', production: true, services: [{ id: 'pw', name: 'web' }] },
	],
} as unknown as Project
const [develop, production] = app.environments

describe('the copy an address is about', () => {
	it('is the one named, else production', () => {
		expect(copyNamed(app, 'develop')).toBe(develop)
		expect(copyNamed(app, undefined)).toBe(production)
		expect(copyNamed(app, 'gone')).toBe(production)
	})
	it('is kept in a link, and left out for production', () => {
		expect(copyQuery(app, develop)).toBe('env=develop')
		expect(copyQuery(app, production)).toBe('')
		expect(copyQuery(app, undefined)).toBe('')
	})
	it("is in a part's link, found by the part", () => {
		expect(partHref([app], 'w1', 'dw', 'logs')).toBe('/w1/apps/shop/logs?part=web&env=develop')
		expect(partHref([app], 'w1', 'pw', 'logs')).toBe('/w1/apps/shop/logs?part=web')
	})
})
