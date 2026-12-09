// Settings, GitHub: the GitHub app this control server builds with, which
// an instance admin connects once (GitHub creates it from Stackstead's
// manifest), and the accounts and organisations each workspace adds, whose
// repositories its services can build from. Owners and admins add them.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useRef, useState } from 'react'
import { toast } from 'sonner'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { useMe } from '@/auth/session'
import { Confirm } from '@/components/confirm'
import { Empty } from '@/components/empty'
import { Section } from '@/components/section'
import { StateWord } from '@/components/state'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Skeleton } from '@/components/ui/skeleton'
import { atLeast, useCurrentWorkspace } from '@/workspace'
import { AppHookNotes, type GitHubApp, TakenOverInstallations, TakeOverDialog } from './GitHubFollows'

/** GET /workspaces/{ws}/github */
export type GitHubStatus = {
	connected: boolean
	app?: GitHubApp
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
	const [takingOver, setTakingOver] = useState(false)
	// Where the code lives decides which accounts the app can reach (#766).
	const [choosing, setChoosing] = useState<{ replace: boolean } | null>(null)
	// Replacing removes the app here first, then GitHub creates a new one.
	const connect = useMutation({
		mutationFn: async (to: { replace: boolean; org: string; public: boolean }) => {
			if (to.replace) await api('/api/v1/admin/github/replace', { method: 'POST', body: {} })
			return api<{ url: string; manifest: unknown }>('/api/v1/admin/github/connect', {
				method: 'POST',
				body: { org: to.org, public: to.public },
			})
		},
		onSuccess: (r) => postManifest(r.url, r.manifest),
	})
	// GitHub opens in its own tab, so the dashboard stays here; the list
	// refreshes by itself when this tab is back in front (#420). The tab is
	// opened on the click, before the address is known, so popup blockers allow it.
	const github = useRef<Window | null>(null)
	const install = useMutation({
		mutationFn: () =>
			api<{ url: string }>(`/api/v1/workspaces/${w.id}/github/install`, { method: 'POST', body: {} }),
		onSuccess: (r) => {
			const tab = github.current
			github.current = null
			if (tab && !tab.closed) {
				tab.opener = null
				tab.location.href = r.url
			} else window.open(r.url, '_blank', 'noopener')
		},
		onError: () => {
			github.current?.close()
			github.current = null
		},
	})

	if (status.isPending) return <Skeleton className="h-32 w-full" />
	const s = status.data
	if (!s) return <FormError>{status.error?.message}</FormError>
	// When the app's own account is already added, GitHub has nothing new to pick.
	const owner =
		s.app && s.installations.find((i) => i.accountLogin.toLowerCase() === s.app?.owner.toLowerCase())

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
						<span className="flex flex-wrap gap-2">
							<Button size="sm" variant="ghost" onClick={() => setTakingOver(true)}>
								Use an app you already have
							</Button>
							<Button size="sm" disabled={connect.isPending} onClick={() => setChoosing({ replace: false })}>
								Connect GitHub
							</Button>
						</span>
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
				{s.connected && s.app && <AppHookNotes app={s.app} instanceAdmin={instanceAdmin} />}
				<FormError>{connect.error?.message}</FormError>
			</Section>

			{s.connected && (
				<Section
					title="Accounts and organisations"
					hint={`Repositories of these can be built by services in ${w.name}.`}
					action={
						manage && (
							<Button
								size="sm"
								disabled={install.isPending}
								onClick={() => {
									github.current = window.open('', '_blank')
									install.mutate()
								}}
							>
								Add an account or organisation
							</Button>
						)
					}
				>
					{owner && (
						<p className="mb-3 text-ui">
							{owner.accountLogin} is added. To change which repositories it shares, open it on GitHub. The
							button opens GitHub in a new tab; this page stays here and refreshes when you come back.
						</p>
					)}
					<p className="mb-3 text-note text-ink-3">
						An organisation missing from GitHub’s list? A private app can be added only to the account that
						owns it. On GitHub, open the app’s settings, then Advanced: transfer it to the organisation, or
						make it public so your account and each organisation can add it. Its keys stay the same.
					</p>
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
					{s.app?.takenOver && <TakenOverInstallations />}
					<FormError>{install.error?.message}</FormError>
				</Section>
			)}
			{takingOver && <TakeOverDialog open={takingOver} onOpenChange={setTakingOver} />}
			<WhereCodeLives
				open={choosing !== null}
				onOpenChange={(o) => !o && setChoosing(null)}
				busy={connect.isPending}
				onChoose={(org, pub) => choosing && connect.mutate({ replace: choosing.replace, org, public: pub })}
			/>
			<Confirm
				open={replacing}
				onOpenChange={setReplacing}
				title="Replace the GitHub app?"
				desc="The app is removed from this control server, and GitHub creates a new one. Until the accounts are added again, services that build from Git stop deploying on push. Delete the old app on GitHub afterwards."
				action="Replace the app"
				onConfirm={async () => setChoosing({ replace: true })}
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

/**
 * Where the code lives, asked before GitHub creates the app (#766): a private
 * app can be added only to the account that owns it.
 */
function WhereCodeLives({
	open,
	onOpenChange,
	busy,
	onChoose,
}: {
	open: boolean
	onOpenChange: (o: boolean) => void
	busy: boolean
	onChoose: (org: string, pub: boolean) => void
}) {
	const [org, setOrg] = useState('')
	return (
		<Dialog open={open} onOpenChange={onOpenChange}>
			<DialogContent className="sm:max-w-lg">
				<DialogHeader>
					<DialogTitle>Where is your code?</DialogTitle>
					<DialogDescription>
						This decides which GitHub accounts the app can be added to. It can be changed later on GitHub.
					</DialogDescription>
				</DialogHeader>
				<div className="grid gap-4 text-ui">
					<div className="grid gap-2 rounded-xl border p-3.5">
						<p className="font-medium">In one organisation</p>
						<p className="text-note text-ink-3">A private app on that organisation. Only it can be added.</p>
						<div className="flex flex-wrap items-end gap-2">
							<div className="grid min-w-0 flex-1 gap-1">
								<Label htmlFor="gh-org">Organisation name on GitHub</Label>
								<Input
									id="gh-org"
									value={org}
									onChange={(e) => setOrg(e.target.value)}
									placeholder="your-org"
								/>
							</div>
							<Button size="sm" disabled={busy || !org.trim()} onClick={() => onChoose(org.trim(), false)}>
								Create it there
							</Button>
						</div>
					</div>
					<div className="grid gap-2 rounded-xl border p-3.5">
						<p className="font-medium">On my account, and maybe in organisations</p>
						<p className="text-note text-ink-3">
							A public app on your account: you can add it to your account and to each organisation.
							Stackstead builds only the repositories a workspace adds; anyone else who installs it gets
							nothing.
						</p>
						<div>
							<Button size="sm" variant="outline" disabled={busy} onClick={() => onChoose('', true)}>
								Create it on my account
							</Button>
						</div>
					</div>
				</div>
			</DialogContent>
		</Dialog>
	)
}
