// An app part's "Send email through the workspace's mail" (Phase 10,
// redesign/compare-phase10-mail-v2.html, piece 2): one switch above its
// variables. On, Stackstead fills the mail variables its framework reads,
// with the workspace's key for apps, at the next deploy. A mail variable the
// app sets itself replaces the whole set, and the line says so.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { api } from '@/api/client'
import { Go } from '@/components/link'
import { Switch } from '@/components/ui/switch'
import { atLeast, useCurrentWorkspace } from '@/workspace'

/** GET …/services/{id}/mail. */
export type AppMail = {
	on: boolean
	ready: boolean
	provider: string
	from: string
	framework: string
	own: string[]
	line: string
}

export function MailSwitch({ serviceId }: { serviceId: string }) {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const path = `/api/v1/workspaces/${w.id}/services/${serviceId}/mail`
	const q = useQuery({ queryKey: ['service-mail', w.id, serviceId], queryFn: () => api<AppMail>(path) })
	const set = useMutation({
		mutationFn: (on: boolean) => api(path, { method: 'PUT', body: { on } }),
		onSuccess: (_, on) => {
			qc.invalidateQueries({ queryKey: ['service-mail', w.id, serviceId] })
			toast.success(on ? 'The workspace’s mail is on' : 'The workspace’s mail is off', {
				description: 'Takes effect at its next deploy.',
			})
		},
		onError: (e) => toast.error('Not changed', { description: e.message }),
	})
	const m = q.data
	if (!m) return null
	const canChange = atLeast(w.role, 'developer') && (m.ready || m.on)
	return (
		<div className="mb-3 rounded-lg border px-4 py-3">
			<div className="flex items-center justify-between gap-4">
				<label htmlFor={`mail-${serviceId}`} className="font-medium">
					Send email through the workspace’s mail
				</label>
				<Switch
					id={`mail-${serviceId}`}
					checked={m.on}
					disabled={!canChange || set.isPending}
					onCheckedChange={(v) => set.mutate(v)}
				/>
			</div>
			<p className="mt-1 text-ui text-ink-3">
				{m.ready ? (
					m.line
				) : (
					<>
						Add a key for apps in <Go href={`/${w.id}/settings/mail`}>Settings, Mail</Go>.
					</>
				)}
			</p>
			{m.on &&
				m.own.map((n) => (
					<p key={n} className="mt-1 text-ui text-ink-3">
						Your <span className="font-mono">{n}</span> replaces the workspace’s.
					</p>
				))}
		</div>
	)
}
