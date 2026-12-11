// The workspace's Settings, Your account (redesign/v6 settings.js,
// workspace.account): colours and two-step sign-in, and (the owner's ruling,
// 2026-11-23) your personal tokens and the AI clients that act as you. Lists
// that are whole screens of their own open in a side panel. Alerts by email
// is the person's own choice in this workspace (alert routing, issue 426).
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { type ReactNode, useState } from 'react'
import { api } from '@/api/client'
import { useMe } from '@/auth/session'
import { StateWord } from '@/components/state'
import { Button } from '@/components/ui/button'
import { Sheet, SheetContent, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { type Theme, useTheme } from '@/lib/theme'
import type { Line } from '@/routes/settings/engine'
import { McpConnections } from '@/routes/settings/McpConnections'
import { CHOICES, myNotifyQuery } from '@/routes/settings/notify'
import { tokensQuery } from '@/routes/settings/queries'
import { TokensSettings } from '@/routes/settings/TokensSettings'
import { TwoStepSettings } from '@/routes/settings/TwoStepSettings'
import { ConfirmEmail } from '@/routes/settings/ws/ConfirmEmail'
import { useCurrentWorkspace } from '@/workspace'

type Panel = 'twostep' | 'tokens' | 'ai' | null

const TITLE: Record<Exclude<Panel, null>, string> = {
	twostep: 'Two-step sign-in',
	tokens: 'Your tokens',
	ai: 'AI clients',
}

/** The lines of Your account, and the side panel they open. */
export function useAccount(): { lines: Line[]; dialogs: ReactNode } {
	const w = useCurrentWorkspace()
	const me = useMe()
	const { theme, setTheme } = useTheme()
	const tokens = useQuery(tokensQuery(w.id))
	const [panel, setPanel] = useState<Panel>(null)
	const qc = useQueryClient()
	const myAlerts = useQuery(myNotifyQuery)
	// The rows carry the workspace's id; w.id is its short name in the address (#1826).
	const here = myAlerts.data?.find((x) => x.workspaceId === (w.uuid ?? w.id))
	const twoStep = !!me.data?.user.totpEnabled
	const user = me.data?.user
	const mine = (tokens.data ?? []).filter((t) => t.userId === me.data?.user.id && t.scope === 'personal')
	const manage = (p: Exclude<Panel, null>, word = 'Manage') => (
		<Button size="sm" variant="outline" aria-label={`${word}: ${TITLE[p]}`} onClick={() => setPanel(p)}>
			{word}
		</Button>
	)
	const lines: Line[] = [
		{
			k: 'theme',
			label: 'Colours',
			type: 'pick',
			value: theme,
			def: 'system',
			opts: [
				['system', 'As my device'],
				['light', 'Light'],
				['dark', 'Dark'],
			],
			tip: 'Also on the moon button at the top. Kept in this browser.',
			apply: 'now',
			save: async (v) => setTheme(v as Theme),
		},
		// Never dropped while it loads or fails: a person looks here for the off switch (#1826).
		here
			? {
					k: 'alerts-email',
					label: 'Alerts by email',
					type: 'pick',
					value: here.choice,
					def: here.default,
					opts: CHOICES,
					apply: 'now',
					tip: 'What reaches you by email in this workspace. Only what is mine: outages of apps you were added to, and deploys you started. Your role sets where you start.',
					save: async (v) => {
						await api(`/api/v1/workspaces/${w.id}/notifications/me`, { method: 'PUT', body: { choice: v } })
						qc.invalidateQueries({ queryKey: ['notifications'] })
					},
				}
			: {
					k: 'alerts-email',
					label: 'Alerts by email',
					type: 'custom',
					tip: 'What reaches you by email in this workspace.',
					render: () =>
						myAlerts.isError || myAlerts.isSuccess ? (
							<span className="flex items-center gap-3">
								<span className="text-warn-ink">
									Could not read your choice. Your alerts are not changed.
								</span>
								<Button size="sm" variant="outline" onClick={() => void myAlerts.refetch()}>
									Try again
								</Button>
							</span>
						) : (
							<span className="text-ink-3">Reading your choice…</span>
						),
				},
		// Only while the address is not confirmed (#11).
		...(user && user.emailConfirmed === false
			? [
					{
						k: 'email',
						label: 'Email',
						type: 'custom',
						tip: user.canConfirmEmail
							? `Your account was made from an invitation link someone passed on, so nothing shows ${user.email} is yours. Send code emails you a code to type here.`
							: `Your account was made from an invitation link someone passed on, so nothing shows ${user.email} is yours. This Stackstead has no mail service to send a code with yet.`,
						render: () => <ConfirmEmail email={user.email} canSend={!!user.canConfirmEmail} />,
					} satisfies Line,
				]
			: []),
		{
			k: 'twostep',
			label: 'Two-step sign-in',
			type: 'custom',
			tip: 'After your password, a 6-digit code from an app on your phone. This is for your account, in every workspace.',
			render: () => (
				<span className="flex items-center gap-3">
					<StateWord tone={twoStep ? 'ok' : 'warn'}>{twoStep ? 'On' : 'Off'}</StateWord>
					{manage('twostep', twoStep ? 'Manage' : 'Turn on')}
				</span>
			),
		},
		{
			k: 'tokens',
			label: 'Your tokens',
			type: 'custom',
			tip: 'Personal keys for the command-line tool or a coding agent. Each acts as you, never more.',
			render: () => (
				<span className="flex items-center gap-3">
					<span className="text-ink-2">{mine.length ? `${mine.length} active` : 'None'}</span>
					{manage('tokens')}
				</span>
			),
		},
		{
			k: 'ai-clients',
			label: 'AI clients',
			type: 'custom',
			tip: 'Tools such as Claude Code or Cursor that reach Stackstead through MCP, each with its own key.',
			render: () => manage('ai'),
		},
	]
	return {
		lines,
		dialogs: (
			<Sheet open={panel !== null} onOpenChange={(o) => !o && setPanel(null)}>
				<SheetContent side="right" className="w-full overflow-y-auto sm:max-w-2xl">
					<SheetHeader>
						<SheetTitle>{panel ? TITLE[panel] : ''}</SheetTitle>
					</SheetHeader>
					<div className="px-4 pb-6">
						{panel === 'twostep' && <TwoStepSettings />}
						{panel === 'tokens' && <TokensSettings />}
						{panel === 'ai' && <McpConnections />}
					</div>
				</SheetContent>
			</Sheet>
		),
	}
}
