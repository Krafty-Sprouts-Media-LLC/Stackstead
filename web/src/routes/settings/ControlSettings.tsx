// Settings, Platform, Control server (instance admins): where people open the
// dashboard, how HTTPS works, and "Use your own domain", which checks DNS,
// gets a certificate and switches over. Older addresses keep working and
// redirect. From the approved design (demo v4 pages/observe/control.tsx).
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { CopyIcon, RotateCwIcon } from 'lucide-react'
import { type ReactNode, useState } from 'react'
import { toast } from 'sonner'
import { api } from '@/api/client'
import { updatesQuery } from '@/api/updates'
import { FormError } from '@/auth/layout'
import { copy } from '@/components/copy'
import { Go } from '@/components/link'
import { Problem } from '@/components/problem'
import { Section } from '@/components/section'
import { StateWord } from '@/components/state'
import { Alert, AlertAction, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import { Spinner } from '@/components/ui/spinner'
import { LineRow } from '@/routes/settings/engine'
import { ipBased, RebuildReadiness } from '@/routes/settings/rebuild'
import { useCurrentWorkspace } from '@/workspace'

/** GET /api/v1/admin/control. */
export type ControlInfo = {
	primary: string
	hosts: string[]
	publicUrl: string
	tls: 'auto' | 'internal' | 'off'
	/** Where servers' helpers connect. It follows the dashboard address (#882). */
	helperUrl?: string
	/** Helper addresses from before a move: still valid for helpers that saved them. */
	helperOlderUrls?: string[]
}

export const controlQuery = {
	queryKey: ['admin', 'control'],
	queryFn: () => api<ControlInfo>('/api/v1/admin/control'),
}

/** True for the free addresses made from the server's IP (sslip.io and the like). */
export function isIPAddress(host: string): boolean {
	return /^\d{1,3}(-\d{1,3}){3}\./.test(host)
}

const HTTPS: Record<ControlInfo['tls'], [tone: 'ok' | 'off', word: string, text: string]> = {
	auto: [
		'ok',
		'Automatic',
		"A free public certificate from Let's Encrypt, renewed by itself. Until it is issued (port 80 must be open to the internet), a private certificate is used and browsers warn once.",
	],
	internal: [
		'off',
		'Private certificate',
		"Browsers warn until they trust this server's own certificate authority. Use this when the dashboard is not reachable from the internet.",
	],
	off: [
		'off',
		'Off',
		'The dashboard is served over plain HTTP, usually because a proxy in front of it handles HTTPS.',
	],
}

function Row({ label, help, children }: { label: string; help?: string; children: ReactNode }) {
	return (
		<LineRow label={label} tip={help} wrapValue>
			{children}
		</LineRow>
	)
}

const TITLE = 'Dashboard address and HTTPS'
const HINT =
	'Where you and your team open Stackstead. It works straight after install, before you own a domain.'

/** The section. */
export function ControlSettings() {
	const control = useQuery(controlQuery)
	const updates = useQuery(updatesQuery)
	const w = useCurrentWorkspace()
	if (control.isPending)
		return (
			<Section title={TITLE} hint={HINT}>
				<div className="space-y-2" role="status" aria-label="Loading">
					<Skeleton className="h-6 w-1/2" />
					<Skeleton className="h-6 w-2/3" />
				</div>
			</Section>
		)
	if (control.isError)
		return (
			<Section title={TITLE} hint={HINT}>
				<div className="space-y-3">
					<FormError>{control.error.message}</FormError>
					<Button size="sm" variant="outline" onClick={() => control.refetch()}>
						Try again
					</Button>
				</div>
			</Section>
		)
	const c = control.data
	const others = c.hosts.filter((h) => h !== c.primary)
	const [tone, word, text] = HTTPS[c.tls]
	return (
		<Section title={TITLE} hint={HINT}>
			<RebuildReadiness host={c.primary} />
			{updates.data?.sourceSet === false && (
				<Problem
					tone="warn"
					title="Updates need a source"
					cause="Stackstead needs a release bucket to download new versions."
				>
					<Go href={`/${w.id}/control/settings?sec=updates`} className="text-brand">
						Set the update source
					</Go>
				</Problem>
			)}
			<div>
				<Row label="Its address">
					<div className="grid min-w-0 gap-1">
						<div className="flex flex-wrap items-center gap-2">
							<a
								href={c.publicUrl}
								className="font-mono break-words underline decoration-line-strong underline-offset-2 hover:decoration-ink"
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
							<p className="mt-1 text-note text-ink-3">
								{others.length === 1 ? 'The old address' : 'Older addresses'}{' '}
								{others.map((h, i) => (
									<span key={h}>
										{i > 0 && ', '}
										<span className="font-mono break-words">{h}</span>
									</span>
								))}{' '}
								{others.length === 1 ? 'keeps' : 'keep'} working and redirect{others.length === 1 ? 's' : ''}{' '}
								here.
							</p>
						)}
					</div>
				</Row>
				{c.helperUrl && (
					<Row
						label="Helper address"
						help="Where the helper on each server connects to Stackstead, on its own port. It follows the dashboard address when you move to your own domain, and each server is told the new one."
					>
						<div className="grid min-w-0 gap-1">
							<div className="flex flex-wrap items-center gap-2">
								<span className="font-mono break-words">{c.helperUrl}</span>
								<Button
									size="icon-xs"
									variant="ghost"
									aria-label="Copy the helper address"
									onClick={() => copy(c.helperUrl ?? '')}
								>
									<CopyIcon />
								</Button>
							</div>
							{!!c.helperOlderUrls?.length && (
								<p className="mt-1 text-note text-ink-3">
									{c.helperOlderUrls.length === 1 ? 'The old address' : 'Older addresses'}{' '}
									{c.helperOlderUrls.map((u, i) => (
										<span key={u}>
											{i > 0 && ', '}
											<span className="font-mono break-words">{u}</span>
										</span>
									))}{' '}
									{c.helperOlderUrls.length === 1 ? 'keeps' : 'keep'} working for servers that joined through{' '}
									{c.helperOlderUrls.length === 1 ? 'it' : 'them'}, until they have connected on the new one.
								</p>
							)}
						</div>
					</Row>
				)}
				<Row label="HTTPS" help={text}>
					<StateWord tone={tone}>{word}</StateWord>
				</Row>
				<Row
					label="Use your own domain"
					help="Point an A record for your domain to this server first. Stackstead checks it, gets a certificate and switches over. The current address keeps working and redirects."
				>
					<OwnDomain c={c} />
				</Row>
			</div>
		</Section>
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
	const [changing, setChanging] = useState(false)
	const ownDomain = !ipBased(c.primary)
	const fallback = c.hosts.find(isIPAddress)
	const set = useSetAddress()
	const host = domain
		.trim()
		.toLowerCase()
		.replace(/^https?:\/\//, '')
		.replace(/\/.*$/, '')
	const submit = () => {
		if (host) set.mutate(host, { onSuccess: () => setChanging(false) })
	}
	return (
		<div className="min-w-0 space-y-3">
			{ownDomain && (
				<div className="flex flex-wrap items-center gap-2">
					<span className="min-w-0 font-mono break-words">{c.primary}</span>
					{!changing && (
						<>
							<Button
								size="sm"
								variant="outline"
								onClick={() => {
									setDomain('')
									set.reset()
									setChanging(true)
								}}
							>
								Change
							</Button>
							{fallback && <GoBack host={fallback} />}
						</>
					)}
				</div>
			)}
			{(!ownDomain || changing) && (
				<form
					onSubmit={(e) => {
						e.preventDefault()
						submit()
					}}
					className="flex flex-wrap gap-2"
				>
					<Input
						autoFocus={changing}
						value={domain}
						onChange={(e) => {
							setDomain(e.target.value)
							if (set.isError) set.reset()
						}}
						placeholder="panel.example.com"
						aria-label="Your own domain"
						className="h-8 max-w-xs min-w-0 flex-1 font-mono text-ui"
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
					{changing && (
						<Button
							type="button"
							size="sm"
							variant="ghost"
							disabled={set.isPending}
							onClick={() => {
								set.reset()
								setChanging(false)
							}}
						>
							Cancel
						</Button>
					)}
				</form>
			)}
			{set.isPending && (
				<p className="text-ui break-words text-ink-3" aria-live="polite">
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
				<p className="text-ui" aria-live="polite">
					<StateWord tone="ok">Switched</StateWord>{' '}
					<a
						href={set.data.publicUrl}
						className="font-medium break-words underline decoration-line-strong underline-offset-2 hover:decoration-ink"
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
		<div>
			<Button size="sm" variant="ghost" disabled={set.isPending} onClick={() => set.mutate(host)}>
				{set.isPending && <Spinner data-icon="inline-start" />}
				Go back to {host}
			</Button>
			{set.isError && <FormError>{set.error.message}</FormError>}
		</div>
	)
}
