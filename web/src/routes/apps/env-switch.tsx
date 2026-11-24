// Which environment an app's page shows, in the title beside the app's name
// (redesign/v6 environments.js envSwitch). Production shows a globe, every
// other copy a branch. Each choice says which branch it follows and where it
// runs. The menu ends with a way to the Environments tab. Drawn only when the
// app has more than one environment.
import { CheckIcon, ChevronDownIcon, GitBranchIcon, GlobeIcon, LayersIcon } from 'lucide-react'
import type { Environment } from '@/api/apps'
import {
	DropdownMenu,
	DropdownMenuContent,
	DropdownMenuGroup,
	DropdownMenuItem,
	DropdownMenuLabel,
	DropdownMenuSeparator,
	DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'

/** True for the copy visitors see; it is the only one drawn with a globe. */
export const isProduction = (e: { name: string }) => e.name.toLowerCase() === 'production'

function EnvIcon({ e, className }: { e: Environment; className?: string }) {
	const Icon = isProduction(e) ? GlobeIcon : GitBranchIcon
	return <Icon className={className ?? 'size-3.5'} aria-hidden="true" />
}

/** The switch: a small button with the shown environment, opening the list of them. */
export function EnvSwitch({
	envs,
	current,
	onPick,
	onAll,
	appName,
}: {
	envs: Environment[]
	current: Environment
	onPick: (e: Environment) => void
	onAll: () => void
	appName: string
}) {
	return (
		<DropdownMenu>
			<DropdownMenuTrigger
				aria-label={`Which environment: ${current.name}`}
				title={`Which copy of ${appName} this page shows`}
				className="inline-flex h-6.5 items-center gap-1.25 rounded-lg bg-sunken pr-1.75 pl-2.25 text-ui font-medium tracking-normal text-ink-2 hover:text-ink aria-expanded:text-ink aria-expanded:ring-1 aria-expanded:ring-line-strong"
			>
				<EnvIcon e={current} />
				{current.name}
				<ChevronDownIcon className="size-3.5" aria-hidden="true" />
			</DropdownMenuTrigger>
			<DropdownMenuContent align="start" className="w-72">
				<DropdownMenuGroup>
					<DropdownMenuLabel>Environments</DropdownMenuLabel>
					{envs.map((e) => (
						<DropdownMenuItem key={e.id} onClick={() => onPick(e)} className="items-start gap-2.5">
							<EnvIcon e={e} className="mt-0.5 size-4" />
							<span className="min-w-0 flex-1">
								<b className="font-medium">{e.name}</b>
								<span className="block text-note text-ink-3">
									{e.gitBranch ? `Follows ${e.gitBranch}` : 'Follows no branch'}
									{e.serverName ? `, on ${e.serverName}` : ''}
								</span>
							</span>
							{e.id === current.id && <CheckIcon className="mt-0.5 size-4 text-brand" aria-hidden="true" />}
						</DropdownMenuItem>
					))}
				</DropdownMenuGroup>
				<DropdownMenuSeparator />
				<DropdownMenuItem onClick={onAll}>
					<LayersIcon aria-hidden="true" />
					All copies
				</DropdownMenuItem>
			</DropdownMenuContent>
		</DropdownMenu>
	)
}
