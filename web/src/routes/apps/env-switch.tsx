// The copy menu beside an app's name, V7 (redesign/v7 views/envs7.js envSwitch,
// approved 2026-11-30, when the Environments tab left the tab row). It lists the
// copies (production with a globe, every other copy with a branch), each with the
// branch it follows and the version it runs; a copy that runs another version
// than production says so, with Promote; then the pull requests' previews
// (#1306), each with its pull request; and it ends with Add a copy. Drawn only
// when the app has more than one copy: with one, the app's ⋯ menu offers the copy.

import type { Environment } from '@/api/apps'
import { Glyph } from '@/components/glyph'
import {
	DropdownMenu,
	DropdownMenuContent,
	DropdownMenuGroup,
	DropdownMenuItem,
	DropdownMenuLabel,
	DropdownMenuSeparator,
	DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'

/**
 * True for the copy visitors see; it is the only one drawn with a globe. It is
 * the app's stored mark, never the copy's name (#1306).
 */
export const isProduction = (e: { production?: boolean }) => e.production === true

function EnvIcon({ e, className }: { e: Environment; className?: string }) {
	return <Glyph name={isProduction(e) ? 'globe' : 'branch'} size="sm" className={className} />
}

/** Each copy's live commit, by environment id: its newest deploy that went live with one. */
export function liveCommits(
	deps: { projectId: string; environmentId: string; status: string; commit: string }[],
	projectId: string,
): Record<string, string | undefined> {
	const out: Record<string, string | undefined> = {}
	// Deploys come newest first, so the first one seen for a copy is its live one.
	for (const d of deps)
		if (d.projectId === projectId && d.status === 'succeeded' && d.commit && !(d.environmentId in out))
			out[d.environmentId] = d.commit
	return out
}

/**
 * Whether a copy runs another version than production: both have a live commit,
 * and they differ. Production itself never differs.
 */
export function differsFromProduction(
	e: Environment,
	live: Record<string, string | undefined>,
	production?: Environment,
): boolean {
	if (isProduction(e) || !production) return false
	const mine = live[e.id]
	const theirs = live[production.id]
	return !!mine && !!theirs && mine !== theirs
}

/** The switch: a small button with the copy shown, opening the copies. */
export function EnvSwitch({
	envs,
	current,
	live,
	onPick,
	onAdd,
	appName,
}: {
	envs: Environment[]
	current: Environment
	/** Each copy's live commit, by environment id. */
	live: Record<string, string | undefined>
	onPick: (e: Environment) => void
	/** Opens Add a copy; absent for people who may not add one. */
	onAdd?: () => void
	appName: string
}) {
	const production = envs.find(isProduction)
	const copies = envs.filter((e) => e.pullRequest == null)
	const previews = envs.filter((e) => e.pullRequest != null)
	return (
		<DropdownMenu>
			<DropdownMenuTrigger
				aria-label={`Which copy: ${current.name}`}
				title={`Which copy of ${appName} these pages show`}
				className="inline-flex h-6.5 items-center gap-1.25 rounded-lg bg-sunken pr-1.75 pl-2.25 text-ui font-medium tracking-normal text-ink-2 hover:text-ink aria-expanded:text-ink aria-expanded:ring-1 aria-expanded:ring-line-strong"
			>
				<EnvIcon e={current} />
				{current.name}
				<Glyph name="down" className="size-3.5" aria-hidden="true" />
			</DropdownMenuTrigger>
			<DropdownMenuContent align="start" className="w-80">
				<DropdownMenuGroup>
					<DropdownMenuLabel>Copies</DropdownMenuLabel>
					{copies.map((e) => {
						const commit = live[e.id]
						const differs = differsFromProduction(e, live, production)
						return (
							<div key={e.id}>
								<DropdownMenuItem onClick={() => onPick(e)} className="items-start gap-2.5">
									<EnvIcon e={e} className="mt-0.5 size-4" />
									<span className="min-w-0 flex-1">
										<b className="font-medium">{e.name}</b>
										<span className="block text-note text-ink-3">
											{e.gitBranch ? `Follows ${e.gitBranch}` : 'Follows no branch'}
											{' · '}
											<span className="font-mono">{commit ? commit.slice(0, 7) : 'nothing live'}</span>
										</span>
									</span>
									{e.id === current.id && (
										<Glyph name="check" className="mt-0.5 size-4 text-brand" aria-hidden="true" />
									)}
								</DropdownMenuItem>
								{differs && (
									<div className="ml-8.5 flex items-center gap-2 pr-1.5 pb-1.5">
										<span className="flex-1 text-note text-ink-2">Differs from production</span>
										{/* Promoting a whole copy is not built yet; a part is promoted from its Deployments. */}
										<DropdownMenuItem
											disabled
											aria-label={`Promote ${e.name}: coming soon`}
											className="h-6 rounded-md px-2 text-note font-medium"
										>
											Promote
											<span className="text-tag text-ink-3">Coming soon</span>
										</DropdownMenuItem>
									</div>
								)}
							</div>
						)
					})}
				</DropdownMenuGroup>
				{previews.length > 0 && (
					<DropdownMenuGroup>
						<DropdownMenuSeparator />
						<DropdownMenuLabel>Previews</DropdownMenuLabel>
						{previews.map((e) => (
							<DropdownMenuItem key={e.id} onClick={() => onPick(e)} className="items-start gap-2.5">
								<Glyph name="branch" size="sm" className="mt-0.5 size-4" />
								<span className="min-w-0 flex-1">
									<b className="font-medium">{e.name}</b>
									<span className="block text-note text-ink-3">
										Pull request #{e.pullRequest}
										{' · '}
										<span className="font-mono">{live[e.id] ? live[e.id]?.slice(0, 7) : 'nothing live'}</span>
									</span>
								</span>
								{e.id === current.id && (
									<Glyph name="check" className="mt-0.5 size-4 text-brand" aria-hidden="true" />
								)}
							</DropdownMenuItem>
						))}
					</DropdownMenuGroup>
				)}
				{onAdd && (
					<>
						<DropdownMenuSeparator />
						<DropdownMenuItem onClick={onAdd}>
							<Glyph name="copy" aria-hidden="true" />
							Add a copy
						</DropdownMenuItem>
					</>
				)}
			</DropdownMenuContent>
		</DropdownMenu>
	)
}
