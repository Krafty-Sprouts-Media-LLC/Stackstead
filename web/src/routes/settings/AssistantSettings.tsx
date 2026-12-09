// Settings, AI assistant (redesign/v3/ai-settings-2.html, approved
// 2026-11-20): on or off, the provider, the key (written once, sealed on the
// control server, never shown again), the model and the monthly cap, this
// month's spending, and what is sent to the provider and what never is.
// Every member reads it; owners and admins change it. The installation's
// switch is PlatformAssistant, on This installation.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type FormEvent, useEffect, useId, useState } from 'react'
import { toast } from 'sonner'
import {
	assistantSettingsQuery,
	dollars,
	MODEL_NAMES,
	PROVIDER_NAMES,
	type AssistantSettings as Settings,
} from '@/api/assistant'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { Confirm } from '@/components/confirm'
import { Pairs } from '@/components/pairs'
import { SecretInput } from '@/components/secret-input'
import { Section } from '@/components/section'
import { Seg } from '@/components/seg'
import { StateWord } from '@/components/state'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import { Spinner } from '@/components/ui/spinner'
import { Switch } from '@/components/ui/switch'
import { LineRow } from '@/routes/settings/engine'
import { SettingsHead } from '@/routes/settings/head'
import { useCurrentWorkspace } from '@/workspace'

type Change = { on: boolean; provider: string; model: string; key?: string; capCents: number }

const MODEL_HELP: Record<string, string> = {
	sonnet: 'everyday, the default',
	haiku: 'quickest and cheapest',
	opus: 'deepest, costs more',
}
export const modelLabel = (m: string) => {
	const name = MODEL_NAMES[m] ?? m
	const help = Object.entries(MODEL_HELP).find(([k]) => m.includes(k))?.[1]
	return help ? `${name} (${help})` : name
}

const KEY_HELP: Record<string, string> = {
	anthropic: 'Get one at console.anthropic.com (billed per use, separate from a Claude.ai plan).',
	openrouter: 'Get one at openrouter.ai/keys.',
}

/** "$3.40 of $20.00", or "at least ..." when a price is unknown. */
const spentLine = (s: Settings) =>
	`${s.allKnown ? '' : 'at least '}${dollars(s.spentMicros)} of ${dollars(s.capCents * 10_000)}`

function useSave(ws: string) {
	const qc = useQueryClient()
	return useMutation({
		mutationFn: (body: Change) => api(`/api/v1/workspaces/${ws}/assistant/settings`, { method: 'PUT', body }),
		onSuccess: () => qc.invalidateQueries({ queryKey: ['assistant', ws] }),
	})
}

/** The provider, key, model and cap, for owners and admins. */
export function SetupForm({ s }: { s: Settings }) {
	const w = useCurrentWorkspace()
	const save = useSave(w.id)
	const [provider, setProvider] = useState<string>(s.provider || 'anthropic')
	const id = useId()
	const [model, setModel] = useState(s.model || s.models[s.provider || 'anthropic']?.[0] || '')
	const [key, setKey] = useState('')
	const [cap, setCap] = useState(String(s.capCents / 100))
	const [problem, setProblem] = useState('')
	const models = s.models[provider] ?? []
	// A new provider starts on its first (default) model.
	useEffect(() => {
		if (!models.includes(model)) setModel(models[0] ?? '')
	}, [models, model])
	const changedProvider = !!s.provider && provider !== s.provider
	const submit = (e: FormEvent) => {
		e.preventDefault()
		const turningOn = s.on || !s.keySet
		const capCents = Math.round(Number(cap) * 100)
		if (!s.keySet && !key.trim()) return setProblem('Paste a key to turn the assistant on.')
		if (changedProvider && !key.trim())
			return setProblem(`Paste a ${PROVIDER_NAMES[provider]} key: a key is for one provider.`)
		if (!Number.isFinite(capCents) || capCents < 1) return setProblem('Set a monthly cap of at least $0.01.')
		setProblem('')
		const body: Change = { on: turningOn, provider, model, capCents }
		if (key.trim()) body.key = key.trim()
		save.mutate(body, {
			onSuccess: () => {
				setKey('')
				toast.success(turningOn && !s.on ? 'The assistant is on.' : 'Saved.')
			},
		})
	}
	return (
		<form
			aria-label="Provider and key"
			onSubmit={submit}
			className="grid max-w-112 gap-3.5 text-ui"
			noValidate
		>
			<div className="grid gap-1.5">
				<span aria-hidden="true" className="font-medium">
					Provider
				</span>
				<div>
					<Seg
						label="Provider"
						value={provider}
						onChange={setProvider}
						options={[
							['anthropic', 'Anthropic (Claude)'],
							['openrouter', 'OpenRouter'],
						]}
					/>
				</div>
			</div>
			<div className="grid gap-1.5">
				<label htmlFor={`${id}-key`} className="font-medium">
					Key
				</label>
				<SecretInput
					id={`${id}-key`}
					value={key}
					onChange={(e) => setKey(e.target.value)}
					placeholder={
						s.keySet && !changedProvider ? 'Saved. Paste a new key to replace it.' : 'Paste the key'
					}
				/>
				<span className="text-note text-ink-3">
					Written once and kept sealed on this server; it never reaches a browser again. {KEY_HELP[provider]}
				</span>
			</div>
			<div className="grid gap-1.5">
				<label htmlFor={`${id}-model`} className="font-medium">
					Model
				</label>
				<select
					id={`${id}-model`}
					className="h-8 min-w-0 rounded-lg border border-line bg-surface px-2.5 text-ui"
					value={model}
					onChange={(e) => setModel(e.target.value)}
				>
					{models.map((m) => (
						<option key={m} value={m}>
							{modelLabel(m)}
						</option>
					))}
				</select>
			</div>
			<div className="grid gap-1.5">
				<label htmlFor={`${id}-cap`} className="font-medium">
					Monthly cap, US dollars
				</label>
				<Input
					id={`${id}-cap`}
					inputMode="decimal"
					className="w-32"
					value={cap}
					onChange={(e) => setCap(e.target.value)}
				/>
				<span className="text-note text-ink-3">
					At the cap the assistant pauses until the next month (UTC), and owners and admins are told once.
				</span>
			</div>
			<FormError>{problem || save.error?.message}</FormError>
			<div>
				<Button type="submit" size="sm" disabled={save.isPending}>
					{save.isPending && <Spinner data-icon="inline-start" />}
					{s.on || s.keySet ? 'Save' : 'Save and turn on'}
				</Button>
			</div>
		</form>
	)
}

/** What the selected provider receives when a member uses the assistant. */
export function WhatIsSent({ provider, className }: { provider: string; className?: string }) {
	const lists: [string, string[]][] = [
		[
			'Sent',
			[
				'The question you type',
				'What the page is about: names and times, never what is on screen',
				'What the tools read, cleaned of known secrets',
				'The earlier messages of that conversation',
			],
		],
		[
			'Never sent',
			[
				'Secret values of variables and databases',
				"Your key, or anyone's password",
				'Anything the person asking may not see',
			],
		],
		[
			'Best effort',
			[
				'Log and deploy text is cleaned of the secrets Stackstead knows; an app can print a secret in a form nobody can guess',
				'Only developers and up read logs through it',
			],
		],
	]
	return (
		<Section title={`What goes to ${PROVIDER_NAMES[provider] ?? 'the AI provider'}`} className={className}>
			<div className="@container">
				<div className="grid gap-4 text-ui @row:grid-cols-3">
					{lists.map(([title, items]) => (
						<div key={title} className="min-w-0">
							<b className="font-semibold">{title}</b>
							<ul className="mt-1 list-disc space-y-1 pl-4.5 text-ink-2">
								{items.map((i) => (
									<li key={i}>{i}</li>
								))}
							</ul>
						</div>
					))}
				</div>
			</div>
		</Section>
	)
}

/** The AI assistant page. */
export function AssistantSettings() {
	const w = useCurrentWorkspace()
	const q = useQuery(assistantSettingsQuery(w.id))
	const save = useSave(w.id)
	const [turningOff, setTurningOff] = useState(false)
	const s = q.data
	const paused = !!s && s.on && s.spentMicros >= s.capCents * 10_000
	const state = !s
		? undefined
		: !s.installationOn
			? { tone: 'off' as const, label: 'Off for the installation' }
			: paused
				? { tone: 'warn' as const, label: 'Paused at the cap' }
				: s.on
					? { tone: 'ok' as const, label: 'On' }
					: { tone: 'off' as const, label: 'Off' }
	const toggle = (on: boolean) =>
		s &&
		save.mutate(
			{ on, provider: s.provider, model: s.model, capCents: s.capCents },
			{ onError: (e) => toast.error(e.message) },
		)
	return (
		<>
			<SettingsHead
				title="AI assistant"
				sentence="Members can ask about what they can see, from any page. It only looks: nothing it is asked changes anything. It runs on this server with your key; the key never reaches a browser."
				actions={
					state || (s?.canChange && s.keySet) ? (
						<>
							{state && <StateWord tone={state.tone}>{state.label}</StateWord>}
							{s?.canChange &&
								s.keySet &&
								(s.on ? (
									<Button size="sm" variant="outline" onClick={() => setTurningOff(true)}>
										Turn off
									</Button>
								) : (
									<Button size="sm" disabled={save.isPending} onClick={() => toggle(true)}>
										Turn on
									</Button>
								))}
						</>
					) : undefined
				}
			/>
			<div className="grid min-w-0 grid-cols-1 gap-10">
				{q.isPending && <Skeleton className="h-40 w-full" role="status" aria-label="Loading" />}
				{q.isError && <FormError>{q.error.message}</FormError>}
				{s && (
					<>
						<div className="grid min-w-0 gap-4 empty:hidden">
							{!s.installationOn && (
								<p className="text-ink-2">
									An instance admin has turned the assistant off for this whole installation.
								</p>
							)}
							{s.installationOn && !s.keySet && (
								<p className="text-ink-2">
									The assistant is off. Turning it on lets members ask about what they can see; questions and
									what the tools read go to the provider you choose, with your key, within your cap.
								</p>
							)}
							{paused && (
								<p className="text-ink-2">
									<span className="font-medium text-warn-ink">Paused at the cap.</span> {spentLine(s)} this
									month.
									{s.canChange ? ' Raise the cap to start it again now.' : ' It starts again next month.'}
								</p>
							)}
							{s.keySet && (
								<Pairs
									items={[
										['Provider', PROVIDER_NAMES[s.provider] ?? s.provider],
										['Model', MODEL_NAMES[s.model] ?? s.model],
										['This month (UTC)', spentLine(s)],
									]}
								/>
							)}
						</div>
						{s.canChange ? (
							<Section title="Provider and key">
								<SetupForm s={s} />
							</Section>
						) : (
							s.keySet && (
								<p className="text-ink-2">
									{PROVIDER_NAMES[s.provider]}, {MODEL_NAMES[s.model] ?? s.model}, {spentLine(s)} this month.
									Only owners and admins change this.
								</p>
							)
						)}
						{!s.canChange && !s.keySet && (
							<p className="text-ink-2">The assistant is not set up. Ask an owner or admin to set it up.</p>
						)}
						<WhatIsSent provider={s.provider} />
					</>
				)}
			</div>
			<Confirm
				open={turningOff}
				onOpenChange={setTurningOff}
				title="Turn off the assistant here?"
				desc="Nobody in this workspace can ask it until it is turned on again. The key, the cap and the conversations are kept."
				action="Turn off"
				onConfirm={async () => {
					if (s)
						await save.mutateAsync({ on: false, provider: s.provider, model: s.model, capCents: s.capCents })
				}}
			/>
		</>
	)
}

/** Settings, This installation: the assistant's switch for every workspace. */
export function PlatformAssistant() {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const q = useQuery(assistantSettingsQuery(w.id))
	const set = useMutation({
		mutationFn: (enabled: boolean) => api('/api/v1/platform/assistant', { method: 'PUT', body: { enabled } }),
		onSuccess: () => qc.invalidateQueries({ queryKey: ['assistant'] }),
	})
	const on = !!q.data?.installationOn
	return (
		<>
			<LineRow
				label="The assistant for workspaces"
				tip="On by default. AI clients (MCP) have their own switch."
				sub={
					on
						? 'Workspaces may use the assistant. Each stays off until its owner or admin sets it up.'
						: 'No workspace here can use the assistant.'
				}
			>
				<Switch
					aria-label="The assistant on this installation"
					checked={on}
					disabled={!q.data || set.isPending}
					onCheckedChange={(v) => set.mutate(v)}
				/>
			</LineRow>
			<FormError>{set.error?.message}</FormError>
		</>
	)
}
