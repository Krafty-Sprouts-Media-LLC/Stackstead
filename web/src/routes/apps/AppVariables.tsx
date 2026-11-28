// An app's variables in one list, as v6 draws it (redesign/v6 apps.js
// tabVars): a line saying how many and how they are kept, then the groups
// "Set by Stackstead" (what each part is given automatically, read from its
// own list, where the server marks them), "Yours" and "Empty". Each variable
// is one line: its name and where it comes from, its value (a secret stays
// dots), and a lock on what Stackstead keeps itself.
import { useQueries, useQuery } from '@tanstack/react-query'
import { LockIcon } from 'lucide-react'
import type { ReactNode } from 'react'
import { Empty } from '@/components/empty'
import { Section } from '@/components/section'
import { envVarsQuery, type ResolvedVar, serviceVarsQuery, type VarEntry } from '@/routes/services/queries'
import { useCurrentWorkspace } from '@/workspace'

/** The group a variable of the environment is in. */
export function groupOf(v: VarEntry): 'you' | 'empty' {
	return v.set ? 'you' : 'empty'
}

/** One variable, v6's way: name and source on the left, the value, then its mark. */
function Row({
	name,
	from,
	value,
	secret,
	mark,
}: {
	name: string
	from: string
	value?: string
	secret?: boolean
	mark?: ReactNode
}) {
	return (
		<li className="grid gap-x-4 gap-y-0.5 py-3 md:flex md:items-center">
			<div className="min-w-0 md:w-57.5 md:shrink-0">
				<p className="font-mono text-ui font-medium break-all">{name}</p>
				<p className="text-note text-ink-3">{from}</p>
			</div>
			<p className="min-w-0 font-mono text-ui break-all md:flex-1">{secret ? '••••••••••••' : value || ''}</p>
			{mark && <span className="text-ink-3 md:shrink-0">{mark}</span>}
		</li>
	)
}

/** The whole app's variables in one list, grouped. `parts` are its parts, to read what Stackstead gives each. */
export function AppVariables({
	envId,
	partName,
	parts = [],
}: {
	envId: string
	partName: (serviceId: string) => string
	/** The app's parts in this environment, by id, to list what Stackstead sets on each. */
	parts?: { id: string; name: string }[]
}) {
	const w = useCurrentWorkspace()
	const q = useQuery(envVarsQuery(w.id, envId))
	const per = useQueries({ queries: parts.map((p) => serviceVarsQuery(w.id, p.id)) })
	if (q.isPending) return <p className="text-ink-3">Reading the variables…</p>
	if (q.isError) return <p className="text-ink-3">The variables could not be read. {q.error.message}</p>
	const all = q.data ?? []
	// What Stackstead sets, once per name, with the parts that get it.
	const auto = new Map<string, { v: ResolvedVar; parts: string[] }>()
	per.forEach((r, i) => {
		for (const v of r.data ?? []) {
			if (v.source !== 'automatic') continue
			const had = auto.get(v.name)
			if (had) had.parts.push(parts[i].name)
			else auto.set(v.name, { v, parts: [parts[i].name] })
		}
	})
	const yours = all
		.filter((v) => groupOf(v) === 'you' && v.serviceId != null)
		.sort((a, b) => a.name.localeCompare(b.name))
	const empty = all.filter((v) => groupOf(v) === 'empty').sort((a, b) => a.name.localeCompare(b.name))
	const total = auto.size + yours.length + empty.length
	if (total === 0) return <Empty title="No variables yet." />
	const where = (v: VarEntry) => (v.serviceId ? partName(v.serviceId) : 'Every part')
	return (
		<div className="grid gap-11">
			<p className="max-w-155 text-ink-3">
				{total} {total === 1 ? 'variable' : 'variables'}, given to its parts. Secrets are sealed, and never
				shown to the assistant. A change waits for the next deploy.
			</p>
			{auto.size > 0 && (
				<Section
					title="Set by Stackstead"
					count={auto.size}
					hint="Made from its parts and its address. They follow by themselves."
				>
					<ul className="divide-y divide-line">
						{[...auto.entries()]
							.sort(([a], [b]) => a.localeCompare(b))
							.map(([name, { v, parts: on }]) => (
								<Row
									key={name}
									name={name}
									from={on.length === parts.length && parts.length > 1 ? 'Every part' : on.join(', ')}
									value={v.value}
									secret={v.secret}
									mark={<LockIcon className="size-4" aria-label="Kept by Stackstead" />}
								/>
							))}
					</ul>
				</Section>
			)}
			{yours.length > 0 && (
				<Section title="Yours" count={yours.length}>
					<ul className="divide-y divide-line">
						{yours.map((v) => (
							<Row key={v.id} name={v.name} from={where(v)} value={v.value} secret={v.secret} />
						))}
					</ul>
				</Section>
			)}
			{empty.length > 0 && (
				<Section title="Empty" count={empty.length} hint="Left empty on purpose; the app runs without them.">
					<ul className="divide-y divide-line">
						{empty.map((v) => (
							<Row key={v.id} name={v.name} from={where(v)} />
						))}
					</ul>
				</Section>
			)}
		</div>
	)
}
