// Compose import: paste or upload a Compose file, plus the small files it
// mounts; see the plan (the services it makes and a report grouped by level)
// before anything is written; choose which databases become managed ones;
// then import it, staged. Import again compares the file with what the
// environment has and stages only the differences. Variable values never
// appear: the plan carries names only (internal/compose PlannedVar).
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { UploadIcon, XIcon } from 'lucide-react'
import { type ChangeEvent, useEffect, useState } from 'react'
import { toast } from 'sonner'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { Table } from '@/components/table'
import { Tag } from '@/components/tag'
import { Button } from '@/components/ui/button'
import {
	Dialog,
	DialogContent,
	DialogDescription,
	DialogFooter,
	DialogHeader,
	DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Spinner } from '@/components/ui/spinner'
import { Textarea } from '@/components/ui/textarea'
import { LetRead } from '@/routes/apps/let-read'
import { Choices } from '@/routes/apps/part/database/NewDatabaseDialog'
import { ToneWord } from '@/routes/apps/part/tone'
import { atLeast, useCurrentWorkspace } from '@/workspace'

/** A report line's level (internal/compose: Info, Warn, Unsupported). */
type Level = 'info' | 'warn' | 'unsupported'

/** What the plan says about one Compose service. */
type PlannedService = {
	name: string
	image: string
	tag: string
	variables: { name: string; secret: boolean; asFile?: string }[] | null
	dependsOn?: string[]
}

/** POST .../compose/plan. */
type ImportPlan = {
	services: PlannedService[] | null
	databases: { name: string; engine: string; version: string }[] | null
	report: { level: Level | string; text: string }[] | null
}

/** POST .../compose/import. */
/** By part: the app's shared values it now reads, and others it could read if let (#1244). */
type Joined = {
	reads?: Record<string, string[]> | null
	could?: Record<string, string[]> | null
	ids?: Record<string, string> | null
}
type Imported = { created: string[] | null } & Joined
/** POST .../compose/reimport. */
type Reimported = {
	added: number
	changed: number
	notes: string[] | null
	/** Parts' own empty values in the way of the one for every part, and their names (#2479). */
	unused?: string[] | null
	unusedNames?: string[] | null
} & Joined

/** Says what each part put in the app's deploy group reads, and what it could. */
const joinedNotes = (j: Joined) => [
	...Object.entries(j.reads ?? {}).map(([p, n]) => `${p} reads ${n.join(', ')} from its next deploy.`),
	...Object.entries(j.could ?? {}).map(
		([p, n]) => `${p} could also read ${n.join(', ')}, limited to other parts by hand.`,
	),
]

/** The values each part could read if the person lets it, with its id. */
const offersOf = (j: Joined) =>
	Object.entries(j.could ?? {})
		.filter(([p]) => j.ids?.[p])
		.map(([part, names]) => ({ part, id: j.ids?.[part] ?? '', names }))

const LEVELS: [Level, string, string][] = [
	['unsupported', 'err', 'Not supported'],
	['warn', 'warn', 'Warning'],
	['info', 'idle', 'Info'],
]
const MAX_FILE = 256 * 1024
const ENGINE: Record<string, string> = {
	postgres: 'PostgreSQL',
	redis: 'Redis',
	mariadb: 'MariaDB',
	mysql: 'MySQL',
	valkey: 'Valkey',
	clickhouse: 'ClickHouse',
}

type Extra = { key: number; name: string; content: string }

/** The Compose import dialog; again is Import again into an environment that has services. */
export function ComposeImportDialog({
	envId,
	open,
	onOpenChange,
	again,
}: {
	envId: string
	open: boolean
	onOpenChange: (open: boolean) => void
	again?: boolean
}) {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const admin = atLeast(w.role, 'admin')
	const [text, setText] = useState('')
	const [extras, setExtras] = useState<Extra[]>([])
	const [managed, setManaged] = useState<Record<string, boolean>>({})
	const [step, setStep] = useState<'file' | 'plan' | 'done'>('file')
	const [fileError, setFileError] = useState('')
	const [result, setResult] = useState<{
		line: string
		notes: string[]
		offers?: { part: string; id: string; names: string[] }[]
		unused?: { ids: string[]; names: string[] }
	} | null>(null)
	const use = useMutation({
		mutationFn: (ids: string[]) =>
			api(`/api/v1/workspaces/${w.id}/environments/${envId}/variables/use-shared`, {
				method: 'POST',
				body: { ids },
			}),
		onSuccess: () =>
			Promise.all([
				qc.invalidateQueries({ queryKey: ['environments', w.id, envId, 'variables'] }),
				qc.invalidateQueries({ queryKey: ['staged', w.id, envId] }),
				qc.invalidateQueries({ queryKey: ['services', w.id] }),
			]),
	})
	const reset = use.reset
	const base = `/api/v1/workspaces/${w.id}/environments/${envId}/compose`
	const files = () =>
		Object.fromEntries(extras.filter((x) => x.name.trim()).map((x) => [x.name.trim(), x.content]))

	useEffect(() => {
		if (open) return
		setText('')
		setExtras([])
		setManaged({})
		setStep('file')
		setFileError('')
		setResult(null)
		reset()
	}, [open, reset])

	const plan = useMutation({
		mutationFn: () =>
			api<ImportPlan>(`${base}/plan`, { method: 'POST', body: { file: text, files: files() } }),
		onSuccess: (p) => {
			// Owners and admins get managed databases by default; others import them as apps.
			setManaged(Object.fromEntries((p.databases ?? []).map((d) => [d.name, admin && !again])))
			setStep('plan')
		},
	})
	const run = useMutation({
		mutationFn: async () => {
			if (again) {
				const r = await api<Reimported>(`${base}/reimport`, {
					method: 'POST',
					body: { file: text, files: files() },
				})
				return {
					line: `${r.added} added, ${r.changed} changed, staged.`,
					notes: [...(r.notes ?? []), ...joinedNotes(r)],
					offers: offersOf(r),
					unused: r.unused?.length ? { ids: r.unused, names: r.unusedNames ?? [] } : undefined,
				}
			}
			const choices = Object.fromEntries(
				Object.entries(managed)
					.filter(([, on]) => on)
					.map(([n]) => [n, 'managed']),
			)
			const r = await api<Imported>(`${base}/import`, {
				method: 'POST',
				body: { file: text, files: files(), choices },
			})
			const n = r.created?.length ?? 0
			return {
				line: `Made ${n} service${n === 1 ? '' : 's'}, staged. Nothing runs until the first deploy.`,
				notes: joinedNotes(r),
				offers: offersOf(r),
			}
		},
		onSuccess: async (r) => {
			setResult(r)
			setStep('done')
			toast.success(again ? r.line : 'Imported. Nothing runs until the first deploy.')
			await Promise.all([
				qc.invalidateQueries({ queryKey: ['projects', w.id] }),
				qc.invalidateQueries({ queryKey: ['staged', w.id, envId] }),
			])
		},
	})

	const readCompose = async (e: ChangeEvent<HTMLInputElement>) => {
		const f = e.target.files?.[0]
		e.target.value = ''
		if (!f) return
		setText(await f.text())
	}
	const addFiles = async (e: ChangeEvent<HTMLInputElement>) => {
		const list = Array.from(e.target.files ?? [])
		e.target.value = ''
		setFileError('')
		const added: Extra[] = []
		for (const f of list) {
			if (f.size > MAX_FILE) {
				setFileError(
					`${f.name} is larger than 256 KB. Only small text files can be added; use a volume for bigger ones.`,
				)
				continue
			}
			added.push({ key: Date.now() + added.length, name: f.name, content: await f.text() })
		}
		setExtras((x) => [...x, ...added])
	}

	const p = plan.data
	const dbNames = new Set((p?.databases ?? []).map((d) => d.name))

	return (
		<Dialog open={open} onOpenChange={onOpenChange}>
			<DialogContent icon="layers" wide>
				<DialogHeader>
					<DialogTitle>{again ? 'Import the Compose file again' : 'Import a Compose file'}</DialogTitle>
					<DialogDescription>
						{again
							? 'Compares the file with what this environment has now and stages only the differences. Variables are never overwritten.'
							: 'Each service in the file becomes a Stackstead service. Everything is staged: nothing runs until the first deploy.'}
					</DialogDescription>
				</DialogHeader>

				{step === 'file' && (
					<div className="grid gap-4 text-ui">
						<div className="grid gap-1.5">
							<div className="flex flex-wrap items-center justify-between gap-2">
								<label htmlFor="compose-text" className="font-medium">
									Compose file
								</label>
								<label className="inline-flex cursor-pointer items-center gap-1.5 text-note font-medium underline underline-offset-2">
									<UploadIcon className="size-3.5" />
									Upload a file
									<input
										type="file"
										accept=".yml,.yaml,text/yaml"
										className="sr-only"
										aria-label="Upload a Compose file"
										onChange={readCompose}
									/>
								</label>
							</div>
							<Textarea
								id="compose-text"
								value={text}
								onChange={(e) => setText(e.target.value)}
								placeholder={'services:\n  web:\n    image: ghcr.io/your-org/web:1.0'}
								className="min-h-56 font-mono text-note"
								spellCheck={false}
							/>
						</div>
						<div className="grid gap-1.5">
							<span className="font-medium">Files it mounts</span>
							{extras.length === 0 ? (
								<p className="text-ink-3">No files added.</p>
							) : (
								<ul className="grid gap-1.5">
									{extras.map((x) => (
										<li key={x.key} className="flex items-center gap-2">
											<Input
												value={x.name}
												onChange={(e) =>
													setExtras((all) =>
														all.map((y) => (y.key === x.key ? { ...y, name: e.target.value } : y)),
													)
												}
												aria-label="File name, as the Compose file names it"
												className="h-8 max-w-72 font-mono text-note"
											/>
											<span className="text-note text-ink-3">{Math.ceil(x.content.length / 1024)} KB</span>
											<Button
												size="icon-sm"
												variant="ghost"
												aria-label={`Remove ${x.name}`}
												onClick={() => setExtras((all) => all.filter((y) => y.key !== x.key))}
											>
												<XIcon />
											</Button>
										</li>
									))}
								</ul>
							)}
							<label className="inline-flex w-fit cursor-pointer items-center gap-1.5 rounded-md border px-2.5 py-1 font-medium">
								<UploadIcon className="size-3.5" />
								Add files
								<input
									type="file"
									multiple
									className="sr-only"
									aria-label="Add files it mounts"
									onChange={addFiles}
								/>
							</label>
							<FormError>{fileError}</FormError>
							<p className="text-note text-ink-3">
								Small text files only (up to 256 KB each), such as nginx.conf, named as the Compose file names
								them (for example config/nginx.conf). Stackstead never reads files from the control server.
							</p>
						</div>
						<FormError>{plan.error?.message}</FormError>
					</div>
				)}

				{step === 'plan' && p && (
					<div className="grid max-h-150 gap-4 overflow-y-auto text-ui">
						<div>
							<p className="mb-2 font-medium">{again ? 'Services in the file' : 'Services it will make'}</p>
							<div className="overflow-x-auto rounded-md border">
								<Table
									rows={p.services ?? []}
									rowKey={(s) => s.name}
									empty="The file has no services that can be made."
									cols={[
										{
											id: 'name',
											h: 'Service',
											cell: (s) => <span className="font-mono text-note">{s.name}</span>,
										},
										{
											id: 'image',
											h: 'Image',
											cell: (s) => (
												<span className="font-mono text-note break-all">
													{s.image}:{s.tag}
												</span>
											),
										},
										{
											id: 'vars',
											h: 'Variables',
											cell: (s) =>
												s.variables?.length ? (
													<span className="flex flex-wrap gap-1">
														{s.variables.map((v) => (
															<span key={v.name} className="inline-flex items-center gap-1">
																<span className="font-mono text-note">{v.name}</span>
																{v.secret && <Tag>Secret</Tag>}
															</span>
														))}
													</span>
												) : (
													<span className="text-ink-3">None</span>
												),
										},
										{
											id: 'becomes',
											h: 'Becomes',
											cell: (s) => {
												const db = p.databases?.find((d) => d.name === s.name)
												if (!db || again) return 'An app'
												const what = `${ENGINE[db.engine] ?? db.engine} ${db.version}`
												if (!admin)
													return (
														<span>
															An app
															<span className="block text-note text-ink-3">
																An owner or admin can make it a managed {what}.
															</span>
														</span>
													)
												return (
													<Choices
														label={`${s.name} becomes`}
														value={managed[s.name] ? 'managed' : 'app'}
														onChange={(v) => setManaged((m) => ({ ...m, [s.name]: v === 'managed' }))}
														options={[
															['managed', 'Managed database'],
															['app', 'As an app'],
														]}
													/>
												)
											},
										},
									]}
								/>
							</div>
							{dbNames.size > 0 && admin && !again && (
								<p className="mt-1.5 text-note text-ink-3">
									A managed database starts new and empty, with its own password; apps that depend on it get
									its address. Copy your data in after the import.
								</p>
							)}
						</div>
						<div className="grid gap-3">
							<p className="font-medium">Report</p>
							{(p.report ?? []).length === 0 && (
								<p className="text-ink-3">Everything in the file maps to Stackstead as it is.</p>
							)}
							{LEVELS.map(([level, tone, label]) => {
								const lines = (p.report ?? []).filter((l) => l.level === level)
								if (!lines.length) return null
								return (
									<fieldset key={level} aria-label={label} className="grid gap-1">
										<legend className="mb-1">
											<ToneWord tone={tone}>
												{label} ({lines.length})
											</ToneWord>
										</legend>
										<ul className="grid gap-1 pl-4">
											{lines.map((l, i) => (
												// biome-ignore lint/suspicious/noArrayIndexKey: report lines have no id and never reorder.
												<li key={i} className="list-disc">
													{l.text}
												</li>
											))}
										</ul>
									</fieldset>
								)
							})}
							<p className="text-note text-ink-3">
								Values never appear in this report. Secrets in the file are stored encrypted and shown only as
								set.
							</p>
						</div>
						<FormError>{run.error?.message}</FormError>
					</div>
				)}

				{step === 'done' && result && (
					<div className="grid gap-2 text-ui">
						<p>
							<ToneWord tone="ok">Imported</ToneWord> <span>{result.line}</span>
						</p>
						{result.notes.length > 0 && (
							<ul className="grid gap-1 pl-4">
								{result.notes.map((n) => (
									<li key={n} className="list-disc">
										{n}
									</li>
								))}
							</ul>
						)}
						{result.unused && (
							<section
								aria-label="Values not used"
								className="flex flex-wrap items-center gap-3 rounded-10 bg-warn-soft px-3 py-2.5"
							>
								<p className="min-w-0 flex-1 basis-55 wrap-anywhere">
									{use.isSuccess
										? 'The values you set for every part are used from the next deploy.'
										: `${result.unused.names.join(', ')}: empty on some parts, so the value you set for every part is not used there. The file asks for it.`}
								</p>
								{!use.isSuccess && (
									<Button
										size="sm"
										variant="outline"
										disabled={use.isPending}
										onClick={() => use.mutate(result.unused?.ids ?? [])}
									>
										Use the {result.unused.names.length === 1 ? 'value' : 'values'} for every part
									</Button>
								)}
								<FormError>{use.error?.message}</FormError>
							</section>
						)}
						{result.offers?.map((o) => (
							<LetRead key={o.id} ws={w.id} serviceId={o.id} part={o.part} who={o.part} names={o.names} />
						))}
						<p className="text-ink-3">
							Review the staged changes from the bar on the environment page, then deploy. Fix the warnings
							first if they matter for you.
						</p>
					</div>
				)}

				<DialogFooter>
					{step === 'file' && (
						<>
							<Button variant="outline" onClick={() => onOpenChange(false)}>
								Cancel
							</Button>
							<Button disabled={!text.trim() || plan.isPending} onClick={() => plan.mutate()}>
								{plan.isPending && <Spinner data-icon="inline-start" />}
								Check the file
							</Button>
						</>
					)}
					{step === 'plan' && (
						<>
							<Button
								variant="outline"
								onClick={() => {
									run.reset()
									setStep('file')
								}}
							>
								Back
							</Button>
							<Button disabled={!p?.services?.length || run.isPending} onClick={() => run.mutate()}>
								{run.isPending && <Spinner data-icon="inline-start" />}
								{again ? 'Stage the differences' : 'Import, staged'}
							</Button>
						</>
					)}
					{step === 'done' && <Button onClick={() => onOpenChange(false)}>Done</Button>}
				</DialogFooter>
			</DialogContent>
		</Dialog>
	)
}
