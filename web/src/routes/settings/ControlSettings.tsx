// Settings, Platform, Control server (instance admins): where people open the
// dashboard, how HTTPS works, and "Use your own domain", which checks DNS,
// gets a certificate and switches over. Older addresses keep working and
// redirect. From the approved design (demo v4 pages/observe/control.tsx).
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { CopyIcon, RotateCwIcon } from 'lucide-react'
import { type ReactNode, useState } from 'react'
import { toast } from 'sonner'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { Panel, Status } from '@/components/kit'
import { Alert, AlertAction, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import { Spinner } from '@/components/ui/spinner'
import { copy } from '../servers/AddServerDialog'

/** GET /api/v1/admin/control. */
export type ControlInfo = {
	primary: string
	hosts: string[]
	publicUrl: string
	tls: 'auto' | 'internal' | 'off'
}

const controlQuery = {
	queryKey: ['admin', 'control'],
	queryFn: () => api<ControlInfo>('/api/v1/admin/control'),
}

/** True for the free addresses made from the server's IP (sslip.io and the like). */
export function isIPAddress(host: string): boolean {
	return /^\d{1,3}(-\d{1,3}){3}\./.test(host)
}

const HTTPS: Record<ControlInfo['tls'], [tone: 'ok' | 'idle', word: string, text: string]> = {
	auto: [
		'ok',
		'Automatic',
		"A free public certificate from Let's Encrypt, renewed by itself. Until it is issued (port 80 must be open to the internet), a private certificate is used and browsers warn once.",
	],
	internal: [
		'idle',
		'Private certificate',
		"Browsers warn until they trust this server's own certificate authority. Use this when the dashboard is not reachable from the internet.",
	],
	off: [
		'idle',
		'Off',
		'The dashboard is served over plain HTTP, usually because a proxy in front of it handles HTTPS.',
	],
}

function Row({ label, help, children }: { label: string; help?: ReactNode; children: ReactNode }) {
	return (
		<div className="grid gap-1.5 py-3 text-[13px] first:pt-0 last:pb-0 sm:grid-cols-[200px_1fr]">
			<div>
				<p className="font-medium">{label}</p>
			</div>
			<div className="min-w-0">
				{children}
				{help && <p className="mt-1 text-[12px] leading-relaxed text-muted-foreground">{help}</p>}
			</div>
		</div>
	)
}

/** The section. */
export function ControlSettings() {
	const control = useQuery(controlQuery)
	if (control.isPending)
		return (
			<Panel>
				<div className="space-y-2" role="status" aria-label="Loading">
					<Skeleton className="h-6 w-1/2" />
					<Skeleton className="h-6 w-2/3" />
				</div>
			</Panel>
		)
	if (control.isError)
		return (
			<Panel>
				<div className="space-y-3">
					<FormError>{control.error.message}</FormError>
					<Button size="sm" variant="outline" onClick={() => control.refetch()}>
						Try again
					</Button>
				</div>
			</Panel>
		)
	const c = control.data
	const others = c.hosts.filter((h) => h !== c.primary)
	const ipHost = c.hosts.find(isIPAddress)
	const [tone, word, text] = HTTPS[c.tls]
	return (
		<Panel
			title="Dashboard address and HTTPS"
			hint="Where you and your team open Stackstead. It works straight after install, before you own a domain."
		>
			<div className="divide-y">
				<Row label="Dashboard address">
					<div className="flex flex-wrap items-center gap-2">
						<a
							href={c.publicUrl}
							className="font-mono break-all underline decoration-border underline-offset-2 hover:decoration-foreground"
						>
							{c.publicUrl}
						</a>
						<Button
							size="icon-xs"
							variant="ghost"
							aria-label="Copy the dashboard address"
							onClick={() => copy(c.publicUrl)}
						>
							<CopyIcon />
						</Button>
					</div>
					{others.length > 0 && (
						<p className="mt-1 text-[12px] text-muted-foreground">
							{others.length === 1 ? 'The old address' : 'Older addresses'}{' '}
							{others.map((h, i) => (
								<span key={h}>
									{i > 0 && ', '}
									<span className="font-mono">{h}</span>
								</span>
							))}{' '}
							{others.length === 1 ? 'keeps' : 'keep'} working and redirect{others.length === 1 ? 's' : ''}{' '}
							here.
						</p>
					)}
				</Row>
				<Row label="HTTPS" help={text}>
					<Status tone={tone}>{word}</Status>
				</Row>
				<Row
					label="Use your own domain"
					help="Point an A record for your domain to this server first. Stackstead checks it, gets a certificate and switches over. The current address keeps working and redirects."
				>
					<OwnDomain c={c} />
					{ipHost && ipHost !== c.primary && <GoBack host={ipHost} />}
				</Row>
			</div>
		</Panel>
	)
}

/** Sends the switch request: DNS check, certificate, then the new address. */
function useSetAddress() {
	const qc = useQueryClient()
	return useMutation({
		mutationFn: (host: string) =>
			api<{ primary: string; publicUrl: string }>('/api/v1/admin/control/address', {
				method: 'POST',
				body: { host },
			}),
		onSuccess: async (r) => {
			await qc.invalidateQueries({ queryKey: controlQuery.queryKey })
			toast.success(`The dashboard now lives at ${r.publicUrl}. The old address redirects there.`)
		},
	})
}

function OwnDomain({ c }: { c: ControlInfo }) {
	const [domain, setDomain] = useState('')
	const set = useSetAddress()
	const host = domain
		.trim()
		.toLowerCase()
		.replace(/^https?:\/\//, '')
		.replace(/\/.*$/, '')
	const submit = () => {
		if (host) set.mutate(host)
	}
	return (
		<div className="space-y-3">
			<form
				onSubmit={(e) => {
					e.preventDefault()
					submit()
				}}
				className="flex flex-wrap gap-2"
			>
				<Input
					value={domain}
					onChange={(e) => {
						setDomain(e.target.value)
						if (set.isError) set.reset()
					}}
					placeholder="panel.example.com"
					aria-label="Your own domain"
					className="h-8 max-w-xs font-mono text-[13px]"
					disabled={set.isPending}
				/>
				<Button
					type="submit"
					size="sm"
					className="h-8"
					disabled={!host || set.isPending || host === c.primary}
				>
					{set.isPending && <Spinner data-icon="inline-start" />}
					Check DNS and switch
				</Button>
			</form>
			{set.isPending && (
				<p className="text-[13px] text-muted-foreground" aria-live="polite">
					Checking that {host} points here, then getting its certificate. This can take up to a minute.
				</p>
			)}
			{set.isError && (
				<Alert variant="destructive">
					<AlertTitle>Could not switch to {host}</AlertTitle>
					<AlertDescription>{set.error.message}</AlertDescription>
					<AlertAction>
						<Button size="sm" variant="outline" onClick={submit}>
							<RotateCwIcon data-icon="inline-start" />
							Try again
						</Button>
					</AlertAction>
				</Alert>
			)}
			{set.isSuccess && (
				<p className="text-[13px]" aria-live="polite">
					<Status tone="ok">Switched</Status>{' '}
					<a
						href={set.data.publicUrl}
						className="font-medium underline decoration-border underline-offset-2 hover:decoration-foreground"
					>
						Open {set.data.publicUrl}
					</a>
				</p>
			)}
		</div>
	)
}

function GoBack({ host }: { host: string }) {
	const set = useSetAddress()
	return (
		<div className="mt-2">
			<Button size="sm" variant="ghost" disabled={set.isPending} onClick={() => set.mutate(host)}>
				{set.isPending && <Spinner data-icon="inline-start" />}
				Go back to {host}
			</Button>
			{set.isError && <FormError>{set.error.message}</FormError>}
		</div>
	)
}
