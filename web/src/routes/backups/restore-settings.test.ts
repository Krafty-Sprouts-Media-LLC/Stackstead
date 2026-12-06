import { describe, expect, it } from 'vitest'
import { restoreSettingChange, restoreSettingName } from './restore-settings'

describe('a restore’s settings, said plainly (#1098)', () => {
	it('names memory and shows today’s value then the backup’s', () => {
		const c = { target: 'memoryBytes', change: 'changed' as const, before: '536870912', after: '402653184' }
		expect(restoreSettingName(c)).toBe('Memory')
		expect(restoreSettingChange(c)).toBe('512 MB → 384 MB')
	})
	it('says a setting the backup lacks is not set', () => {
		expect(restoreSettingChange({ target: 'port', change: 'deleted', before: '8080' })).toBe('8080 → not set')
	})
	it('words a database’s version and a switch', () => {
		expect(restoreSettingName({ target: 'database.version', change: 'changed' })).toBe('Version')
		expect(restoreSettingChange({ target: 'oneCopyAtATime', change: 'added', after: 'true' })).toBe(
			'not set → On',
		)
	})
})
