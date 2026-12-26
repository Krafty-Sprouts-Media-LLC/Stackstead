// Which databases the app's Database page opens, and what their engines are called (#2467).
import type { MapPart } from '@/api/app-map'
import { mysqlLike } from '@/routes/apps/part/database/queries'

/**
 * What the Database page has for a part: PostgreSQL's (pg) and ClickHouse's (ch) tables and questions
 * for developers and above, MariaDB's and MySQL's changes (my) for owners; null for anything else.
 */
export function canLookInside(p: MapPart, developer: boolean, owner: boolean): 'pg' | 'ch' | 'my' | null {
	if (p.kind !== 'database' || p.role !== 'database') return null
	if (mysqlLike(p.engine)) return owner ? 'my' : null
	if (!developer) return null
	return p.engine === 'clickhouse' ? 'ch' : 'pg'
}

const NAMES: Record<string, string> = { mariadb: 'MariaDB', mysql: 'MySQL', clickhouse: 'ClickHouse' }

/** A database's engine in words; PostgreSQL is the one a part does not always name. */
export const engineName = (engine?: string) => NAMES[engine ?? ''] ?? 'PostgreSQL'
