// An app part's "Send email through the workspace's mail" (Phase 10,
// redesign/compare-phase10-mail-v2.html, piece 2): one switch above its
// variables. On, Stackstead fills the mail variables its framework reads,
// with the workspace's key for apps, at the next deploy. A mail variable the
// app sets itself replaces the whole set, and the line says so.
import { queryOptions, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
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

/** The query for one part's mail setting, shared by its switch and the Variables tab's Mail section. */
export const appMailQuery = (ws: string, serviceId: string) =>
	queryOptions({
		queryKey: ['service-mail', ws, serviceId],
		queryFn: () => api<AppMail>(`/api/v1/workspaces/${ws}/services/${serviceId}/mail`),
	})

/** One part's mail setting: what the server says of it, and turning it on or off. */
export function useMail(serviceId: string) {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const q = useQuery(appMailQuery(w.id, serviceId))
	const set = useMutation({
		mutationFn: (on: boolean) =>
			api(`/api/v1/workspaces/${w.id}/services/${serviceId}/mail`, { method: 'PUT', body: { on } }),
		onSuccess: (_, on) => {
			qc.invalidateQueries({ queryKey: ['service-mail', w.id, serviceId] })
			toast.success(on ? 'The workspace’s mail is on' : 'The workspace’s mail is off', {
				description: 'Takes effect at its next deploy.',
			})
		},
		onError: (e) => toast.error('Not changed', { description: e.message }),
	})
	return { data: q.data, set }
}

/** The switch itself, named by the label with htmlFor `mail-<part>`. */
export function MailToggle({ serviceId, mail }: { serviceId: string; mail: ReturnType<typeof useMail> }) {
	const w = useCurrentWorkspace()
	const m = mail.data
	if (!m) return null
	return (
		<Switch
			id={`mail-${serviceId}`}
			checked={m.on}
			disabled={!atLeast(w.role, 'developer') || !(m.ready || m.on) || mail.set.isPending}
			onCheckedChange={(v) => mail.set.mutate(v)}
		/>
	)
}

/** The part's own mail variables that replace the workspace's, while its switch is on. */
export function OwnMail({ mail }: { mail: AppMail }) {
	if (!mail.on) return null
	return mail.own.map((n) => (
		<p key={n} className="mt-1 text-ui text-ink-3">
			Your <span className="font-mono">{n}</span> replaces the workspace’s.
		</p>
	))
}

/** The switch for one part, on its own settings. */
export function MailSwitch({ serviceId }: { serviceId: string }) {
	const w = useCurrentWorkspace()
	const mail = useMail(serviceId)
	const m = mail.data
	if (!m) return null
	return (
		<div className="mb-3 rounded-lg border bg-surface px-4 py-3">
			<div className="flex items-center justify-between gap-4">
				<label htmlFor={`mail-${serviceId}`} className="font-medium">
					Send email through the workspace’s mail
				</label>
				<MailToggle serviceId={serviceId} mail={mail} />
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
			<OwnMail mail={m} />
		</div>
	)
}
