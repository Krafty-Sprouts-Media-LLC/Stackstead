// Settings, Control server (Phase 2): "Apps on this machine". Off, the machine
// runs only the control server. On, apps run beside it and Stackstead's web
// proxy (Caddy) takes ports 80 and 443 and passes the dashboard through.
// Turning it on happens on the machine itself, with the install script.
import { useCallback, useRef, useState } from 'react'
import { toast } from 'sonner'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { A, Status } from '../../components/kit'
import { StepRunner } from '../../components/steps'
import { useApp } from '../../state'
import { useAppsOnControl } from './store'
import { Code, Field } from './ui'

const COMMAND = 'sudo sh install-control.sh --upgrade --enable-apps'

export function AppsOnControlField() {
	const { ws, update } = useApp()
	const [state, setState] = useAppsOnControl()
	const [open, setOpen] = useState(false)
	const [running, setRunning] = useState(false)
	const [notAdded, setNotAdded] = useState(false)
	const done = useRef(false)
	const name = ws.control.name
	const inServers = ws.servers.some((s) => s.name === name || s.id === name)

	const onDone = useCallback(() => {
		if (done.current) return
		done.current = true
		setState(() => ({ on: true }))
		update((w) => {
			w.activity.unshift({ t: 'now', day: 'Today', actor: 'system', who: name, what: 'turned on apps on the control server; the web proxy now serves ports 80 and 443', target: 'control' })
		})
		setRunning(false)
		setOpen(false)
		toast.success(`Apps can now run on ${name}. The dashboard answers through the web proxy.`)
	}, [name, setState, update])

	return (
		<Field
			label="Apps on this machine"
			help="Useful on a single small server. With it on, apps share this machine's CPU and memory with the control server."
		>
			{state.on ? (
				<div className="space-y-1">
					<Status tone="ok">On</Status>
					<p className="text-muted-foreground">On: apps run beside the control server; Stackstead's web proxy (Caddy) serves ports 80 and 443 and passes the dashboard through.</p>
				</div>
			) : (
				<div className="space-y-2">
					<span className="flex flex-wrap items-center gap-2">
						<Status tone="idle">Off</Status>
						<Button size="sm" variant="outline" onClick={() => setOpen(true)}>
							How to turn it on
						</Button>
					</span>
					<p className="text-muted-foreground">Off: this machine runs only the control server.</p>
				</div>
			)}
			<Dialog
				open={open}
				onOpenChange={(o) => {
					if (running) return
					setOpen(o)
					if (!o) setNotAdded(false)
				}}
			>
				<DialogContent className="sm:max-w-lg">
					<DialogHeader>
						<DialogTitle>Run apps on {name}</DialogTitle>
						<DialogDescription>This is done on the machine itself, as root. The dashboard cannot do it for you, because it moves the ports the dashboard is served on.</DialogDescription>
					</DialogHeader>
					<ol className="space-y-3 text-[13px]">
						<li>
							<p className="font-medium">1. Add this machine in Servers first</p>
							<p className="mt-0.5 flex flex-wrap items-center gap-2 text-muted-foreground">
								{inServers ? (
									<Status tone="ok">{name} is in Servers</Status>
								) : (
									<>
										<Status tone="warn">Not in Servers yet</Status>
										<A to="#/servers">Add {name} in Servers</A>
									</>
								)}
							</p>
						</li>
						<li>
							<p className="font-medium">2. Then run, on {name}:</p>
							<div className="mt-1.5">
								<Code text={COMMAND} />
							</div>
						</li>
					</ol>
					<p className="text-[13px] text-muted-foreground">
						The dashboard may be unreachable for up to a minute while the ports change hands; if it does not answer through the proxy within 90 seconds, the old setup comes back by itself.
					</p>
					{notAdded && (
						<Alert variant="destructive">
							<AlertTitle>{name} is not in Servers yet.</AlertTitle>
							<AlertDescription>The script stops before changing anything. Add this machine in Servers first, then run the command again.</AlertDescription>
						</Alert>
					)}
					{running && (
						<div className="rounded-md border p-3">
							<StepRunner
								steps={[`Checking that ${name} is in Servers`, "Starting Stackstead's web proxy (Caddy)", 'Handing ports 80 and 443 to the proxy', 'Checking the dashboard answers through the proxy', 'Apps on this machine: on']}
								onDone={onDone}
							/>
						</div>
					)}
					<DialogFooter>
						<Button variant="outline" disabled={running} onClick={() => setOpen(false)}>
							Close
						</Button>
						<Button
							disabled={running}
							onClick={() => {
								if (!inServers) return setNotAdded(true)
								setNotAdded(false)
								done.current = false
								setRunning(true)
							}}
						>
							Show what happens when I run it
						</Button>
					</DialogFooter>
				</DialogContent>
			</Dialog>
		</Field>
	)
}
