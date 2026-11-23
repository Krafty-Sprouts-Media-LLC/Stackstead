// Backups, v6 (first drawn in redesign/v3/backups.html and its sections):
// what is protected, the runs, the policies, where backups are kept, and the
// recovery key, as tabs under one header.
import { useQuery } from '@tanstack/react-query'
import type { ReactNode } from 'react'
import { coverageQuery, type ServiceCoverage } from '@/api/backups'
import { useCurrentWorkspace } from '@/workspace'
import { StateWord } from '../state'
import { Tabs } from '../tabs'
import { Coverage } from './Coverage'
import { Key } from './Key'
import { Policies } from './Policies'
import { Runs } from './Runs'
import { Storage } from './Storage'

/** A section of Backups. */
export type BackupsPart = 'coverage' | 'runs' | 'policies' | 'storage' | 'key'

/** Its sections, in order, with their names. */
export const BACKUPS_PARTS: [BackupsPart, string][] = [
	['coverage', 'Coverage'],
	['runs', 'Runs'],
	['policies', 'Policies'],
	['storage', 'Storage'],
	['key', 'Recovery key'],
]

/** The one sentence and the state at the top. */
function summary(list: ServiceCoverage[]): {
	sentence: string
	state?: { tone: 'err' | 'warn'; label: string }
} {
	const services = list.filter((c) => c.kind !== 'platform')
	if (services.length === 0) return { sentence: 'Nothing runs here yet, so there is nothing to back up.' }
	const covered = services.filter((c) => c.state === 'covered').length
	const bad = services.filter((c) => c.state === 'late' || c.state === 'failing').length
	const one = services.filter((c) => c.state === 'one-place').length
	const parts = [`${covered} of ${services.length} services are backed up in every storage.`]
	if (one) parts.push(`${one} ${one === 1 ? 'is' : 'are'} in one place only.`)
	if (bad) parts.push(`${bad} ${bad === 1 ? 'has' : 'have'} no fresh backup.`)
	const state = bad
		? { tone: 'err' as const, label: `${bad} need attention` }
		: one
			? { tone: 'warn' as const, label: `${one} in one place only` }
			: undefined
	return { sentence: parts.join(' '), state }
}

/** The Backups area, at one of its sections. */
export function BackupsPage({ section }: { section: BackupsPart }) {
	const w = useCurrentWorkspace()
	const coverage = useQuery(coverageQuery(w.id))
	const top = coverage.data
		? summary(coverage.data)
		: { sentence: coverage.isError ? 'Backups could not be read.' : 'Looking at the backups…' }
	const body: Record<BackupsPart, ReactNode> = {
		coverage: <Coverage />,
		runs: <Runs />,
		policies: <Policies />,
		storage: <Storage />,
		key: <Key />,
	}
	return (
		<div className="mx-auto max-w-270 py-3">
			<header>
				<div className="flex flex-wrap items-center gap-3">
					<h1 className="text-title font-semibold tracking-tight">Backups</h1>
					{top.state && <StateWord tone={top.state.tone}>{top.state.label}</StateWord>}
				</div>
				<p className="mt-1.5 text-ink-2">{top.sentence}</p>
			</header>
			<Tabs
				label="Backups sections"
				tabs={BACKUPS_PARTS.map(([id, name]) => [name, `/w/${w.id}/backups/${id}`, id === section])}
			/>
			<div className="mt-7">{body[section]}</div>
		</div>
	)
}
