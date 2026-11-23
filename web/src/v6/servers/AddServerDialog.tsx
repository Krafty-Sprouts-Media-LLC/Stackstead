// Add server (v6): a name first, then one command to run as root on the machine
// (single use, expires in 1 hour). The dialog watches the servers list and
// says "Connected" when a server with that name calls in.
import { useMutation, useQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { CheckIcon, CopyIcon, LoaderCircleIcon } from 'lucide-react'
import { useState } from 'react'
import { api } from '@/api/client'
import type { JoinCode, Server } from '@/api/types'
import { FormError } from '@/auth/layout'
import { Button } from '@/components/ui/button'
import {
	Dialog,
	DialogContent,
	DialogDescription,
	DialogFooter,
	DialogHeader,
	DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Spinner } from '@/components/ui/spinner'
import { serversQuery } from '@/routes/servers/queries'
import { copy } from '../copy'
import { StateWord } from '../state'

/** The systems the install script accepts (internal/install). */
export const SUPPORTED = 'Ubuntu 26.04 or 24.04, Debian 13 or 12'

const NAME = /^[a-z0-9][a-z0-9-]{0,30}$/

/** The dialog. name pre-fills it, for showing a new command for a known server. */
export function AddServerDialog({
	ws,
	open,
	onOpenChange,
	name,
}: {
	ws: string
	open: boolean
	onOpenChange: (o: boolean) => void
	name?: string
}) {
	return (
		<Dialog open={open} onOpenChange={onOpenChange}>
			<DialogContent className="sm:max-w-2xl">
				{open && <AddServer ws={ws} initialName={name} close={() => onOpenChange(false)} />}
			</DialogContent>
		</Dialog>
	)
}

function AddServer({ ws, initialName = '', close }: { ws: string; initialName?: string; close: () => void }) {
	const navigate = useNavigate()
	const [name, setName] = useState(initialName)
	const create = useMutation({
		// Note which servers already exist first: names are not unique, so only a
		// server that appears after this command counts as the one that called in.
		mutationFn: async (n: string) => {
			const before = await api<{ servers: Server[] }>(`/api/v1/workspaces/${ws}/servers`)
			const code = await api<JoinCode>(`/api/v1/workspaces/${ws}/servers/join-codes`, {
				method: 'POST',
				body: { name: n },
			})
			return { ...code, before: new Set(before.servers.map((s) => s.id)) }
		},
	})
	// While the command is showing, check every 3 s whether the server called in.
	const servers = useQuery({ ...serversQuery(ws), refetchInterval: create.data ? 3_000 : false })
	const joined = create.data
		? servers.data?.find((s) => s.name === name && !create.data.before.has(s.id))
		: undefined
	const valid = NAME.test(name)

	if (create.data) {
		const { command, code, expiresAt } = create.data
		const until = new Date(expiresAt).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
		return (
			<>
				<DialogHeader>
					<DialogTitle>Connect {name}</DialogTitle>
					<DialogDescription>
						Run this command on the machine. {name} appears under Servers when it calls in.
					</DialogDescription>
				</DialogHeader>
				<div>
					<p className="text-ui font-medium break-all">Run this on {name} as root</p>
					<p className="text-note text-ink-3">
						It checks the system and installs the Stackstead helper, then the server calls in by itself. No
						ports or SSH passwords are shared.
					</p>
					<div className="relative mt-2 min-w-0">
						<pre className="overflow-x-auto rounded-lg bg-term p-3 pr-20 font-mono text-note leading-relaxed break-all whitespace-pre-wrap text-term-ink">
							{command}
						</pre>
						<Button
							size="xs"
							variant="secondary"
							className="absolute top-2 right-2"
							onClick={() => copy(command)}
						>
							<CopyIcon data-icon="inline-start" />
							Copy
						</Button>
					</div>
					<ul className="mt-2 space-y-0.5 text-note text-ink-3">
						<li>Single use: the join code {code} works once, then it is spent.</li>
						<li>Works until {until}. Close this and come back for a new one any time.</li>
						<li>Supported systems: {SUPPORTED}.</li>
					</ul>
					<div className="mt-3 text-ui" aria-live="polite">
						{joined ? (
							<StateWord tone="ok" className="whitespace-normal">
								Connected. {name} called in.
							</StateWord>
						) : (
							<span className="flex items-center gap-2 text-ink-3">
								<LoaderCircleIcon className="size-4 animate-spin text-brand" aria-hidden />
								Waiting for {name} to call in.
							</span>
						)}
					</div>
				</div>
				<DialogFooter>
					<Button variant="ghost" onClick={close}>
						Close
					</Button>
					{joined && (
						<Button
							onClick={() => {
								close()
								navigate({ to: '/w/$ws/servers/$id', params: { ws, id: joined.id } })
							}}
						>
							<CheckIcon data-icon="inline-start" />
							Open {name}
						</Button>
					)}
				</DialogFooter>
			</>
		)
	}

	return (
		<>
			<DialogHeader>
				<DialogTitle>Add a server</DialogTitle>
				<DialogDescription>
					Any Ubuntu or Debian server works, from any provider or your own hardware.
				</DialogDescription>
			</DialogHeader>
			<form
				className="space-y-3 text-ui"
				onSubmit={(e) => {
					e.preventDefault()
					if (valid) create.mutate(name)
				}}
			>
				<div>
					<label htmlFor="srv-name" className="mb-1 block font-medium">
						Name
					</label>
					<Input
						id="srv-name"
						autoFocus
						value={name}
						onChange={(e) => setName(e.target.value.toLowerCase().replace(/\s+/g, '-'))}
						placeholder="app-02"
						className="font-mono"
						autoComplete="off"
					/>
					<p className="mt-1 text-note text-ink-3">
						Lowercase letters, numbers and hyphens. Shown in the dashboard; the machine's own hostname is not
						changed.
					</p>
				</div>
				<p className="text-ink-2">
					Next, you get one command to run as root. Supported systems: {SUPPORTED}.
				</p>
				<FormError>{create.error?.message}</FormError>
				<DialogFooter>
					<Button type="button" variant="ghost" onClick={close}>
						Cancel
					</Button>
					<Button type="submit" disabled={!valid || create.isPending}>
						{create.isPending && <Spinner data-icon="inline-start" />}
						Get install command
					</Button>
				</DialogFooter>
			</form>
		</>
	)
}
