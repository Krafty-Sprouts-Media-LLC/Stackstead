// The workspace's Settings, GitHub (redesign/v6 settings.js, workspace.git):
// which accounts are connected, and Share more repositories. Connecting the
// GitHub App to the installation, replacing it, and unlinking an account open
// in a side panel.
import { useMutation, useQuery } from '@tanstack/react-query'
import { type ReactNode, useState } from 'react'
import { api } from '@/api/client'
import { Button } from '@/components/ui/button'
import { Sheet, SheetContent, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import type { Line } from '@/screens/settings/engine'
import { GitHubSettings } from '@/screens/settings/GitHub'
import { atLeast, useCurrentWorkspace } from '@/workspace'

type Status = {
	connected: boolean
	installations: { id: string; accountLogin: string; suspended: boolean; repositories: number }[]
}

/** The lines of GitHub, and the side panel they open. */
export function useGitHubLines(): { lines: Line[]; dialogs: ReactNode } {
	const w = useCurrentWorkspace()
	const admin = atLeast(w.role, 'admin')
	const status = useQuery({
		queryKey: ['github', w.id],
		queryFn: () => api<Status>(`/api/v1/workspaces/${w.id}/github`),
	})
	const install = useMutation({
		mutationFn: () =>
			api<{ url: string }>(`/api/v1/workspaces/${w.id}/github/install`, { method: 'POST', body: {} }),
		onSuccess: (r) => window.location.assign(r.url),
	})
	const [open, setOpen] = useState(false)
	const s = status.data
	const accounts = (s?.installations ?? []).map(
		(i) =>
			`${i.accountLogin}${i.suspended ? ' (suspended)' : ''}, ${i.repositories} repositor${i.repositories === 1 ? 'y' : 'ies'}`,
	)
	const lines: Line[] = [
		{
			k: 'gh',
			label: 'Connected',
			type: 'info',
			tip: 'Through the Stackstead GitHub App. It reads only the repositories you shared with it.',
			text: !s
				? 'Looking…'
				: !s.connected
					? 'Not connected to this installation yet'
					: accounts.length
						? accounts.join('; ')
						: 'No account yet',
		},
	]
	if (admin && s?.connected)
		lines.push({
			k: 'gh-add',
			label: 'Share more repositories',
			type: 'action',
			cta: 'Open GitHub',
			tip: 'Add an account or organisation, or choose more of its repositories, on GitHub.',
			run: () => install.mutate(),
		})
	if (admin)
		lines.push({
			k: 'gh-manage',
			label: s?.connected ? 'The GitHub App and its accounts' : 'Connect GitHub',
			type: 'custom',
			tip: 'An instance admin connects the GitHub App once; owners and admins add accounts and unlink them.',
			render: () => (
				<Button size="sm" variant="outline" aria-label="Manage: GitHub" onClick={() => setOpen(true)}>
					{s?.connected ? 'Manage' : 'Connect'}
				</Button>
			),
		})
	return {
		lines,
		dialogs: admin && (
			<Sheet open={open} onOpenChange={setOpen}>
				<SheetContent side="right" className="w-full overflow-y-auto sm:max-w-2xl">
					<SheetHeader>
						<SheetTitle>GitHub</SheetTitle>
					</SheetHeader>
					<div className="px-4 pb-6">
						<GitHubSettings />
					</div>
				</SheetContent>
			</Sheet>
		),
	}
}
