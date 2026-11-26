// An app's variables in one list, v6 (redesign/v6 apps.js tabVars): every
// variable of the environment, grouped as "Set by Stackstead", "Yours", "Keep
// their defaults" and "Empty". The live API knows whether a variable is set and
// which part it belongs to, not whether Stackstead made it, so for now every set
// variable is "Yours" and the Stackstead and defaults groups wait for that field.
import { useQuery } from '@tanstack/react-query'
import { Empty } from '@/components/empty'
import { Section } from '@/components/section'
import { envVarsQuery, type VarEntry } from '@/routes/services/queries'
import { useCurrentWorkspace } from '@/workspace'

const GROUPS: { key: 'stackstead' | 'you' | 'default' | 'empty'; title: string; hint: string }[] = [
	{
		key: 'stackstead',
		title: 'Set by Stackstead',
		hint: 'Made from its parts and its address. They follow by themselves.',
	},
	{ key: 'you', title: 'Yours', hint: '' },
	{ key: 'default', title: 'Keep their defaults', hint: 'From .env.example.' },
	{ key: 'empty', title: 'Empty', hint: 'Left empty on purpose; the app runs without them.' },
]

/** The group a variable is in, for what the API says about it now. */
export function groupOf(v: VarEntry): 'stackstead' | 'you' | 'default' | 'empty' {
	return v.set ? 'you' : 'empty'
}

/** The whole app's variables in one list, grouped. `partName` names the part a variable belongs to. */
export function AppVariables({
	envId,
	partName,
}: {
	envId: string
	partName: (serviceId: string) => string
}) {
	const w = useCurrentWorkspace()
	const q = useQuery(envVarsQuery(w.id, envId))
	const all = q.data ?? []
	if (q.isPending) return <p className="text-ink-2">Reading the variables…</p>
	if (q.isError) return <p className="text-ink-2">The variables could not be read. {q.error.message}</p>
	if (all.length === 0) return <Empty title="No variables yet." />
	return (
		<div className="grid gap-6">
			{GROUPS.map((g) => {
				const rows = all.filter((v) => groupOf(v) === g.key).sort((a, b) => a.name.localeCompare(b.name))
				if (rows.length === 0) return null
				return (
					<Section key={g.key} title={g.title} count={rows.length} hint={g.hint || undefined}>
						<ul className="divide-y divide-line">
							{rows.map((v) => (
								<li key={v.id} className="flex flex-wrap items-baseline justify-between gap-2 py-2.5">
									<span className="font-mono font-medium">{v.name}</span>
									<span className="text-note text-ink-3">
										{v.serviceId ? partName(v.serviceId) : 'Shared by the environment'}
										{v.secret ? ' · secret' : ''}
									</span>
									<span className="w-full font-mono text-ui text-ink-2 break-all">
										{v.secret ? '••••••••' : (v.value ?? '')}
									</span>
								</li>
							))}
						</ul>
					</Section>
				)
			})}
		</div>
	)
}
