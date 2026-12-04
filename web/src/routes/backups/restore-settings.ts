import type { Restore } from '@/api/backups'
import { mem } from '@/lib/format'
import { settingWord } from '@/routes/apps/changes'

type Change = NonNullable<Restore['settings']>[number]

/** A database's own settings, as its Settings tab words them. */
const DATABASE_WORDS: Record<string, string> = {
	version: 'Version',
	extensions: 'Extensions',
	statements: 'Where its time goes',
	archive: 'Going back to any second',
	allowDeveloperTunnel: 'Developers can connect from their computer',
}

/** "Memory" or "Version": the setting's name, as people read it. */
export function restoreSettingName(c: Change): string {
	if (c.target.startsWith('database.')) {
		const k = c.target.slice('database.'.length)
		return DATABASE_WORDS[k] ?? k
	}
	return settingWord(c.target)
}

/** A setting's value as people read it: "512 MB", "On", "3 copies". */
function value(key: string, v: string | undefined): string {
	if (v == null || v === '') return 'not set'
	if (key === 'memoryBytes' || key === 'shmBytes') return Number(v) > 0 ? mem(Number(v)) : 'no limit'
	if (key === 'cpu') return Number(v) > 0 ? `${v} CPU` : 'no limit'
	if (v === 'true') return 'On'
	if (v === 'false') return 'Off'
	if (key === 'health') {
		try {
			const h = JSON.parse(v) as { kind?: string; path?: string }
			return h.path ? `${h.kind} ${h.path}` : (h.kind ?? v)
		} catch {
			return v
		}
	}
	if (v.startsWith('[')) {
		try {
			const xs = JSON.parse(v) as unknown[]
			return xs.length === 0
				? 'none'
				: xs
						.map((x) =>
							typeof x === 'object' && x ? ((x as { name?: string }).name ?? JSON.stringify(x)) : String(x),
						)
						.join(', ')
		} catch {
			return v
		}
	}
	return v
}

/** "512 MB → 384 MB": today's value, then the backup's. */
export function restoreSettingChange(c: Change): string {
	const key = c.target.startsWith('database.') ? '' : c.target
	return `${value(key, c.change === 'added' ? undefined : c.before)} → ${value(key, c.change === 'deleted' ? undefined : c.after)}`
}
