// The command palette (Ctrl/Cmd+K): find apps, databases, servers, pages and
// settings, or run an action. shadcn Command (cmdk) in a dialog.
import { toast } from 'sonner'
import { CommandDialog, CommandEmpty, CommandGroup, CommandInput, CommandItem, CommandList, CommandSeparator } from '@/components/ui/command'
import { Icon } from '@/lib/icons'
import { TYPES } from '../data/sample'
import { useApp } from '../state'
import { NAV } from './shell'

const SETTINGS: [string, string, string][] = [
	['Environment variables', 'service/booking-api/settings', 'Booking API settings'],
	['Health check', 'service/booking-api/settings', 'Booking API settings'],
	['Backup destinations', 'backups?tab=destinations', 'Backups'],
	['MCP server', 'settings?tab=integrations', 'Settings, Integrations'],
	['AI provider', 'settings?tab=integrations', 'Settings, Integrations'],
	['Members & roles', 'settings?tab=members', 'Settings, Workspace'],
	['Notification channels', 'settings?tab=notifications', 'Settings, Integrations'],
	['Dashboard address & HTTPS', 'settings?tab=control', 'Settings, Control server'],
	['Firewall', 'server/edge-01?tab=security', 'edge-01 security'],
]

/** Signed-out screens, so the demo can show them (the real app reaches them by link). */
const AUTH: [string, string][] = [
	['First-time setup', 'setup'],
	['Sign in', 'signin'],
	['Two-step code', 'signin/code'],
	['Accept an invite', 'invite/demo'],
	['Set a password from a password link', 'reset/demo'],
]

export function CommandPalette() {
	const { paletteOpen, setPaletteOpen, ws, project, go, toggleDark, toggleHints, ask, switchWs, workspaces, meta } = useApp()
	const run = (fn: () => void) => () => {
		setPaletteOpen(false)
		fn()
	}
	const apps = ws.services.filter((s) => s.kind === 'app')
	const dbs = ws.services.filter((s) => s.kind === 'database')
	const other = workspaces.find((w) => w.id !== meta.id)
	return (
		<CommandDialog open={paletteOpen} onOpenChange={setPaletteOpen} title="Find anything" description="Search apps, servers, pages and settings, or run an action">
			<CommandInput placeholder="Search apps, servers, settings, or an action..." />
			<CommandList>
				<CommandEmpty>No matches. Try a server, app or setting name.</CommandEmpty>
				<CommandGroup heading="Apps">
					{apps.map((s) => (
						<CommandItem key={s.id} value={`${s.name} ${s.title} ${s.env}`} onSelect={run(() => go(`#/service/${s.id}`))}>
							<Icon name={TYPES[s.type]?.icon ?? 'ph-cube'} />
							<span className="flex-1 truncate">{s.name}</span>
							<span className="truncate text-[12px] text-muted-foreground">
								{project(s.project)?.name} / {s.env}
							</span>
						</CommandItem>
					))}
				</CommandGroup>
				<CommandGroup heading="Databases">
					{dbs.map((s) => (
						<CommandItem key={s.id} value={`${s.name} ${s.engine}`} onSelect={run(() => go(`#/database/${s.id}`))}>
							<Icon name="ph-database" />
							<span className="flex-1 truncate">{s.name}</span>
							<span className="truncate text-[12px] text-muted-foreground">{s.engine}</span>
						</CommandItem>
					))}
				</CommandGroup>
				<CommandGroup heading="Servers">
					{ws.servers.map((s) => (
						<CommandItem key={s.id} value={`server ${s.name} ${s.provider} ${s.region}`} onSelect={run(() => go(`#/server/${s.id}`))}>
							<Icon name="ph-hard-drives" />
							<span className="flex-1 truncate">{s.name}</span>
							<span className="truncate text-[12px] text-muted-foreground">
								{s.provider}, {s.region}
							</span>
						</CommandItem>
					))}
				</CommandGroup>
				<CommandGroup heading="Pages">
					{NAV.flatMap(([, items]) => items).map(([k, label, icon]) => (
						<CommandItem key={k} value={`page ${label}`} onSelect={run(() => go(`#/${k}`))}>
							<Icon name={icon} />
							{label}
						</CommandItem>
					))}
				</CommandGroup>
				<CommandGroup heading="Settings">
					{SETTINGS.map(([label, to, where]) => (
						<CommandItem key={label} value={`setting ${label} ${where}`} onSelect={run(() => go(`#/${to}`))}>
							<Icon name="ph-gear-six" />
							<span className="flex-1">{label}</span>
							<span className="text-[12px] text-muted-foreground">{where}</span>
						</CommandItem>
					))}
				</CommandGroup>
				<CommandGroup heading="Signed-out screens (demo)">
					{AUTH.map(([label, to]) => (
						<CommandItem key={to} value={`screen ${label}`} onSelect={run(() => go(`#/${to}`))}>
							<Icon name="ph-sign-in" />
							{label}
						</CommandItem>
					))}
				</CommandGroup>
				<CommandSeparator />
				<CommandGroup heading="Actions">
					<CommandItem value="action deploy booking-api" onSelect={run(() => toast('Deploying booking-api from main. Follow it in Deployments.'))}>
						<Icon name="ph-rocket-launch" />
						Deploy booking-api
					</CommandItem>
					<CommandItem value="action add a server" onSelect={run(() => go('#/servers?add=1'))}>
						<Icon name="ph-hard-drives" />
						Add a server
					</CommandItem>
					<CommandItem value="action run all backups now" onSelect={run(() => toast('Started 12 backup jobs. Follow them in Backups, Runs.'))}>
						<Icon name="ph-shield-check" />
						Run all backups now
					</CommandItem>
					<CommandItem value="action toggle dark mode theme" onSelect={run(toggleDark)}>
						<Icon name="ph-moon" />
						Toggle dark mode
					</CommandItem>
					<CommandItem value="action toggle guidance hints" onSelect={run(toggleHints)}>
						<Icon name="ph-lightbulb" />
						Toggle guidance hints
					</CommandItem>
					{other && (
						<CommandItem value={`action switch workspace ${other.name}`} onSelect={run(() => switchWs(other.id))}>
							<Icon name="ph-arrows-left-right" />
							Switch workspace to {other.name}
						</CommandItem>
					)}
					<CommandItem value="action ask the assistant" onSelect={run(() => ask())}>
						<Icon name="ph-sparkle" />
						Ask the assistant
					</CommandItem>
				</CommandGroup>
			</CommandList>
		</CommandDialog>
	)
}
