import { describe, expect, it } from 'vitest'
import type { Project } from '@/api/apps'
import { isProduction } from '@/routes/apps/env-switch'
import { mainEnv } from '@/routes/apps/trouble'

// Production is the app's stored mark, never a copy's name (#1306).
describe('production', () => {
	it('is the marked copy whatever its name', () => {
		expect(isProduction({ production: true })).toBe(true)
		expect(isProduction({ production: false })).toBe(false)
		expect(isProduction({})).toBe(false)
		const p = {
			environments: [
				{ id: 'a', name: 'production', production: false, serverId: 's', serverName: 'x', services: [] },
				{ id: 'b', name: 'live', production: true, serverId: 's', serverName: 'x', services: [] },
			],
		} as unknown as Project
		expect(mainEnv(p)?.id).toBe('b')
	})
})
