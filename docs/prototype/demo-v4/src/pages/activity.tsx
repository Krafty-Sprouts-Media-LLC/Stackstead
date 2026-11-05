// Activity (demo v2): every change, who or what made it, and when. The
// assistant's and MCP clients' actions are recorded exactly like a person's.
import { DownloadIcon } from 'lucide-react'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import { Icon } from '@/lib/icons'
import { PageHeader, Panel, SimpleTable, Tag } from '../components/kit'
import type { ActivityItem } from '../data/types'
import { useApp } from '../state'

const WHO: [string, string][] = [
	['all', 'Everything'],
	['user', 'People'],
	['assistant', 'Assistant'],
	['mcp', 'MCP clients'],
	['github', 'GitHub'],
	['system', 'Scheduled'],
]
const ACTOR_ICON: Record<ActivityItem['actor'], string> = {
	user: 'ph-user',
	assistant: 'ph-sparkle',
	mcp: 'ph-plugs-connected',
	github: 'ph-github-logo',
	system: 'ph-clock',
}

export function ActivityPage() {
	const { ws, route, go } = useApp()
	const who = route.q.who ?? 'all'
	const rows = ws.activity.filter((a) => who === 'all' || a.actor === who)
	return (
		<>
			<PageHeader
				title="Activity"
				desc="Every change, who or what made it, and when. Actions by the assistant and by MCP clients are recorded here exactly like a person's, so nothing happens behind your back."
				actions={
					<Button variant="outline" size="sm" onClick={() => toast('Exported activity.csv (demo)')}>
						<DownloadIcon data-icon="inline-start" />
						Export
					</Button>
				}
			/>
			<ToggleGroup
				variant="outline"
				size="sm"
				spacing={0}
				value={[who]}
				onValueChange={(v: string[]) => v[0] && go(`#/activity?who=${v[0]}`)}
				aria-label="Filter by who made the change"
				className="mb-3 flex-wrap"
			>
				{WHO.map(([k, l]) => (
					<ToggleGroupItem key={k} value={k}>
						{l}
					</ToggleGroupItem>
				))}
			</ToggleGroup>
			<Panel pad={false}>
				<SimpleTable
					rows={rows}
					empty="No activity matches this filter."
					cols={[
						{ h: 'When', className: 'w-32', cell: (a) => <span className="whitespace-nowrap">{a.day} {a.t}</span> },
						{
							h: 'Who',
							cell: (a) => (
								<span className="inline-flex items-center gap-1.5 whitespace-nowrap">
									<Icon name={ACTOR_ICON[a.actor]} className="size-3.5 text-muted-foreground" />
									{a.who}
								</span>
							),
						},
						{ h: 'What', className: 'whitespace-normal', cell: (a) => a.what },
						{ h: 'Target', className: 'hidden md:table-cell', cell: (a) => <span className="font-mono text-[12px]">{a.target}</span> },
						{ h: <span className="sr-only">Tag</span>, cell: (a) => (a.tag ? <Tag>{a.tag}</Tag> : null) },
					]}
				/>
			</Panel>
		</>
	)
}
