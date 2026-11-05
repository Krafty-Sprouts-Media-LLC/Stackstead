// Add server: a name first, then one command to run as root on the machine
// (single use, expires in 1 hour). The server is listed straight away as
// "Waiting for helper" and turns Online when its helper calls in. Also used to
// show the command again for a server whose helper never connected.
import { CopyIcon, LoaderCircleIcon } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group'
import { Separator } from '@/components/ui/separator'
import { cn } from '@/lib/utils'
import { Hint } from '../../components/kit'
import type { Server } from '../../data/types'
import { useApp } from '../../state'
import { Choice, copy, installCommand, joinCode } from './common'

export const SUPPORTED = 'Ubuntu 26.04 or 24.04, Debian 13 or 12'

/** A server record for a machine whose helper has not called in yet. */
function waitingServer(name: string, extra: Partial<Server> = {}): Server {
	return {
		id: name,
		name,
		label: '',
		provider: '',
		region: '',
		plan: '',
		vcpu: 0,
		ram: 0,
		diskGb: 0,
		os: '',
		docker: '',
		ip: '',
		ipv6: '',
		role: 'Apps',
		cpu: 0,
		mem: 0,
		disk: 0,
		load: [0, 0, 0],
		uptime: '',
		agent: '',
		seen: 'never',
		status: 'waiting',
		containers: 0,
		net: '',
		...extra,
	}
}

export function AddServerDialog({ open, onOpenChange, server }: { open: boolean; onOpenChange: (o: boolean) => void; server?: Server }) {
	return (
		<Dialog open={open} onOpenChange={onOpenChange}>
			<DialogContent className="sm:max-w-2xl">{open && <AddServer close={() => onOpenChange(false)} server={server} />}</DialogContent>
		</Dialog>
	)
}

function Command({ name, code }: { name: string; code: string }) {
	const cmd = installCommand(code)
	return (
		<div>
			<p className="text-[13px] font-medium">Run this on {name} as root</p>
			<Hint>It checks the system, installs Docker if missing and the Stackstead helper, then the server calls in by itself. No ports or SSH passwords are shared.</Hint>
			<div className="relative mt-2">
				<pre className="overflow-x-auto rounded-md bg-zinc-950 p-3 pr-20 font-mono text-[12px] leading-relaxed whitespace-pre-wrap break-all text-zinc-200">{cmd}</pre>
				<Button size="xs" variant="secondary" className="absolute top-2 right-2" onClick={() => copy(cmd)}>
					<CopyIcon data-icon="inline-start" />
					Copy
				</Button>
			</div>
			<ul className="mt-2 space-y-0.5 text-[12px] text-muted-foreground">
				<li>Single use: the join code {code} works once, then it is spent.</li>
				<li>Expires in 1 hour. Close this and come back for a new one any time.</li>
				<li>Supported systems: {SUPPORTED}.</li>
			</ul>
			<div className="mt-3 flex items-center gap-2 text-[13px] text-muted-foreground" aria-live="polite">
				<LoaderCircleIcon className="size-4 animate-spin text-cobalt-500" aria-hidden />
				Waiting for {name} to call in.
			</div>
		</div>
	)
}

function AddServer({ close, server }: { close: () => void; server?: Server }) {
	const { ws, update, go } = useApp()
	const [code] = useState(joinCode)
	const [step, setStep] = useState<'name' | 'command'>(server ? 'command' : 'name')
	const [name, setName] = useState(server?.name ?? '')
	const [how, setHow] = useState<'own' | 'provider'>('own')
	const [provider, setProvider] = useState('Hetzner Cloud')
	const [region, setRegion] = useState('Falkenstein')
	const [size, setSize] = useState('CPX21: 3 vCPU, 4 GB')
	const taken = !server && ws.servers.some((s) => s.id === name)
	const valid = /^[a-z0-9][a-z0-9-]{0,30}$/.test(name) && !taken

	const next = () => {
		if (!valid) return
		if (how === 'provider') {
			update((w) => {
				w.servers.push(waitingServer(name, { provider: provider.replace(' Cloud', ''), region, plan: size.split(':')[0] }))
				w.activity.unshift({ t: 'now', day: 'Today', actor: 'user', who: 'Kingsley', what: `created a server at ${provider}`, target: name })
			})
			toast(`Creating ${name} at ${provider}. Ready in about 90 seconds; it joins by itself.`)
			close()
			return
		}
		update((w) => {
			w.servers.push(waitingServer(name))
			w.activity.unshift({ t: 'now', day: 'Today', actor: 'user', who: 'Kingsley', what: 'added a server (waiting for its helper)', target: name })
		})
		setStep('command')
	}

	if (step === 'command')
		return (
			<>
				<DialogHeader>
					<DialogTitle>{server ? `Install command for ${server.name}` : `Connect ${name}`}</DialogTitle>
					<DialogDescription>
						{server ? 'A new join code. Any earlier command for this server stops working.' : `${name} is listed under Servers as Waiting for helper until it calls in.`}
					</DialogDescription>
				</DialogHeader>
				<Command name={name} code={code} />
				<DialogFooter>
					<Button variant="ghost" onClick={close}>
						Close
					</Button>
					{!server && (
						<Button
							onClick={() => {
								close()
								go(`#/server/${name}`)
							}}
						>
							Open {name}
						</Button>
					)}
				</DialogFooter>
			</>
		)

	return (
		<>
			<DialogHeader>
				<DialogTitle>Add a server</DialogTitle>
				<DialogDescription>Any Ubuntu or Debian server works, from any provider or your own hardware.</DialogDescription>
			</DialogHeader>
			<form
				className="space-y-4 text-[13px]"
				onSubmit={(e) => {
					e.preventDefault()
					next()
				}}
			>
				<div>
					<label htmlFor="srv-name" className="mb-1 block font-medium">
						Name
					</label>
					<Input id="srv-name" autoFocus value={name} onChange={(e) => setName(e.target.value.toLowerCase().replace(/\s+/g, '-'))} placeholder="app-02" className="font-mono" autoComplete="off" aria-invalid={taken || undefined} />
					{taken ? (
						<p className="mt-1 text-[12px] text-destructive">A server called {name} already exists.</p>
					) : (
						<Hint className="mt-1">Lowercase letters, numbers and hyphens. Shown in the dashboard; the machine's own hostname is not changed.</Hint>
					)}
				</div>
				<RadioGroup value={how} onValueChange={(v) => setHow(v as 'own' | 'provider')} aria-label="How to add the server">
					<label className={cn('flex cursor-pointer gap-3 rounded-lg border p-3', how === 'own' && 'border-foreground')}>
						<RadioGroupItem value="own" className="mt-0.5" />
						<span>
							<span className="block font-semibold">Connect a server you already have</span>
							<span className="text-[12px] text-muted-foreground">Next, you get one command to run as root. Supported systems: {SUPPORTED}.</span>
						</span>
					</label>
					<label className={cn('flex cursor-pointer gap-3 rounded-lg border p-3', how === 'provider' && 'border-foreground')}>
						<RadioGroupItem value="provider" className="mt-0.5" />
						<span>
							<span className="block font-semibold">Create a new server with your provider account</span>
							<span className="text-[12px] text-muted-foreground">Uses the provider API key you added in Settings. The server is created in your account and billed by the provider.</span>
						</span>
					</label>
				</RadioGroup>
				{how === 'provider' && (
					<>
						<Separator />
						<div className="grid gap-2 sm:grid-cols-3">
							<Choice label="Provider" value={provider} onChange={setProvider} options={['Hetzner Cloud', 'DigitalOcean', 'Vultr']} />
							<Choice label="Region" value={region} onChange={setRegion} options={['Falkenstein', 'Helsinki', 'Ashburn']} />
							<Choice label="Size" value={size} onChange={setSize} options={['CPX21: 3 vCPU, 4 GB', 'CPX31: 4 vCPU, 8 GB', 'CPX41: 8 vCPU, 16 GB']} />
						</div>
					</>
				)}
			</form>
			<DialogFooter>
				<Button variant="ghost" onClick={close}>
					Cancel
				</Button>
				<Button disabled={!valid} onClick={next}>
					{how === 'provider' ? 'Create server' : 'Get install command'}
				</Button>
			</DialogFooter>
		</>
	)
}
