// The fix for Visitors sent to the wrong port (#454), as a button on the
// app's problem row: it sets the part's port to the one it listens on (its
// health check too, when that checked the old port) and deploys the part, so
// visitors reach it. The port comes from the alert's own fix link (?port=).
import { useState } from 'react'
import { toast } from 'sonner'
import type { Alert } from '@/api/alerts'
import type { Service } from '@/api/apps'
import { api } from '@/api/client'
import { Button } from '@/components/ui/button'
import { wsPath } from '@/routes/services/queries'

/** The port a wrong-port alert proposes, or null for any other alert. */
export function fixPort(a: Alert): number | null {
	if (a.kind !== 'wrong-port' || !a.cause?.action) return null
	const n = Number(new URL(a.cause.action.link, 'http://x').searchParams.get('port'))
	return Number.isInteger(n) && n > 0 && n < 65536 ? n : null
}

/** The button, for a developer and up. onDone refreshes the page. */
export function WrongPortFix({ ws, alert, onDone }: { ws: string; alert: Alert; onDone: () => void }) {
	const [busy, setBusy] = useState(false)
	const port = fixPort(alert)
	if (port == null || !alert.serviceId) return null
	const id = alert.serviceId
	const fix = async () => {
		setBusy(true)
		try {
			const s = await api<Service>(`${wsPath(ws)}/services/${id}`)
			const old = s.settings.port
			const health = old && s.settings.health.port === old ? { health: { ...s.settings.health, port } } : {}
			await api(`${wsPath(ws)}/services/${id}/settings`, {
				method: 'PATCH',
				body: { settings: { port, ...health } },
			})
			await api(`${wsPath(ws)}/services/${id}/deploy`, { method: 'POST', body: {} })
			toast.success(`Sending visitors to ${port}: ${s.name} is deploying with it.`)
			onDone()
		} catch (e) {
			toast.error(e instanceof Error ? e.message : 'The port could not be changed.')
		} finally {
			setBusy(false)
		}
	}
	return (
		<Button size="sm" onClick={fix} disabled={busy}>
			{alert.cause?.action?.label ?? `Send visitors to ${port}`}
		</Button>
	)
}
