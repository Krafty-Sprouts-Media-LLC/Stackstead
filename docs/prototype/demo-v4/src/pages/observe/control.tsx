// Settings, Control server: the machine Stackstead runs on, its backup, the
// dashboard address and HTTPS, and "Use your own domain" with a DNS check.
import { CopyIcon, RotateCwIcon } from 'lucide-react'
import { type FormEvent, useCallback, useRef, useState } from 'react'
import { toast } from 'sonner'
import { Alert, AlertAction, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Panel, Status } from '../../components/kit'
import { StepRunner } from '../../components/steps'
import { useApp } from '../../state'
import { AppsOnControlField } from './apps-on-control'
import { CONTROL_IP, SSLIP, useControl } from './store'
import { copy, Field, Fields } from './ui'

const OTHER_IP = '203.0.113.9'

function OwnDomain() {
	const [control, setControl] = useControl()
	const [domain, setDomain] = useState('')
	const [fail, setFail] = useState<string | null>(null)
	const [running, setRunning] = useState<string | null>(null)
	const tries = useRef<Record<string, number>>({})
	const done = useRef(false)

	const check = (e?: FormEvent) => {
		e?.preventDefault()
		const d = domain.trim().toLowerCase().replace(/^https?:\/\//, '').replace(/\/.*$/, '')
		if (!/^[a-z0-9-]+(\.[a-z0-9-]+)+$/.test(d)) return void toast.error('Enter a domain like panel.example.com.')
		if (`https://${d}` === control.address) return void toast('That is already the dashboard address.')
		const n = (tries.current[d] = (tries.current[d] ?? 0) + 1)
		if (n === 1) {
			setFail(d)
			return
		}
		setFail(null)
		done.current = false
		setRunning(d)
	}

	const onDone = useCallback(() => {
		if (done.current || !running) return
		done.current = true
		const d = running
		setControl((c) => ({ address: `https://${d}`, https: 'public', previous: c.address }))
		setRunning(null)
		setDomain('')
		toast.success(`The dashboard now lives at https://${d}. The old address redirects there.`)
	}, [running, setControl])

	return (
		<div className="space-y-3">
			<form onSubmit={check} className="flex flex-wrap gap-2">
				<Input value={domain} onChange={(e) => setDomain(e.target.value)} placeholder="panel.example.com" aria-label="Your own domain" className="h-8 max-w-xs font-mono text-[13px]" disabled={!!running} />
				<Button type="submit" size="sm" className="h-8" disabled={!domain.trim() || !!running}>
					Check DNS and switch
				</Button>
			</form>
			{fail && (
				<Alert variant="destructive">
					<AlertTitle>
						{fail} points to {OTHER_IP}, not this server ({CONTROL_IP}).
					</AlertTitle>
					<AlertDescription>
						Add an A record for {fail} pointing to {CONTROL_IP}, then try again.
					</AlertDescription>
					<AlertAction>
						<Button size="sm" variant="outline" onClick={() => check()}>
							<RotateCwIcon data-icon="inline-start" />
							Try again
						</Button>
					</AlertAction>
				</Alert>
			)}
			{running && (
				<div className="rounded-md border p-3">
					<StepRunner
						steps={[`Looking up ${running}: points to ${CONTROL_IP}`, "Requesting a public certificate from Let's Encrypt", 'Certificate issued, valid for 90 days, renews automatically', `Switching the dashboard to https://${running}`, `Redirecting ${control.address} to the new address`]}
						onDone={onDone}
					/>
				</div>
			)}
		</div>
	)
}

export function ControlSettings() {
	const { ws } = useApp()
	const [control, setControl] = useControl()
	const c = ws.control
	const [builds, setBuilds] = useState('2')
	return (
		<div className="space-y-5">
			<Panel title="Dashboard address and HTTPS" hint="Where you and your team open Stackstead. It works straight after install, before you own a domain.">
				<Fields>
					<Field label="Dashboard address">
						<div className="flex flex-wrap items-center gap-2">
							<a href={control.address} target="_blank" rel="noreferrer" className="font-mono underline decoration-border underline-offset-2 hover:decoration-foreground">
								{control.address}
							</a>
							<Button size="icon-xs" variant="ghost" aria-label="Copy the dashboard address" onClick={() => copy(control.address)}>
								<CopyIcon />
							</Button>
						</div>
						{control.previous && (
							<p className="mt-1 text-[12px] text-muted-foreground">
								The old address <span className="font-mono">{control.previous}</span> keeps working and redirects here.
							</p>
						)}
					</Field>
					<Field
						label="HTTPS"
						help="Without port 80 open to the internet, a public certificate cannot be issued. The dashboard then uses a private certificate until port 80 is reachable, and browsers warn once."
					>
						{control.https === 'public' ? (
							<span className="flex flex-wrap items-center gap-2">
								<Status tone="ok">Public certificate</Status>
								<span className="text-[12px] text-muted-foreground">Let's Encrypt, renews automatically</span>
							</span>
						) : (
							<span className="flex flex-wrap items-center gap-2">
								<Status tone="warn">Private certificate until port 80 is reachable</Status>
								<Button
									size="sm"
									variant="outline"
									onClick={() => {
										setControl((x) => ({ ...x, https: 'public' }))
										toast.success('Port 80 is reachable. A public certificate was issued.')
									}}
								>
									Check again
								</Button>
							</span>
						)}
					</Field>
					<Field
						label="Use your own domain"
						help={`Point an A record for your domain to ${CONTROL_IP} first. Stackstead checks it, gets a certificate and switches over. The current address keeps working and redirects.`}
					>
						<OwnDomain />
						{control.address !== SSLIP && (
							<Button
								size="sm"
								variant="ghost"
								className="mt-2"
								onClick={() => {
									setControl(() => ({ address: SSLIP, https: 'public', previous: null }))
									toast('Back on the IP-based address.')
								}}
							>
								Go back to {SSLIP.replace('https://', '')}
							</Button>
						)}
					</Field>
				</Fields>
			</Panel>

			<Panel title="Control server">
				<Fields>
					<Field label="Server">
						{c.name}, {c.provider} {c.region}, {c.spec}
						<span className="ml-1 font-mono text-[12px] text-muted-foreground">{CONTROL_IP}</span>
					</Field>
					<Field label="Version">{c.version}</Field>
					<Field label="Database">{c.db}</Field>
					<Field label="Running for">{c.uptime}</Field>
					<Field label="Backup" help="If this server is lost, install Stackstead on a new one and restore from this backup. Your apps keep running in the meantime.">
						<span className="flex flex-wrap items-center gap-2">
							<Status tone="ok">Hourly</Status>
							<span className="text-[12px] text-muted-foreground">{c.backup}</span>
						</span>
					</Field>
					<Field label="Usage">
						<span className="text-muted-foreground">
							CPU {c.cpu}%, memory {c.mem}%, disk {c.disk}%
						</span>
					</Field>
					<AppsOnControlField />
					<Field label="Build concurrency" help="How many builds run at once across all build servers.">
						<Input value={builds} onChange={(e) => setBuilds(e.target.value.replace(/\D/g, '').slice(0, 2))} onBlur={() => toast(`Up to ${builds || 1} builds run at once.`)} className="h-8 w-20 text-[13px]" aria-label="Build concurrency" />
					</Field>
				</Fields>
			</Panel>
		</div>
	)
}
