// Small pieces the service page's tabs share: a health check, DNS state and
// certificate state in plain words, and a label-and-control settings row.
import type { ReactNode } from 'react'
import type { ServiceSettings } from '@/api/apps'
import { Hint, Status } from '@/components/kit'
import type { CertState, DnsState } from '../queries'
import { dur } from '../queries'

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
			return <Status tone="ok">Points here</Status>
		case 'proxied-cloudflare':
			return <Status tone="ok">Proxied through Cloudflare</Status>
		case 'elsewhere':
			return <Status tone="err">Points elsewhere</Status>
		default:
			return <Status tone="warn">No record yet</Status>
	}
}

/** A certificate's state: valid until, failing, or waiting. */
export function CertStatus({ cert, dns }: { cert?: CertState; dns: DnsState }) {
	if (cert?.lastError) return <Status tone="err">Not issued</Status>
	if (cert?.notAfter) {
		const days = Math.round((Date.parse(cert.notAfter) - Date.now()) / 86_400_000)
		return days < 0 ? (
			<Status tone="err">Expired</Status>
		) : (
			<Status tone={days < 14 ? 'warn' : 'ok'}>
				Valid, {days} day{days === 1 ? '' : 's'} left
			</Status>
		)
	}
	return (
		<Status tone="idle">
			{dns.state === 'points-here' || dns.state === 'proxied-cloudflare' ? 'Being issued' : 'Waiting for DNS'}
		</Status>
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
		<div className="grid gap-1.5 py-3 first:pt-0 last:pb-0 sm:grid-cols-[220px_1fr] sm:gap-4">
			<div>
				<label htmlFor={htmlFor} className="text-[13px] font-medium">
					{label}
				</label>
				{help && <Hint className="mt-0.5">{help}</Hint>}
			</div>
			<div className="min-w-0">{children}</div>
		</div>
	)
}

/** Rows of Fields with lines between them. */
export function Rows({ children }: { children: ReactNode }) {
	return <div className="divide-y">{children}</div>
}
