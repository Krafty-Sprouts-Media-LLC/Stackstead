// An app's Terminal tab (Phase 9, redesign/compare-phase9-terminal-v1.html,
// right side): the part switch (running parts only, kept in the address as
// ?part=), the sentence of where it opens and what is kept, and the terminal
// in the part's first running copy. A database part opens its client (psql
// or redis-cli); its data is on a volume, so the sentence about files lost at
// the next deploy is left out.
import { useNavigate } from '@tanstack/react-router'
import type { Environment, Project } from '@/api/apps'
import { Empty } from '@/components/empty'
import { Seg } from '@/components/seg'
import { TerminalBox } from '@/components/terminal/Terminal'
import type { Opened } from '@/components/terminal/useTerminal'
import { useCurrentWorkspace } from '@/workspace'

/** The tab for env of app p; part is the name in the address. */
export function TerminalTab({
	p,
	env,
	part,
	href,
}: {
	p: Project
	env: Environment | undefined
	part?: string
	/** The tab's address, without ?part=. */
	href: string
}) {
	const w = useCurrentWorkspace()
	const navigate = useNavigate()
	const running = (env?.services ?? []).filter((s) => s.status === 'running')
	if (!env || running.length === 0)
		return (
			<Empty title="Nothing is running" text="Nothing is running, so there is nothing to open a shell in." />
		)
	const chosen = running.find((s) => s.name === part || s.id === part) ?? running[0]
	const database = chosen.kind === 'database'
	const go = (name: string) => {
		const u = new URL(href, 'http://x')
		u.searchParams.set('part', name)
		navigate({ href: `${u.pathname}${u.search}` })
	}
	const query = new URLSearchParams({ app: p.id, env: env.id, part: chosen.name }).toString()
	const intro = (o: Opened) => {
		const copy = o.of && o.of > 1 ? ` (copy ${o.copy ?? 1} of ${o.of})` : ''
		if (database)
			return `${/redis/i.test(chosen.image) ? 'redis-cli' : 'psql'} inside ${chosen.name}${copy}, as ${o.as ?? 'its user'}.`
		return `A shell inside ${chosen.name}${copy}, as ${o.as ?? 'root'}.`
	}
	return (
		<div className="grid grid-cols-1 gap-3">
			<div className="flex flex-wrap items-center justify-between gap-3">
				{running.length > 1 ? (
					<Seg
						label="Part"
						small
						value={chosen.name}
						options={running.map((s) => [s.name, s.name] as [string, string])}
						onChange={go}
					/>
				) : (
					<span className="text-ui font-medium">{chosen.name}</span>
				)}
				<span className="text-note text-ink-3">
					Opens inside the running part, on {env.serverName}. Everything typed is in Activity.
					{!database && ' Files changed here go at the next deploy.'}
				</span>
			</div>
			<TerminalBox key={query} ws={w.id} query={query} intro={intro} label={`Terminal in ${chosen.name}`} />
		</div>
	)
}
