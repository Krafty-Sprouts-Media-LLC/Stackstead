// Backups (redesign/v3/backups.html and its sections): what is protected,
// the runs, the policies, where backups are kept, and the recovery key.
// Only what Phase 4 built is shown: restore tests (#248), changing the key
// (#251) and the rest of the drawings join with their own work.
import { useQuery } from '@tanstack/react-query'
import type { ReactNode } from 'react'
import { coverageQuery, type ServiceCoverage } from '@/api/backups'
import { PageTitle, type Tone } from '@/components/kit'
import { useCurrentWorkspace } from '@/workspace'
import { CoverageSection } from './CoverageSection'
import { KeySection } from './KeySection'
import { PoliciesSection } from './PoliciesSection'
import { RunsSection } from './RunsSection'
import { StorageSection } from './StorageSection'

/** A section of Backups. */
export type BackupsPart = 'coverage' | 'runs' | 'policies' | 'storage' | 'key'

/** How a coverage state looks. */
export const STATE_TONE: Record<ServiceCoverage['state'], Tone> = {
	covered: 'ok',
	'one-place': 'warn',
	late: 'err',
	failing: 'err',
	none: 'idle',
}

/** The one sentence and the state at the top of every section. */
function summary(list: ServiceCoverage[]): { sentence: string; state?: { tone: Tone; label: string } } {
	const services = list.filter((c) => c.kind !== 'platform')
	if (services.length === 0) return { sentence: 'Nothing runs here yet, so there is nothing to back up.' }
	const covered = services.filter((c) => c.state === 'covered').length
	const bad = services.filter((c) => c.state === 'late' || c.state === 'failing').length
	const one = services.filter((c) => c.state === 'one-place').length
	const parts = [`${covered} of ${services.length} services are backed up in every storage.`]
	if (one) parts.push(`${one} ${one === 1 ? 'is' : 'are'} in one place only.`)
	if (bad) parts.push(`${bad} ${bad === 1 ? 'has' : 'have'} no fresh backup.`)
	const state = bad
		? { tone: 'err' as Tone, label: `${bad} need attention` }
		: one
			? { tone: 'warn' as Tone, label: `${one} in one place only` }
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
		coverage: <CoverageSection />,
		runs: <RunsSection />,
		policies: <PoliciesSection />,
		storage: <StorageSection />,
		key: <KeySection />,
	}
	return (
		<>
			<PageTitle kind="shield-check" title="Backups" state={top.state} sentence={top.sentence} />
			{body[section]}
		</>
	)
}
