// Settings (demo v2's settings.js), grouped by what they affect: Workspace,
// Integrations, Platform, You. The section is in the address (?tab=...), and
// integration panels can be jumped to with &s= (git, registries, dns, cloud, ai, mcp).
import { useEffect, useState } from 'react'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { InputOTP, InputOTPGroup, InputOTPSlot } from '@/components/ui/input-otp'
import { Switch } from '@/components/ui/switch'
import { cn } from '@/lib/utils'
import { A, EmptyState, PageHeader, Panel, SimpleTable, Status, Tag } from '../../components/kit'
import { useApp } from '../../state'
import { ChannelsPanel } from './channels'
import { ControlSettings } from './control'
import { IntegrationsSettings, TokensSettings } from './integrations'
import { MembersSettings, PeopleSettings } from './members'
import { ME, useTwoStep } from './store'
import { Code, Confirm, Field, Fields, LocalPick, Pick, RouteTabs, Seg } from './ui'

type Item = [key: string, label: string, href: string]
const SUBS = ['git', 'registries', 'dns', 'cloud', 'ai', 'mcp']

function groups(multiWs: boolean): [string, Item[]][] {
	const integ = (s: string, l: string): Item => [`integrations:${s}`, l, `#/settings?tab=integrations&s=${s}`]
	return [
		[
			'Workspace',
			[
				['general', 'General', '#/settings?tab=general'],
				['members', 'Members & roles', '#/settings?tab=members'],
				['tokens', 'API tokens', '#/settings?tab=tokens'],
				['usage', 'Usage & billing', '#/settings?tab=usage'],
			],
		],
		[
			'Integrations',
			[
				integ('git', 'Git providers'),
				integ('registries', 'Container registries'),
				integ('dns', 'DNS providers'),
				integ('cloud', 'Cloud providers'),
				['notifications', 'Notification channels', '#/settings?tab=notifications'],
				integ('ai', 'AI provider'),
				integ('mcp', 'MCP server'),
			],
		],
		[
			'Platform',
			[
				['control', 'Control server', '#/settings?tab=control'],
				...(multiWs ? ([['people', 'People', '#/settings?tab=people']] as Item[]) : []),
				['updates', 'Updates', '#/settings?tab=updates'],
				['security', 'Security & sign-in', '#/settings?tab=security'],
				['retention', 'Data retention', '#/settings?tab=retention'],
			],
		],
		[
			'You',
			[
				['profile', 'Profile', '#/settings?tab=profile'],
				['two-step', 'Two-step sign-in', '#/settings?tab=two-step'],
			],
		],
	]
}

/* ---------- Small sections ---------- */

function General() {
	const { meta, wsId } = useApp()
	const [report, setReport] = useState(true)
	const [name, setName] = useState(meta.name)
	return (
		<Panel
			title="Workspace"
			actions={
				<Button size="sm" onClick={() => toast.success('Saved.')}>
					Save
				</Button>
			}
		>
			<Fields>
				<Field label="Name">
					<Input value={name} onChange={(e) => setName(e.target.value)} className="h-8 max-w-md text-[13px]" aria-label="Workspace name" />
				</Field>
				<Field label="Default region for new servers">
					<LocalPick label="Default region" initial="Europe (Falkenstein)" options={['Europe (Falkenstein)', 'Europe (Helsinki)', 'Europe (London)', 'US East (Virginia)']} className="w-64" />
				</Field>
				<Field label="Timezone" help="Used for schedules, maintenance windows and reports.">
					<LocalPick label="Timezone" initial="Africa/Lagos (WAT)" options={['Africa/Lagos (WAT)', 'Europe/London (GMT)', 'UTC']} className="w-64" />
				</Field>
				<Field label="Free addresses" help="New services get an address here until you add your own domain.">
					<Input defaultValue={wsId === 'hp' ? '*.harbourpine.stackstead.example' : '*.okafor.stackstead.example'} className="h-8 max-w-md font-mono text-[13px]" aria-label="Free addresses" />
				</Field>
				<Field label="Weekly report" help="A plain-language summary every Monday: uptime, deploys, backups, what the assistant did.">
					<Switch
						checked={report}
						aria-label="Weekly report"
						onCheckedChange={(v) => {
							setReport(v)
							toast(v ? 'Weekly report on. It arrives on Mondays.' : 'Weekly report off.')
						}}
					/>
				</Field>
			</Fields>
		</Panel>
	)
}

function Usage() {
	const { wsId } = useApp()
	const rows: [string, string, string][] =
		wsId === 'hp'
			? [
					['main-01 (CPX41)', 'Hetzner', '$28.10'],
					['edge-01 (4 vCPU, 8 GB)', 'DigitalOcean', '$48.00'],
					['build-01 (CPX21)', 'Hetzner', '$8.90'],
					['control-01 (CX22)', 'Hetzner', '$4.50'],
					['Backups 100 GB', 'Backblaze', '$0.60'],
					['Offsite copy 41 GB', 'Cloudflare R2', '$0.62'],
					['AI usage (your key)', 'Anthropic', '$3.40'],
				]
			: [
					['ok-01 (CPX21)', 'Hetzner', '$8.90'],
					['Backups 6 GB', 'Backblaze', '$0.04'],
				]
	const total = rows.reduce((a, r) => a + parseFloat(r[2].slice(1)), 0)
	return (
		<Panel title="Estimated costs" pad={false}>
			<p className="flex flex-wrap items-center gap-2 border-b px-4 py-2.5 text-[13px]">
				<Status tone="idle">Self-hosted</Status>
				<span>
					There is no Stackstead bill. You pay your server and storage providers directly. Estimated this month: about <b>${Math.round(total)}</b>.
				</span>
			</p>
			<SimpleTable
				rows={[...rows, ['Total', '', `$${total.toFixed(2)}`] as [string, string, string]]}
				cols={[
					{ h: 'Item', cell: (x) => (x[0] === 'Total' ? <b>Total</b> : x[0]) },
					{ h: 'Provider', cell: (x) => x[1] },
					{ h: 'Per month', className: 'text-right tabular-nums', cell: (x) => (x[0] === 'Total' ? <b>{x[2]}</b> : x[2]) },
				]}
			/>
		</Panel>
	)
}

function Updates() {
	const [channel, setChannel] = useState('stable')
	return (
		<Panel title="Updates">
			<Fields>
				<Field label="Channel">
					<Seg
						label="Update channel"
						value={channel}
						onChange={(v) => {
							setChannel(v)
							toast(v === 'beta' ? 'Beta channel: new features a few weeks early.' : 'Stable channel.')
						}}
						options={[
							['stable', 'Stable'],
							['beta', 'Beta'],
						]}
					/>
				</Field>
				<Field label="Install updates" help="The control server is backed up before every update and rolls back if the update fails.">
					<LocalPick label="Install updates" initial="Automatically, in the maintenance window" options={['Automatically, in the maintenance window', 'Ask me first']} className="w-72 max-w-full" />
				</Field>
				<Field label="Helpers on servers">
					<LocalPick label="Helpers on servers" initial="Update with the control server" options={['Update with the control server', 'Ask me first']} className="w-72 max-w-full" />
				</Field>
				<Field label="Current">
					<span className="flex flex-wrap items-center gap-2">
						<Status tone="ok">Up to date</Status>
						<span className="text-[12px] text-muted-foreground">Stackstead 0.1.0, checked 1 h ago</span>
						<Button size="sm" variant="outline" onClick={() => toast('Checked just now: Stackstead 0.1.0 is the latest stable version.')}>
							Check now
						</Button>
					</span>
				</Field>
			</Fields>
		</Panel>
	)
}

function Toggle({ initial, label, on, off }: { initial: boolean; label: string; on: string; off: string }) {
	const [v, setV] = useState(initial)
	return (
		<Switch
			checked={v}
			aria-label={label}
			onCheckedChange={(x) => {
				setV(x)
				toast(x ? on : off)
			}}
		/>
	)
}

function Security() {
	const { ws } = useApp()
	const off = ws.members.filter((m) => !m.twofa).length
	return (
		<Panel title="Security & sign-in">
			<Fields>
				<Field
					label="Require two-step sign-in"
					help={`Members without two-step sign-in are asked to set it up at next sign-in. ${off ? `${off} member${off === 1 ? '' : 's'} still ${off === 1 ? 'has' : 'have'} it off.` : 'Every member has it on.'}`}
				>
					<Toggle initial label="Require two-step sign-in" on="Two-step sign-in is required for everyone in this workspace." off="Two-step sign-in is optional." />
				</Field>
				<Field label="Passkeys">
					<Toggle initial label="Allow passkeys" on="Passkeys allowed." off="Passkeys turned off. Existing passkeys stop working." />
				</Field>
				<Field label="Single sign-on">
					<Button size="sm" variant="outline" onClick={() => toast('Connect Google Workspace, Microsoft Entra or any OIDC provider.')}>
						Set up SSO
					</Button>
				</Field>
				<Field label="Session length">
					<LocalPick label="Session length" initial="14 days" options={['1 day', '7 days', '14 days', '30 days']} className="w-48" />
				</Field>
				<Field label="Confirm risky actions by typing the name" help="Deleting, restoring over live data and changing domains need the resource name typed in.">
					<Toggle initial label="Confirm risky actions by typing the name" on="Risky actions ask for the name again." off="Risky actions ask for a click only." />
				</Field>
				<Field label="Allowed IPs for the dashboard">
					<Input placeholder="Anyone (default). Example: 102.89.0.0/16" className="h-8 max-w-md font-mono text-[13px]" aria-label="Allowed IPs" />
				</Field>
			</Fields>
		</Panel>
	)
}

function Retention() {
	return (
		<Panel title="Data retention">
			<Fields>
				<Field label="Metrics">
					<LocalPick label="Metrics retention" initial="30 days" options={['30 days', '90 days']} className="w-40" />
				</Field>
				<Field label="Logs on servers" help="For longer, add a log drain (S3, Axiom, Loki, any HTTP endpoint).">
					<LocalPick label="Logs retention" initial="14 days" options={['14 days', '30 days']} className="w-40" />
				</Field>
				<Field label="Activity log">
					<LocalPick label="Activity log retention" initial="1 year" options={['1 year', 'Forever']} className="w-40" />
				</Field>
				<Field label="Assistant conversations">
					<LocalPick label="Conversation retention" initial="90 days" options={['90 days', '1 year']} className="w-40" />
				</Field>
			</Fields>
		</Panel>
	)
}

function Profile() {
	const { hints, toggleHints, dark, toggleDark } = useApp()
	const [two] = useTwoStep()
	return (
		<Panel
			title="Profile"
			actions={
				<Button size="sm" onClick={() => toast.success('Saved.')}>
					Save
				</Button>
			}
		>
			<Fields>
				<Field label="Name">
					<Input defaultValue="Kingsley" className="h-8 max-w-md text-[13px]" aria-label="Your name" />
				</Field>
				<Field label="Email">
					<Input defaultValue={ME} className="h-8 max-w-md text-[13px]" aria-label="Your email" />
				</Field>
				<Field label="Two-step sign-in">
					<span className="flex flex-wrap items-center gap-2">
						{two.app ? <Status tone="ok">On, authenticator app</Status> : <Status tone="warn">Off</Status>}
						<A to="#/settings?tab=two-step">Manage</A>
					</span>
				</Field>
				<Field label="Passkeys">
					{two.passkeys.length} passkey{two.passkeys.length === 1 ? '' : 's'}
					{two.passkeys[0] ? ` (${two.passkeys[0].split(' (')[0].toLowerCase()})` : ''}
				</Field>
				<Field label="Guidance hints" help="Short explanations under settings and charts. Turn off for a compact expert view.">
					<Switch checked={hints} onCheckedChange={toggleHints} aria-label="Guidance hints" />
				</Field>
				<Field label="Theme">
					<Button size="sm" variant="outline" onClick={toggleDark}>
						{dark ? 'Use light' : 'Use dark'}
					</Button>
				</Field>
			</Fields>
		</Panel>
	)
}

const CODES = ['4F7K-9QX2', 'M3PD-T8WA', 'Z6HR-2LCE', 'B9NV-K4JS', 'Q2TY-7MDF', 'H8XW-3RPA', 'C5LE-V6NK', 'J7SG-1QBT', 'W4MA-8ZHD', 'R1KC-5YNP']

function TwoStep() {
	const { update } = useApp()
	const [two, setTwo] = useTwoStep()
	const [setup, setSetup] = useState(false)
	const [code, setCode] = useState('')
	const [turnOff, setTurnOff] = useState(false)
	const [codes, setCodes] = useState(false)
	const [removing, setRemoving] = useState<string | null>(null)
	const setMine = (on: boolean) =>
		update((w) => {
			const me = w.members.find((m) => m.email === ME)
			if (me) me.twofa = on
		})
	return (
		<div className="space-y-5">
			<Panel title="Two-step sign-in" hint="After your password, you confirm it is you with a second step. This is for your account, on every workspace.">
				<Fields>
					<Field label="Authenticator app" help="A 6-digit code from an app like 1Password, Google Authenticator or Aegis.">
						{two.app ? (
							<span className="flex flex-wrap items-center gap-2">
								<Status tone="ok">On</Status>
								<span className="text-[12px] text-muted-foreground">set up 3 months ago</span>
								<Button size="sm" variant="ghost" onClick={() => setTurnOff(true)}>
									Turn off
								</Button>
							</span>
						) : (
							<span className="flex flex-wrap items-center gap-2">
								<Status tone="warn">Off</Status>
								<Button size="sm" onClick={() => setSetup(true)}>
									Set up
								</Button>
							</span>
						)}
					</Field>
					<Field label="Passkeys" help="Sign in with this device's fingerprint, face or PIN instead of a code.">
						<ul className="space-y-1.5">
							{two.passkeys.map((p) => (
								<li key={p} className="flex flex-wrap items-center gap-2">
									<span>{p}</span>
									<Button size="xs" variant="ghost" onClick={() => setRemoving(p)}>
										Remove
									</Button>
								</li>
							))}
							{!two.passkeys.length && <li className="text-muted-foreground">No passkeys yet.</li>}
						</ul>
						<Button
							size="sm"
							variant="outline"
							className="mt-2"
							onClick={() => {
								setTwo((t) => ({ ...t, passkeys: [...t.passkeys, `Passkey ${t.passkeys.length + 1} (this browser, added just now)`] }))
								toast.success('Passkey added. You can use it next time you sign in.')
							}}
						>
							Add a passkey
						</Button>
					</Field>
					<Field label="Recovery codes" help="Use one if you lose your phone. Each works once.">
						<span className="flex flex-wrap items-center gap-2">
							<span>
								<b>{two.codesLeft}</b> of 10 unused
							</span>
							<Button size="sm" variant="outline" onClick={() => setCodes(true)}>
								Make new codes
							</Button>
						</span>
					</Field>
				</Fields>
			</Panel>

			<Dialog
				open={setup}
				onOpenChange={(o) => {
					setSetup(o)
					if (!o) setCode('')
				}}
			>
				<DialogContent className="sm:max-w-md">
					<DialogHeader>
						<DialogTitle>Set up an authenticator app</DialogTitle>
						<DialogDescription>Add Stackstead in your authenticator app with this key, then type the 6-digit code it shows.</DialogDescription>
					</DialogHeader>
					<Code text="JBSW Y3DP EHPK 3PXP" />
					<div className="grid justify-center gap-1.5">
						<InputOTP maxLength={6} value={code} onChange={setCode} aria-label="6-digit code">
							<InputOTPGroup>
								{[0, 1, 2, 3, 4, 5].map((i) => (
									<InputOTPSlot key={i} index={i} />
								))}
							</InputOTPGroup>
						</InputOTP>
					</div>
					<DialogFooter>
						<Button variant="outline" onClick={() => setSetup(false)}>
							Cancel
						</Button>
						<Button
							disabled={code.length !== 6}
							onClick={() => {
								setTwo((t) => ({ ...t, app: true, codesLeft: 10 }))
								setMine(true)
								setSetup(false)
								setCode('')
								toast.success('Two-step sign-in is on. Keep your recovery codes somewhere safe.')
							}}
						>
							Turn on
						</Button>
					</DialogFooter>
				</DialogContent>
			</Dialog>
			<Confirm
				open={turnOff}
				onOpenChange={setTurnOff}
				title="Turn off two-step sign-in?"
				desc="Your account is then protected by your password only. Workspaces that require two-step sign-in ask you to set it up again at next sign-in."
				action="Turn off"
				onConfirm={() => {
					setTwo((t) => ({ ...t, app: false }))
					setMine(false)
					toast('Two-step sign-in is off.')
				}}
			/>
			<Confirm
				open={!!removing}
				onOpenChange={(o) => !o && setRemoving(null)}
				title="Remove this passkey?"
				desc={`${removing ?? ''}. You can no longer sign in with it.`}
				action="Remove passkey"
				onConfirm={() => {
					const p = removing
					setTwo((t) => ({ ...t, passkeys: t.passkeys.filter((x) => x !== p) }))
					toast('Passkey removed.')
				}}
			/>
			<Dialog open={codes} onOpenChange={setCodes}>
				<DialogContent className="sm:max-w-md">
					<DialogHeader>
						<DialogTitle>New recovery codes</DialogTitle>
						<DialogDescription>Your old codes no longer work. Save these now; they are shown only once.</DialogDescription>
					</DialogHeader>
					{codes && <Code text={CODES.join('\n')} className="columns-2" />}
					<DialogFooter>
						<Button
							onClick={() => {
								setTwo((t) => ({ ...t, codesLeft: 10 }))
								setCodes(false)
							}}
						>
							I saved them
						</Button>
					</DialogFooter>
				</DialogContent>
			</Dialog>
		</div>
	)
}

function Notifications() {
	return (
		<div className="space-y-5">
			<ChannelsPanel
				actions={
					<Button size="sm" variant="ghost" nativeButton={false} render={<a href="#/alerts?tab=rules" />}>
						Alert rules
					</Button>
				}
			/>
			<Panel title="What you get yourself" hint="These are for your account only. Workspace alerts follow the rules and channels above.">
				<Fields>
					<Field label="An approval waits for you">
						<Toggle initial label="Email me when an approval waits" on="You get an email when an approval waits." off="No email for approvals." />
					</Field>
					<Field label="A deploy you started fails">
						<Toggle initial label="Email me when my deploy fails" on="You get an email when your deploy fails." off="No email for failed deploys." />
					</Field>
					<Field label="Weekly report">
						<Toggle initial label="Weekly report by email" on="Weekly report by email, on Mondays." off="No weekly report email." />
					</Field>
				</Fields>
			</Panel>
		</div>
	)
}

/* ---------- Page ---------- */

export function SettingsPage() {
	const { route, go, workspaces, meta } = useApp()
	const multiWs = workspaces.length > 1
	let tab = route.q.tab || 'general'
	let sub = route.q.s
	if (SUBS.includes(tab)) {
		sub = tab
		tab = 'integrations'
	}
	if (tab === 'people' && !multiWs) tab = 'members'
	const G = groups(multiWs)
	const items = G.flatMap(([, i]) => i)
	const activeKey = tab === 'integrations' ? `integrations:${SUBS.includes(sub ?? '') ? sub : 'git'}` : tab
	const current = items.find((i) => i[0] === activeKey) ?? items[0]
	const known = items.some((i) => i[0] === activeKey) || tab === 'integrations'

	useEffect(() => {
		if (tab === 'integrations' && sub) document.getElementById(`s-${sub}`)?.scrollIntoView({ behavior: 'smooth', block: 'start' })
	}, [tab, sub])

	const view = route.q.view === 'people' ? 'people' : 'members'
	const body = (() => {
		switch (known ? tab : 'general') {
			case 'members':
				if (meta.role !== 'Owner' && meta.role !== 'Admin')
					return (
						<Panel>
							<EmptyState icon="ph-lock-simple" title="Only owners and admins manage members" text={`You are a ${meta.role} in ${meta.name}. Ask an owner to change roles or invite people.`} />
						</Panel>
					)
				return multiWs ? (
					<MembersSettings />
				) : (
					<>
						<RouteTabs
							value={view}
							href={(k) => `#/settings?tab=members${k === 'people' ? '&view=people' : ''}`}
							items={[
								['members', 'Members'],
								['people', 'People'],
							]}
						/>
						{view === 'people' ? <PeopleSettings /> : <MembersSettings />}
					</>
				)
			case 'people':
				return <PeopleSettings />
			case 'tokens':
				return <TokensSettings />
			case 'usage':
				return <Usage />
			case 'integrations':
				return <IntegrationsSettings />
			case 'notifications':
				return <Notifications />
			case 'control':
				return <ControlSettings />
			case 'updates':
				return <Updates />
			case 'security':
				return <Security />
			case 'retention':
				return <Retention />
			case 'profile':
				return <Profile />
			case 'two-step':
				return <TwoStep />
			default:
				return <General />
		}
	})()
	const heading = tab === 'integrations' ? 'Integrations' : (known ? current : items[0])[1]

	return (
		<>
			<PageHeader title="Settings" desc="Grouped by what they affect. Settings for a single service live on that service's page." />
			<div className="grid gap-6 lg:grid-cols-[220px_1fr]">
				<nav aria-label="Settings sections">
					<div className="lg:hidden">
						<Pick
							label="Settings section"
							value={activeKey}
							onChange={(k) => go(items.find((i) => i[0] === k)?.[2] ?? '#/settings')}
							options={G.flatMap(([g, i]) => i.map(([k, l]) => [k, `${g}: ${l}`] as [string, string]))}
							className="w-full"
						/>
					</div>
					<div className="sticky top-20 hidden space-y-4 lg:block">
						{G.map(([g, list]) => (
							<div key={g}>
								<p className="mb-1 px-2 text-[11px] font-medium tracking-wide text-muted-foreground uppercase">{g}</p>
								{list.map(([k, l, href]) => (
									<a
										key={k}
										href={href}
										aria-current={k === activeKey ? 'page' : undefined}
										className={cn('flex items-center justify-between rounded-md px-2 py-1.5 text-[13px]', k === activeKey ? 'bg-muted font-medium' : 'text-muted-foreground hover:bg-muted/60 hover:text-foreground')}
									>
										{l}
										{k === 'people' && <Tag>Instance</Tag>}
									</a>
								))}
							</div>
						))}
					</div>
				</nav>
				<div className="min-w-0">
					<h2 className="mb-3 text-lg font-semibold">{heading}</h2>
					{body}
				</div>
			</div>
		</>
	)
}

