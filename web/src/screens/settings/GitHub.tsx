// Settings, GitHub: the GitHub app this control server builds with, which
// an instance admin connects once (GitHub creates it from Stackstead's
// manifest), and the accounts and organisations each workspace adds, whose
// repositories its services can build from. Owners and admins add them.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { toast } from 'sonner'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { useMe } from '@/auth/session'
import { Confirm } from '@/components/confirm'
import { Empty } from '@/components/empty'
import { Section } from '@/components/section'
import { StateWord } from '@/components/state'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { atLeast, useCurrentWorkspace } from '@/workspace'

/** GET /workspaces/{ws}/github */
type GitHubStatus = {
	connected: boolean
	app?: { slug: string; owner: string }
	installations: {
		id: string
		installationId: number
		accountLogin: string
		accountType: string
		suspended: boolean
		repositories: number
	}[]
}

/** Sends the browser to GitHub with the app's manifest, as GitHub's flow asks. */
function postManifest(url: string, manifest: unknown) {
	const form = document.createElement('form')
	form.method = 'post'
	form.action = url
	const field = document.createElement('input')
	field.type = 'hidden'
	field.name = 'manifest'
	field.value = JSON.stringify(manifest)
	form.appendChild(field)
	document.body.appendChild(form)
	form.submit()
}

/** The GitHub settings section. */
export function GitHubSettings() {
	const w = useCurrentWorkspace()
	const me = useMe()
	const qc = useQueryClient()
	const instanceAdmin = Boolean(me.data?.user.instanceAdmin)
	const manage = atLeast(w.role, 'admin')
	const [unlink, setUnlink] = useState<GitHubStatus['installations'][number] | null>(null)
	const status = useQuery({
		queryKey: ['github', w.id],
		queryFn: () => api<GitHubStatus>(`/api/v1/workspaces/${w.id}/github`),
	})
	const [replacing, setReplacing] = useState(false)
	// Replacing removes the app here first, then GitHub creates a new one.
	const connect = useMutation({
		mutationFn: async (replace: boolean) => {
			if (replace) await api('/api/v1/admin/github/replace', { method: 'POST', body: {} })
			return api<{ url: string; manifest: unknown }>('/api/v1/admin/github/connect', {
				method: 'POST',
				body: {},
			})
		},
		onSuccess: (r) => postManifest(r.url, r.manifest),
	})
	const install = useMutation({
		mutationFn: () =>
			api<{ url: string }>(`/api/v1/workspaces/${w.id}/github/install`, { method: 'POST', body: {} }),
		onSuccess: (r) => window.location.assign(r.url),
	})

	if (status.isPending) return <Skeleton className="h-32 w-full" />
	const s = status.data
	if (!s) return <FormError>{status.error?.message}</FormError>

	return (
		<div className="grid gap-10">
			<Section
				title="GitHub app"
				hint="Services build from GitHub through one app on this control server. It reads code and reports each deploy back on the commit."
				action={
					instanceAdmin &&
					(s.connected ? (
						<Button size="sm" variant="ghost" disabled={connect.isPending} onClick={() => setReplacing(true)}>
							Replace
						</Button>
					) : (
						<Button size="sm" disabled={connect.isPending} onClick={() => connect.mutate(false)}>
							Connect GitHub
						</Button>
					))
				}
			>
				{s.connected && s.app ? (
					<p className="min-w-0 text-ui break-words">
						<span className="font-mono text-note">{s.app.slug}</span>{' '}
						<span className="text-ink-3">owned by {s.app.owner}</span>
					</p>
				) : instanceAdmin ? (
					<p className="text-note text-ink-3">
						GitHub creates the app from Stackstead's settings: it can read code and commit checks, and write
						checks and deployments. Nothing else.
					</p>
				) : (
					<p className="text-note text-ink-3">
						An instance admin connects GitHub to this control server, once. Ask one to do it here, in
						Settings, GitHub.
					</p>
				)}
				<FormError>{connect.error?.message}</FormError>
			</Section>

			{s.connected && (
				<Section
					title="Accounts and organisations"
					hint={`Repositories of these can be built by services in ${w.name}.`}
					action={
						manage && (
							<Button size="sm" disabled={install.isPending} onClick={() => install.mutate()}>
								Add an account or organisation
							</Button>
						)
					}
				>
					{s.installations.length === 0 ? (
						<Empty
							title="No accounts yet"
							text="Add the GitHub account or organisation that holds your code. You choose which repositories GitHub shares."
						/>
					) : (
						<ul className="divide-y divide-line border-y border-line">
							{s.installations.map((i) => (
								<li
									key={i.id}
									className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1 py-2.5 text-ui"
								>
									<span className="min-w-0 break-words">
										<span className="font-medium">{i.accountLogin}</span>{' '}
										<span className="text-ink-3">
											{i.accountType === 'Organization' ? 'organisation' : 'account'}
										</span>
									</span>
									<span className="flex items-center gap-3">
										{i.suspended ? (
											<StateWord tone="err">GitHub access was removed</StateWord>
										) : (
											<span className="text-ink-3">
												{i.repositories} repositor{i.repositories === 1 ? 'y' : 'ies'}
											</span>
										)}
										{manage && (
											<Button size="sm" variant="ghost" onClick={() => setUnlink(i)}>
												Remove
											</Button>
										)}
									</span>
								</li>
							))}
						</ul>
					)}
					<FormError>{install.error?.message}</FormError>
				</Section>
			)}
			<Confirm
				open={replacing}
				onOpenChange={setReplacing}
				title="Replace the GitHub app?"
				desc="The app is removed from this control server, and GitHub creates a new one. Until the accounts are added again, services that build from Git stop deploying on push. Delete the old app on GitHub afterwards."
				action="Replace the app"
				onConfirm={() => connect.mutateAsync(true)}
			/>
			<Confirm
				open={unlink !== null}
				onOpenChange={(o) => !o && setUnlink(null)}
				title={`Remove ${unlink?.accountLogin ?? ''}?`}
				desc="Services building from its repositories stop deploying on push and show that GitHub access was removed. The app stays installed on GitHub until you uninstall it there."
				action="Remove"
				onConfirm={async () => {
					await api(`/api/v1/workspaces/${w.id}/github/installations/${unlink?.id}`, { method: 'DELETE' })
					await qc.invalidateQueries({ queryKey: ['github', w.id] })
					toast.success(`Removed ${unlink?.accountLogin}.`)
				}}
			/>
		</div>
	)
}
