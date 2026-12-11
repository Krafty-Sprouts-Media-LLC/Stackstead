// The workspace's Settings, Assistant (redesign/v6 settings.js, workspace.ai):
// on or off, the provider and its key, the model, the monthly limit and what
// it spent. The drawing's "It may, by itself" and "It reads logs" are not
// built yet, so they show as Coming soon.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type ReactNode, useState } from 'react'
import { type AssistantSettings, assistantSettingsQuery, dollars, PROVIDER_NAMES } from '@/api/assistant'
import { api } from '@/api/client'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { modelLabel, SetupForm, WhatIsSent } from '@/routes/settings/AssistantSettings'
import type { Line } from '@/routes/settings/engine'
import { useCurrentWorkspace } from '@/workspace'

type Change = { on: boolean; provider: string; model: string; capCents: number }

/** The lines of Assistant, and the provider dialog they open. */
export function useAssistantLines(): { lines: Line[]; dialogs: ReactNode; details?: ReactNode } {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const q = useQuery(assistantSettingsQuery(w.id))
	const [setting, setSetting] = useState(false)
	const s = q.data
	const save = useMutation({
		mutationFn: (c: Partial<Change>) => {
			if (!s) throw new Error('The assistant settings are still loading.')
			const body: Change = { on: s.on, provider: s.provider, model: s.model, capCents: s.capCents, ...c }
			return api(`/api/v1/workspaces/${w.id}/assistant/settings`, { method: 'PUT', body })
		},
		onSuccess: () => qc.invalidateQueries({ queryKey: ['assistant', w.id] }),
	})
	if (!s) return { lines: [], dialogs: null }
	const readonly = s.canChange ? undefined : 'Owners and admins change it.'
	// An answer without its model list (an older control server) offers none, rather than failing the page.
	const models = s.models?.[s.provider] ?? []
	const lines: Line[] = []
	if (!s.installationOn)
		lines.push({
			k: 'ai-installation',
			label: 'For this installation',
			type: 'info',
			text: 'Off',
			note: 'An instance admin turned the assistant off for every workspace.',
		})
	lines.push(
		{
			k: 'ai-on',
			label: 'The assistant',
			type: 'switch',
			value: s.on,
			def: false,
			apply: 'now',
			tip: 'Members can ask about what they can see, from any page. It runs on this server with your key; the key never reaches a browser.',
			readonly: readonly ?? (s.keySet ? undefined : 'Choose a provider and give its key first.'),
			save: (v) => save.mutateAsync({ on: !!v }),
		},
		{
			k: 'ai-provider',
			label: 'Provider',
			type: 'custom',
			tip: 'Your own key, stored sealed on the control server.',
			render: () => (
				<span className="flex items-center gap-3">
					<span className={s.provider ? '' : 'text-ink-3'}>
						{s.provider
							? `${PROVIDER_NAMES[s.provider] ?? s.provider}, key ${s.keySet ? 'set' : 'not set'}`
							: 'None yet'}
					</span>
					{s.canChange && (
						<Button
							size="sm"
							variant="outline"
							aria-label={`${s.provider ? 'Change' : 'Choose'}: Provider`}
							onClick={() => setSetting(true)}
						>
							{s.provider ? 'Change' : 'Choose'}
						</Button>
					)}
				</span>
			),
		},
	)
	if (s.provider && models.length)
		lines.push({
			k: 'ai-model',
			label: 'Model',
			type: 'pick',
			value: s.model,
			def: models[0],
			opts: models.map((m) => [m, modelLabel(m)]),
			apply: 'now',
			readonly,
			save: (v) => save.mutateAsync({ model: String(v) }),
		})
	lines.push(
		{
			k: 'ai-cap',
			label: 'Monthly limit, in US dollars',
			type: 'text',
			value: String(s.capCents / 100),
			tip: 'When this month reaches it, the assistant pauses until the next month.',
			apply: 'now',
			readonly,
			save: (v) => {
				const n = Number(String(v).replace(/[$\s]/g, ''))
				if (!Number.isFinite(n) || n < 0) throw new Error('Give a number of dollars, such as 20.')
				return save.mutateAsync({ capCents: Math.round(n * 100) })
			},
		},
		{
			k: 'ai-spent',
			label: 'Spent this month',
			type: 'info',
			text: `${s.allKnown ? '' : 'at least '}${dollars(s.spentMicros)} of ${dollars(s.capCents * 10_000)}`,
		},
		{
			k: 'ai-may',
			label: 'It may, by itself',
			type: 'pick',
			value: 'ask',
			opts: [
				['ask', 'Nothing: it always asks'],
				['safe', 'Restarts and clean-ups'],
			],
			tip: 'Anything else it would change waits under Assistant, Waiting, for your Approve.',
			soon: 'the assistant making changes, each waiting for your Approve.',
		},
		{
			k: 'ai-logs',
			label: 'It reads logs',
			type: 'switch',
			value: true,
			tip: 'To explain failures. Secret values are never sent to it.',
			soon: 'a switch over what it may read.',
		},
	)
	return {
		lines,
		details: <WhatIsSent provider={s.provider} className="border-t border-line py-3" />,
		dialogs: s.canChange && <ProviderDialog s={s} open={setting} onOpenChange={setSetting} />,
	}
}

function ProviderDialog({
	s,
	open,
	onOpenChange,
}: {
	s: AssistantSettings
	open: boolean
	onOpenChange: (o: boolean) => void
}) {
	return (
		<Dialog open={open} onOpenChange={onOpenChange}>
			<DialogContent className="sm:max-w-lg">
				<DialogHeader className="pr-8">
					<DialogTitle>The assistant's provider</DialogTitle>
					<DialogDescription>Your own key, stored sealed on the control server.</DialogDescription>
				</DialogHeader>
				<SetupForm s={s} />
			</DialogContent>
		</Dialog>
	)
}
