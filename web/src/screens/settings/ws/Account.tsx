// The workspace's Settings, Your account (redesign/v6 settings.js,
// workspace.account): colours and two-step sign-in, and (the owner's ruling,
// 2026-11-23) your personal tokens and the AI clients that act as you. Lists
// that are whole screens of their own open in a side panel.
import { useQuery } from '@tanstack/react-query'
import { type ReactNode, useState } from 'react'
import { useMe } from '@/auth/session'
import { StateWord } from '@/components/state'
import { Button } from '@/components/ui/button'
import { Sheet, SheetContent, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { type Theme, useTheme } from '@/lib/theme'
import { tokensQuery } from '@/routes/settings/queries'
import type { Line } from '@/screens/settings/engine'
import { McpConnections } from '@/screens/settings/McpConnections'
import { TokensSettings } from '@/screens/settings/TokensSettings'
import { TwoStepSettings } from '@/screens/settings/TwoStepSettings'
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
	const twoStep = !!me.data?.user.totpEnabled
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
