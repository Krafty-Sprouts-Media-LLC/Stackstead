// A searchable list of the repositories GitHub shares (#421): type part of
// a name, without the owner, and the matches come first.
import { useMemo, useState } from 'react'
import type { Repository } from '@/api/apps'
import { Input } from '@/components/ui/input'
import { Icon } from '@/lib/icons'
import { cn } from '@/lib/utils'

/** The repositories matching q: by name first, then by owner/name. */
export function matchRepos(repos: Repository[], q: string): Repository[] {
	const s = q.trim().toLowerCase()
	if (!s) return repos
	const name = (r: Repository) => r.fullName.split('/').pop()?.toLowerCase() ?? ''
	const starts = repos.filter((r) => name(r).startsWith(s))
	const inName = repos.filter((r) => !name(r).startsWith(s) && name(r).includes(s))
	const inFull = repos.filter((r) => !name(r).includes(s) && r.fullName.toLowerCase().includes(s))
	return [...starts, ...inName, ...inFull]
}

/** The picker. value is "installationId:repoId". */
export function RepoPicker({
	repos,
	value,
	onChange,
	label = 'Repository',
}: {
	repos: Repository[]
	value?: string
	onChange: (r: Repository) => void
	label?: string
}) {
	const [q, setQ] = useState('')
	const shown = useMemo(() => matchRepos(repos, q).slice(0, 50), [repos, q])
	return (
		<div className="grid gap-2">
			<label htmlFor="repo-search" className="grid gap-1.5 text-ui font-medium">
				{label}
				<Input
					id="repo-search"
					value={q}
					onChange={(e) => setQ(e.target.value)}
					placeholder={`Type to search ${repos.length} repositories`}
					autoComplete="off"
				/>
			</label>
			<ul
				className="max-h-72 divide-y divide-line overflow-auto rounded-lg bg-surface ring-1 ring-line"
				aria-label="Repositories"
			>
				{shown.map((r) => {
					const id = `${r.installationId}:${r.repoId}`
					const [owner, name] = r.fullName.split('/')
					return (
						<li key={id}>
							<button
								type="button"
								aria-pressed={value === id}
								onClick={() => onChange(r)}
								className={cn(
									'flex w-full items-center gap-2.5 px-3 py-2 text-left text-ui hover:bg-sunken/60',
									value === id && 'bg-sunken',
								)}
							>
								<Icon name={r.private ? 'lock' : 'git-branch'} className="size-4 text-ink-3" />
								<span className="min-w-0 flex-1 truncate">
									<b className="font-medium">{name}</b>
									<span className="text-ink-3"> · {owner}</span>
								</span>
								<span className="text-note text-ink-3">{r.defaultBranch}</span>
							</button>
						</li>
					)
				})}
				{shown.length === 0 && <li className="px-3 py-3 text-ui text-ink-3">No repository matches “{q}”.</li>}
			</ul>
		</div>
	)
}
