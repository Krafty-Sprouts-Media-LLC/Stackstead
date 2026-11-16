import * as L from 'lucide-react'
import { describe, expect, it } from 'vitest'
import { iconFor } from './icons'

describe('iconFor', () => {
	it('takes the redesign Lucide names as well as v2 names', () => {
		expect(iconFor('triangle-alert')).toBe(L.TriangleAlert)
		expect(iconFor('chevrons-up-down')).toBe(L.ChevronsUpDown)
		expect(iconFor('ph-bell')).toBe(L.Bell)
		expect(iconFor('no-such-icon')).toBe(L.Box)
	})
})
