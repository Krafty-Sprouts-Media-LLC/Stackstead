// Settings, Integrations (git, registries, DNS, cloud, AI provider, MCP server)
// and API tokens. Each integration is a panel with an id, so the settings nav
// can jump straight to it (#/settings?tab=integrations&s=mcp).
import { ArrowRightIcon, PlusIcon, SlidersHorizontalIcon } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Hint, Panel, SimpleTable, Status } from '../../components/kit'
import { useApp } from '../../state'
import { McpResult } from './assistant'
import { AddLogin, CloudflareField, RegistryLoginsPanel } from './cloudflare'
import { useControl } from './store'
import { Chip, Code, Field, Fields, LocalPick, Seg, TextField } from './ui'

/* ---------- Connect dialog (paste a token) ---------- */

function ConnectDialog({ what, help, onClose, onDone }: { what: string | null; help: string; onClose: () => void; onDone: (name: string) => void }) {
	const [key, setKey] = useState('')
	return (
		<Dialog open={!!what} onOpenChange={(o) => !o && onClose()}>
			<DialogContent className="sm:max-w-md">
				<DialogHeader>
					<DialogTitle>Connect {what}</DialogTitle>
					<DialogDescription>{help}</DialogDescription>
				</DialogHeader>
				<TextField id="connect-key" label="API token" type="password" value={key} onChange={setKey} placeholder="Paste a scoped token" help="Demo only. Not saved or sent anywhere. In Stackstead it is stored encrypted on the control server." />
				<DialogFooter>
					<Button variant="outline" onClick={onClose}>
						Cancel
					</Button>
					<Button
						disabled={key.trim().length < 6}
						onClick={() => {
							if (what) onDone(what)
							setKey('')
							onClose()
						}}
					>
						Connect
					</Button>
				</DialogFooter>
			</DialogContent>
		</Dialog>
	)
}

/* ---------- Sections ---------- */

function Git() {
	const [rows, setRows] = useState<[string, string, string, boolean][]>([
		['GitHub', 'Harbour & Pine GitHub App', '7 granted', true],
		['GitLab', 'n/a', 'n/a', false],
		['Gitea / Forgejo', 'n/a', 'n/a', false],
		['Bitbucket', 'n/a', 'n/a', false],
	])
	const [connecting, setConnecting] = useState<string | null>(null)
	return (
		<Panel id="s-git" title="Git providers" hint="Deploy on every push, and preview environments for pull requests." pad={false} actions={<Button size="sm" variant="outline" onClick={() => toast('Creates a GitHub App in your account in 2 clicks.')}>Connect</Button>}>
			<SimpleTable
				rows={rows}
				cols={[
					{ h: 'Provider', cell: (g) => <b>{g[0]}</b> },
					{ h: 'Connected as', cell: (g) => g[1] },
					{ h: 'Repositories', cell: (g) => g[2] },
					{ h: 'Status', cell: (g) => (g[3] ? <Status tone="ok">Connected</Status> : <Status tone="idle">Not connected</Status>) },
					{
						h: <span className="sr-only">Actions</span>,
						className: 'text-right',
						cell: (g) =>
							g[3] ? (
								<Button size="sm" variant="ghost" onClick={() => toast(`${g[0]}: choose which repositories Stackstead may read, in ${g[0]}.`)}>
									Repositories
								</Button>
							) : (
								<Button size="sm" variant="outline" onClick={() => setConnecting(g[0])}>
									Connect
								</Button>
							),
					},
				]}
			/>
			<ConnectDialog
				what={connecting}
				help="Paste a token with read access to the repositories you want to deploy, plus webhook access."
				onClose={() => setConnecting(null)}
				onDone={(n) => {
					setRows((r) => r.map((x) => (x[0] === n ? [x[0], 'Token (read + webhooks)', 'All granted', true] : x)))
					toast.success(`${n} is connected.`)
				}}
			/>
		</Panel>
	)
}

function Registries() {
	const [adding, setAdding] = useState(false)
	return (
		<>
			<Panel
				id="s-registries"
				title="Container registries"
				pad={false}
				actions={
					<Button size="sm" variant="outline" onClick={() => setAdding(true)}>
						<PlusIcon data-icon="inline-start" />
						Add registry
					</Button>
				}
			>
				<SimpleTable
					rows={[
						['Built-in registry on build-01', 'Images built by Stackstead (kept 5 per service)'],
						['GitHub Container Registry', 'Pulling ghcr.io images'],
						['Docker Hub (authenticated)', 'Avoiding rate limits'],
					]}
					cols={[
						{ h: 'Registry', cell: (r) => <b>{r[0]}</b> },
						{ h: 'Used for', cell: (r) => r[1] },
						{ h: 'Status', cell: () => <Status tone="ok">Connected</Status> },
					]}
				/>
				<Hint className="border-t px-4 py-2.5">Adding a registry means adding a login for it: address, username and a token with pull access. Logins are listed below.</Hint>
			</Panel>
			<RegistryLoginsPanel />
			<AddLogin open={adding} onOpenChange={setAdding} />
		</>
	)
}

function Dns() {
	return (
		<Panel id="s-dns" title="DNS providers">
			<Fields>
				<CloudflareField />
				<Field label="Others">
					<span className="text-muted-foreground">Route 53, Porkbun, Namecheap, OVH, DigitalOcean DNS</span>
				</Field>
			</Fields>
		</Panel>
	)
}

function Cloud() {
	const [vultr, setVultr] = useState(false)
	const [connecting, setConnecting] = useState<string | null>(null)
	return (
		<Panel id="s-cloud" title="Cloud providers" hint="Servers are created in your own provider account and billed to you by the provider.">
			<Fields>
				<Field label="Hetzner Cloud" help='Used for "Create server" and for seeing server prices.'>
					<span className="flex flex-wrap items-center gap-2">
						<Status tone="ok">Connected</Status>
						<span className="text-[12px] text-muted-foreground">token ends …k2Q, can create servers</span>
					</span>
				</Field>
				<Field label="DigitalOcean">
					<Status tone="ok">Connected</Status>
				</Field>
				<Field label="Vultr">
					{vultr ? (
						<Status tone="ok">Connected</Status>
					) : (
						<Button size="sm" variant="outline" onClick={() => setConnecting('Vultr')}>
							Connect
						</Button>
					)}
				</Field>
			</Fields>
			<ConnectDialog
				what={connecting}
				help="Paste a Vultr API token. Stackstead uses it to create servers in your account and show their prices."
				onClose={() => setConnecting(null)}
				onDone={() => {
					setVultr(true)
					toast.success('Vultr is connected.')
				}}
			/>
		</Panel>
	)
}

function Ai() {
	const [rows, setRows] = useState(true)
	const [cap, setCap] = useState('$20')
	return (
		<>
			<Panel id="s-ai" title="AI provider">
				<Fields>
					<Field label="Provider" help="Bring your own key. Usage is billed by your provider, not by Stackstead.">
						<LocalPick label="AI provider" initial="Anthropic (Claude)" options={['Anthropic (Claude)', 'OpenRouter', 'Any OpenAI-compatible endpoint', 'Local model (Ollama)']} className="w-72 max-w-full" />
					</Field>
					<Field label="API key" help="Stored encrypted on control-01.">
						<Input type="password" placeholder="Paste your key" className="h-8 w-72 max-w-full text-[13px]" aria-label="AI provider API key" autoComplete="off" />
						<p className="mt-1 text-[12px] text-muted-foreground">Demo only. Not saved or sent anywhere.</p>
					</Field>
					<Field label="Model">
						<LocalPick label="Model" initial="claude-opus-5-5 (default, most capable)" options={['claude-opus-5-5 (default, most capable)', 'claude-sonnet-5-5 (faster, lower cost)', 'claude-haiku-5-5 (cheapest)']} className="w-72 max-w-full" />
					</Field>
					<Field label="Monthly spending cap" help="The assistant pauses and tells you if this is reached.">
						<Input value={cap} onChange={(e) => setCap(e.target.value)} onBlur={() => toast(`Spending cap set to ${cap}.`)} className="h-8 w-28 text-[13px]" aria-label="Monthly spending cap" />
						<p className="mt-1 text-[12px] text-muted-foreground">$3.40 used this month.</p>
					</Field>
					<Field label="What the AI may see">
						<div className="space-y-2">
							<label className="flex items-center gap-2">
								<Checkbox checked disabled /> Metrics, logs, settings, deploy history
							</label>
							<label className="flex items-center gap-2">
								<Checkbox checked={false} disabled /> Secret values (never, always hidden as ••••)
							</label>
							<label className="flex items-center gap-2">
								<Checkbox
									checked={rows}
									onCheckedChange={(v) => {
										setRows(!!v)
										toast(v ? 'The assistant may read database rows when you ask for a query.' : 'The assistant no longer reads database rows. It can still write queries for you to run.')
									}}
								/>
								Database rows when you ask for a query
							</label>
						</div>
					</Field>
				</Fields>
			</Panel>
			<Panel>
				<a href="#/assistant?tab=autonomy" className="flex items-center justify-between text-[13px] font-medium hover:underline">
					<span className="inline-flex items-center gap-2">
						<SlidersHorizontalIcon className="size-4" />
						What the assistant may do on its own
					</span>
					<ArrowRightIcon className="size-4" />
				</a>
			</Panel>
		</>
	)
}

const TOOLS = ['list_services', 'get_metrics', 'get_logs', 'get_deployment', 'deploy', 'rollback', 'restart', 'run_command', 'get_backups', 'restore (asks)', 'set_env_var (asks)']

function Mcp() {
	const { ws, go } = useApp()
	const [control] = useControl()
	const [signin, setSignin] = useState('oauth')
	const [access, setAccess] = useState('safe')
	const url = `${control.address}/mcp`
	const cfg = `{\n  "mcpServers": {\n    "stackstead": {\n      "type": "http",\n      "url": "${url}"\n    }\n  }\n}`
	return (
		<>
			<Panel id="s-mcp" title="MCP server">
				<Fields>
					<Field label="Status" help="Lets Claude Code, Claude Desktop, Cursor and other MCP tools work with your services.">
						<span className="flex flex-wrap items-center gap-2">
							<Status tone="ok">On</Status>
							<span className="font-mono text-[12px] break-all text-muted-foreground">{url}</span>
						</span>
					</Field>
					<Field label="Sign-in" help="With browser sign-in, each person approves the client and picks what it may reach.">
						<Seg
							label="MCP sign-in"
							value={signin}
							onChange={(v) => {
								setSignin(v)
								toast(v === 'oauth' ? 'MCP clients sign in through the browser.' : 'MCP clients use an access key from API tokens.')
							}}
							options={[
								['oauth', 'Browser sign-in (OAuth)'],
								['key', 'Access key'],
							]}
						/>
					</Field>
					<Field label="Default access for new clients">
						<Seg
							label="Default access"
							value={access}
							onChange={(v) => {
								setAccess(v)
								toast('Saved. New clients get this access unless the person picks less.')
							}}
							options={[
								['read', 'Look only'],
								['safe', 'Look + safe actions'],
								['all', 'Everything (risky still asks)'],
							]}
						/>
					</Field>
					<Field label="Tools offered">
						<div className="flex flex-wrap gap-1">
							{TOOLS.map((t) => (
								<Chip key={t}>{t}</Chip>
							))}
						</div>
					</Field>
				</Fields>
			</Panel>
			<Panel title="Add to your MCP client">
				<Code text={cfg} />
				<Hint className="mt-2">For Claude Code you can also run: claude mcp add --transport http stackstead {url}</Hint>
			</Panel>
			<Panel
				title="Recent calls"
				pad={false}
				actions={
					<Button size="sm" variant="ghost" onClick={() => go('#/assistant?tab=mcp')}>
						All calls
					</Button>
				}
			>
				<SimpleTable
					rows={ws.mcpCalls.slice(0, 4)}
					empty="No calls yet."
					cols={[
						{ h: 'Time', cell: (c) => <span className="font-mono text-[12px]">{c.t}</span> },
						{ h: 'Client', cell: (c) => c.client },
						{ h: 'Tool', cell: (c) => <span className="font-mono text-[12px]">{c.tool}</span> },
						{ h: 'Result', cell: (c) => <McpResult c={c} /> },
					]}
				/>
			</Panel>
		</>
	)
}

export function IntegrationsSettings() {
	return (
		<div className="space-y-5">
			<Git />
			<Registries />
			<Dns />
			<Cloud />
			<Ai />
			<Mcp />
		</div>
	)
}

/* ---------- API tokens ---------- */

// API tokens moved to tokens.tsx (personal and deploy tokens, Phase 2). Kept
// exported here so existing imports keep working.
export { ApiTokensSettings as TokensSettings } from './tokens'
