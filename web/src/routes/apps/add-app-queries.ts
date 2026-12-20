// Add an app (docs/superpowers/specs/2026-11-21-add-an-app-design.md): what
// Stackstead proposes from a repository, and the servers it fits on.
import { queryOptions } from '@tanstack/react-query'
import { api } from '@/api/client'
import type { AppSourceProposal } from '@/api/types'

/** A part of the app (internal/apps Part). */
export type Part = {
	name: string
	kind: 'build' | 'image' | 'database' | 'left-out'
	what: string
	builder?: string
	dockerfile?: string
	context?: string
	/** The Dockerfile stage it builds (Compose build target); none builds the last (#1296). */
	target?: string
	image?: string
	tag?: string
	engine?: string
	version?: string
	command?: string[]
	port?: number
	memoryMb: number
	/** Its shared memory (/dev/shm) in MB, which counts inside memoryMb, and the variable that sets it (#1719). */
	shmMb?: number
	shmVar?: string
	public: boolean
	dependsOn?: string[]
	/** What a left-out proxy did, and where each thing goes now. */
	did?: string[]
	/** A service only in a Compose profile: offered left out, to keep (#1278). */
	profiles?: string[]
	/** What it is made as, and said as, when kept. */
	keepAs?: Part['kind']
	keepWhat?: string
	/** The services it needs to run, kept with it. */
	needs?: string[]
	/** What Stackstead measured for this kind of part, in MB; none when never measured (#1619). */
	estimateMb?: number
	/** For a part with an engine: what it books as a Stackstead database, and as a plain part (by its image alone), so the figure follows the switch (#1733). */
	estimateDatabaseMb?: number
	estimatePlainMb?: number
	/** The estimate is what the owner's own parts of this kind use (#2034). */
	estimateYours?: boolean
	/** How many copies of it book memory once made: 1 for a scheduled part, which needs its memory whenever it runs (#1724). */
	copies?: number
}

/** A variable and who fills it (internal/apps Var). */
export type Var = {
	name: string
	part?: string
	state: 'need' | 'set' | 'default' | 'empty' | 'out'
	note: string
	/** The Compose file calls it required: it cannot be left empty (#895). */
	required?: boolean
	/** The file's own message for a required variable. */
	reason?: string
	/** Parts in a profile that call it required: required once one is kept. */
	requiredFor?: string[]
}

/** What Stackstead would make from the chosen source (internal/apps Proposal). */
export type Proposal = AppSourceProposal & {
	repo?: {
		installationId: number
		repoId: number
		fullName: string
		defaultBranch: string
		composeFile?: string
	}
	/** The Compose file read, and every one the repository has, to read another (#1127). */
	composeFile?: string
	composeFiles?: string[]
	/** Variables every app part sets the same, offered as one value (#1088). */
	shared?: { name: string; parts: string[] }[]
	name: string
	found: string[]
	parts: Part[]
	variables: Var[]
	notes?: { level: string; text: string }[]
	/** Problems met while reading, each shown amber with its whole text (#894). */
	warnings?: string[]
	/** What only the app can change to run the Stackstead way. */
	todo?: string[]
	/** The release step proposed (#1195): the Compose file's own, or one suggested from its migrations; empty for none. */
	releaseStep?: string[]
	/** Where the proposed release step came from. */
	releaseWhy?: string
	/** The part whose image the release step runs in: the one whose folder proposed it (#1267). */
	releaseIn?: string
}

/** Whether the app fits on a server (internal/apps ServerFit). */
export type ServerFit = {
	id: string
	name: string
	spec: string
	freeMb: number
	needMb: number
	fits: boolean
	why: string
	/** The server's helper has reported lately; an app is never put on one that has not, by itself (#1617). */
	online?: boolean
	/** Builds are turned off on this server, so an app built from its repository cannot go there (#780). */
	buildsOff?: boolean
	/** What follows the part's name in its Stackstead address on this server (#1005). */
	addressDomain?: string
	/** The server's memory, 0 while it has not said; and what it keeps free for the system, the helper and builds (#1619). */
	totalMb?: number
	marginMb?: number
	/** What its parts book now. */
	bookedMb?: number
	/** The new app's memory ceilings together. */
	ceilingMb?: number
}

/** Reads a list the control server sent as null as an empty one (#897). */
export function withLists(p: Proposal): Proposal {
	return {
		...p,
		found: p.found ?? [],
		parts: p.parts ?? [],
		variables: p.variables ?? [],
		notes: p.notes ?? [],
		warnings: p.warnings ?? [],
		todo: p.todo ?? [],
		releaseStep: p.releaseStep ?? [],
	}
}

/** GET /workspaces/{ws}/apps/proposal */
export const proposalQuery = (ws: string, installationId: number, repoId: number, composeFile = '') =>
	queryOptions({
		queryKey: ['apps', ws, 'proposal', installationId, repoId, composeFile],
		queryFn: async () => {
			const r = await api<{ proposal: Proposal; servers: ServerFit[]; takenNames?: string[] }>(
				`/api/v1/workspaces/${ws}/apps/proposal?installationId=${installationId}&repoId=${repoId}${composeFile ? `&composeFile=${encodeURIComponent(composeFile)}` : ''}`,
			)
			return {
				...r,
				proposal: withLists(r.proposal),
				servers: r.servers ?? [],
				takenNames: r.takenNames ?? [],
			}
		},
		// Read once per visit: coming back to the tab must not read the
		// repository again, or a failed read would take the page away (#804).
		staleTime: Number.POSITIVE_INFINITY,
		refetchOnWindowFocus: false,
		retry: false,
	})

/** Memory as people say it: "256 MB", "1.9 GB". */
export function size(mb: number): string {
	if (mb < 1024) return `${mb} MB`
	const g = mb / 1024
	return Number.isInteger(g) ? `${g} GB` : `${g.toFixed(1)} GB`
}

/** Why a new part books what it does (internal/booking Book, #1619). */
export type BookWhy = 'yours' | 'kind' | 'half' | 'no-ceiling'

/**
 * What one copy of a new part books of its server's memory: booking.Book with
 * no history. Its kind's measured figure, else half its ceiling (at least
 * 128 MB), never more than its ceiling; 256 MB with no ceiling.
 */
export function bookMb(
	p: Pick<Part, 'memoryMb' | 'estimateMb'> &
		Partial<
			Pick<Part, 'kind' | 'keepAs' | 'engine' | 'estimateDatabaseMb' | 'estimatePlainMb' | 'estimateYours'>
		>,
): { mb: number; why: BookWhy } {
	const c = p.memoryMb
	const cap = (mb: number) => (c > 0 ? Math.min(mb, c) : mb)
	// A part left out says what it books once kept, as what it is kept as.
	const made = p.kind === 'left-out' ? p.keepAs : p.kind
	const estimate =
		p.engine && made ? (made === 'database' ? p.estimateDatabaseMb : p.estimatePlainMb) : p.estimateMb
	if (estimate) return { mb: cap(estimate), why: p.estimateYours ? 'yours' : 'kind' }
	if (c > 0) return { mb: cap(Math.max(Math.floor(c / 2), 128)), why: 'half' }
	return { mb: 256, why: 'no-ceiling' }
}

const kept = (parts: Part[]) => parts.filter((p) => p.kind !== 'left-out')

/** What the kept parts book together: each copy's booking (#1619). */
export function needMb(parts: Part[]): number {
	return kept(parts).reduce((a, p) => a + (p.copies ?? 1) * bookMb(p).mb, 0)
}

/** The kept parts' memory ceilings together, for each copy. */
export function ceilingMb(parts: Part[]): number {
	return kept(parts).reduce((a, p) => a + Math.max(p.copies ?? 1, 1) * p.memoryMb, 0)
}

/** The kept part with the largest ceiling: it must fit in a server's memory less its margin. */
export function largestCeiling(parts: Part[]): Part | undefined {
	return kept(parts).reduce<Part | undefined>((a, p) => (!a || p.memoryMb > a.memoryMb ? p : a), undefined)
}

/** Whether a server can give a ceiling of mb at all: its memory less its margin. Unknown memory gives none. */
export function canGive(s: ServerFit, mb: number): boolean {
	if (s.totalMb === undefined) return true // an older control server: what it sent decides
	return s.totalMb > 0 && mb <= s.totalMb - (s.marginMb ?? 0)
}
