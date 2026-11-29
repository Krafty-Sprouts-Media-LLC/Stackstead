// Small pieces the service page's tabs share: a health check, DNS state and
// certificate state in plain words, and a label-and-control settings row.
import type { ReactNode } from 'react'
import type { ServiceSettings } from '@/api/apps'
import { ToneWord } from '@/routes/apps/part/tone'
import type { CertState, DnsState } from '@/routes/services/queries'
import { dur } from '@/routes/services/queries'

/** A health check in words: "GET /health on port 8080". */
export function healthWords(h: ServiceSettings['health']): string {
	switch (h.kind) {
		case 'http':
			return `GET ${h.path ?? '/'}${h.port ? ` on port ${h.port}` : ''}, up to ${dur(h.timeout)}`
		case 'tcp':
			return `Port ${h.port ?? ''} accepts connections, up to ${dur(h.timeout)}`
		case 'exec':
			return `${(h.command ?? []).join(' ')} exits with 0`
		case 'image':
			return "The image's own check"
		default:
			return 'Stays up for 10 seconds (weak)'
	}
}

/** What DNS says about a domain, as a dot and a word. */
export function DnsStatus({ dns }: { dns: DnsState }) {
	switch (dns.state) {
		case 'points-here':
			return <ToneWord tone="ok">Points here</ToneWord>
		case 'proxied-cloudflare':
			return <ToneWord tone="ok">Proxied through Cloudflare</ToneWord>
		case 'elsewhere':
			return <ToneWord tone="err">Points elsewhere</ToneWord>
		default:
			return <ToneWord tone="warn">No record yet</ToneWord>
	}
}

/** A certificate's state: valid until, failing, or waiting. */
export function CertStatus({ cert, dns }: { cert?: CertState; dns: DnsState }) {
	if (cert?.lastError) return <ToneWord tone="err">Not issued</ToneWord>
	if (cert?.notAfter) {
		const days = Math.round((Date.parse(cert.notAfter) - Date.now()) / 86_400_000)
		return days < 0 ? (
			<ToneWord tone="err">Expired</ToneWord>
		) : (
			<ToneWord tone={days < 14 ? 'warn' : 'ok'}>
				Valid, {days} day{days === 1 ? '' : 's'} left
			</ToneWord>
		)
	}
	return (
		<ToneWord tone="idle">
			{dns.state === 'points-here' || dns.state === 'proxied-cloudflare' ? 'Being issued' : 'Waiting for DNS'}
		</ToneWord>
	)
}

/** A settings row: label and help on the left, the control on the right. */
export function Field({
	label,
	help,
	htmlFor,
	children,
}: {
	label: string
	help?: ReactNode
	htmlFor?: string
	children: ReactNode
}) {
	return (
		<div className="flex flex-col gap-1.5 py-3 first:pt-0 last:pb-0 sm:flex-row sm:gap-4">
			<div className="sm:w-55 sm:shrink-0">
				<label htmlFor={htmlFor} className="text-ui font-medium">
					{label}
				</label>
				{help && <p className="mt-0.5 text-note text-ink-3">{help}</p>}
			</div>
			<div className="min-w-0 flex-1">{children}</div>
		</div>
	)
}

/** Rows of Fields with lines between them. */
export function Rows({ children }: { children: ReactNode }) {
	return <div className="divide-y divide-line divide-line">{children}</div>
}

/** A setting with its label and help above the control, for a narrow side panel where a row would squeeze the control. */
export function Labelled({
	label,
	help,
	htmlFor,
	children,
}: {
	label: string
	help?: ReactNode
	htmlFor?: string
	children: ReactNode
}) {
	return (
		<div className="grid gap-1.5">
			<label htmlFor={htmlFor} className="text-ui font-medium">
				{label}
			</label>
			{help && <p className="text-note text-ink-3">{help}</p>}
			{children}
		</div>
	)
}
