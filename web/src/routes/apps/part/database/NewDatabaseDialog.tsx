// New managed database in an environment: PostgreSQL 16, 17 or 18 (optionally
// with pgvector), MariaDB 12.3 or 11.8 and MySQL 8.4 (decision 0020), Redis 8
// or Valkey 9 (#864), from internal/databases. It is created empty and
// staged: it starts with the environment's next deploy. Owners and admins
// only (database.create).
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { useEffect, useId, useState } from 'react'
import { toast } from 'sonner'
import { projectsQuery } from '@/api/apps'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { Pick } from '@/components/confirm'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import {
	Dialog,
	DialogContent,
	DialogDescription,
	DialogFooter,
	DialogHeader,
	DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group'
import { Spinner } from '@/components/ui/spinner'
import { cn } from '@/lib/utils'
import { partHref } from '@/routes/apps/PartChoice'
import {
	CLICKHOUSE_VERSIONS,
	type Engine,
	MARIADB_NEW_VERSIONS,
	MYSQL_VERSIONS,
	mysqlLike,
	POSTGRES_VERSIONS,
	redisLike,
} from '@/routes/apps/part/database/queries'
import { atLeast, useCurrentWorkspace } from '@/workspace'

const POLICIES = [
	'noeviction',
	'allkeys-lru',
	'allkeys-lfu',
	'allkeys-random',
	'volatile-lru',
	'volatile-lfu',
	'volatile-random',
	'volatile-ttl',
]
const PERSISTENCE: [string, string, string][] = [
	['rdb', 'Snapshots (rdb)', 'Saved every few minutes.'],
	['aof', 'Every write (aof)', 'Nothing is lost, a little slower.'],
	['none', 'None', 'A restart empties it: a cache.'],
]

/** The version an engine starts at when it is chosen: the newest offered. */
const FIRST_VERSION: Record<Engine, string> = {
	postgres: '18',
	redis: '8',
	valkey: '9',
	mariadb: MARIADB_NEW_VERSIONS[0],
	mysql: MYSQL_VERSIONS[0],
	clickhouse: CLICKHOUSE_VERSIONS[0],
}

/** A row of radio choices, each with a visible label that is also its accessible name. */
export function Choices({
	label,
	value,
	onChange,
	options,
}: {
	label: string
	value: string
	onChange: (v: string) => void
	options: [value: string, label: string, help?: string][]
}) {
	const uid = useId()
	return (
		<RadioGroup
			value={value}
			onValueChange={(v) => onChange(String(v))}
			aria-label={label}
			className="flex flex-wrap gap-1.5"
		>
			{options.map(([v, l, help]) => (
				<label
					key={v}
					htmlFor={`${uid}-${v}`}
					className={cn(
						'flex min-w-0 cursor-pointer items-start gap-2.75 rounded-11 border border-line px-3.25 py-2.5 text-ui hover:bg-fill',
						// A choice with its reason is a row of its own; short ones sit side by side.
						help && 'w-full',
						value === v && 'border-brand bg-brand-soft hover:bg-brand-soft',
					)}
				>
					<RadioGroupItem id={`${uid}-${v}`} value={v} aria-label={l} className="mt-0.5" />
					<span>
						<span className="font-medium">{l}</span>
						{help && <span className="block text-note text-ink-3">{help}</span>}
					</span>
				</label>
			))}
		</RadioGroup>
	)
}

/** The new-database dialog; envId preselects the environment. */
export function NewDatabaseDialog({
	envId,
	open,
	onOpenChange,
}: {
	envId?: string
	open: boolean
	onOpenChange: (open: boolean) => void
}) {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const navigate = useNavigate()
	const projects = useQuery({ ...projectsQuery(w.id), enabled: open })
	const envs = (projects.data ?? []).flatMap((p) =>
		p.environments.map((e) => [e.id, `${p.name} / ${e.name}`] as [string, string]),
	)
	const [env, setEnv] = useState(envId ?? '')
	const [name, setName] = useState('')
	const [engine, setEngine] = useState<Engine>('postgres')
	const [version, setVersion] = useState<string>('18')
	const [vector, setVector] = useState(false)
	const [policy, setPolicy] = useState('noeviction')
	const [persistence, setPersistence] = useState('rdb')
	const [maxMb, setMaxMb] = useState('')
	const target = envId ?? (env || envs[0]?.[0] || '')

	useEffect(() => {
		if (!open) return
		setEnv(envId ?? '')
		setName('')
		setEngine('postgres')
		setVersion('18')
		setVector(false)
		setPolicy('noeviction')
		setPersistence('rdb')
		setMaxMb('')
	}, [open, envId])

	const create = useMutation({
		mutationFn: () => {
			const body =
				engine === 'postgres'
					? { name: name.trim(), engine, version, extensions: vector ? ['pgvector'] : [] }
					: mysqlLike(engine) || engine === 'clickhouse'
						? { name: name.trim(), engine, version }
						: {
								name: name.trim(),
								engine,
								version: engine === 'valkey' ? '9' : '8',
								redis: {
									policy,
									persistence,
									...(Number(maxMb) > 0 ? { maxmemoryBytes: Math.round(Number(maxMb) * 1024 * 1024) } : {}),
								},
							}
			return api<{ id: string }>(`/api/v1/workspaces/${w.id}/environments/${target}/databases`, {
				method: 'POST',
				body,
			})
		},
		onSuccess: async (r) => {
			await qc.invalidateQueries({ queryKey: ['projects', w.id] })
			toast.success(`Created ${name.trim()}. It starts with the next deploy of its environment.`)
			onOpenChange(false)
			// A database is a part of its app: open its settings there.
			const fresh = await qc.fetchQuery(projectsQuery(w.id))
			const href = partHref(fresh, w.id, r.id)
			if (href) navigate({ href })
		},
	})
	const admin = atLeast(w.role, 'admin')
	const memOk = maxMb === '' || Number(maxMb) > 0
	const ok = admin && !!target && !!name.trim() && memOk

	return (
		<Dialog
			open={open}
			onOpenChange={(o) => {
				if (!o) create.reset()
				onOpenChange(o)
			}}
		>
			<DialogContent icon="database">
				<DialogHeader>
					<DialogTitle>New database</DialogTitle>
					<DialogDescription>
						A real, full database beside the app, reachable only by its own parts. It starts new and empty
						with the next deploy.
					</DialogDescription>
				</DialogHeader>
				{!admin ? (
					<p className="text-ui text-ink-3">
						Only owners and admins can add databases. Ask one to add it, then link it to your app.
					</p>
				) : (
					<form
						className="grid gap-4 text-ui"
						onSubmit={(e) => {
							e.preventDefault()
							if (ok) create.mutate()
						}}
					>
						{!envId && (
							<div className="grid gap-1.5">
								<span className="font-medium">Project and environment</span>
								{envs.length ? (
									<Pick
										label="Project and environment"
										value={target}
										onChange={setEnv}
										options={envs}
										className="w-full"
									/>
								) : (
									<p className="text-ink-3">
										{projects.isPending
											? 'Loading projects.'
											: 'There is no project yet. Create a project first: a database belongs to one of its environments.'}
									</p>
								)}
							</div>
						)}
						<div className="grid gap-1.5">
							<label htmlFor="db-name" className="font-medium">
								Name
							</label>
							<Input
								id="db-name"
								value={name}
								onChange={(e) => setName(e.target.value)}
								placeholder={redisLike(engine) ? 'cache' : 'app-db'}
								autoComplete="off"
								className="font-mono"
							/>
							<p className="text-note text-ink-3">
								The app's parts reach it by this name. Lowercase letters, digits and hyphens.
							</p>
						</div>
						<div className="grid gap-1.5">
							<span className="font-medium">Engine</span>
							<Choices
								label="Engine"
								value={engine}
								onChange={(v) => {
									setEngine(v as Engine)
									setVersion(FIRST_VERSION[v as Engine])
								}}
								options={[
									['postgres', 'PostgreSQL', 'Relational data: tables, queries and transactions.'],
									['mariadb', 'MariaDB', 'For apps written for MySQL: WordPress and many PHP apps.'],
									['mysql', 'MySQL', "Oracle's own MySQL, for apps that need it rather than MariaDB."],
									['redis', 'Redis', "Redis Ltd's own in-memory store, for caches, queues and sessions."],
									[
										'valkey',
										'Valkey',
										'The open-source fork of Redis, run by the Linux Foundation: the same commands, and apps connect the same way.',
									],
									[
										'clickhouse',
										'ClickHouse',
										'For analytics apps that store every visit or event: Countlytics, Plausible, Umami. Needs 1 GB of memory at least.',
									],
								]}
							/>
						</div>
						{engine === 'postgres' ? (
							<div className="flex flex-wrap items-end gap-4">
								<div className="grid gap-1.5">
									<span className="font-medium">Version</span>
									<Choices
										label="PostgreSQL version"
										value={version}
										onChange={setVersion}
										options={POSTGRES_VERSIONS.map((v) => [v, v])}
									/>
								</div>
								<label htmlFor="db-pgvector" className="flex items-center gap-2 pb-2">
									<Checkbox
										id="db-pgvector"
										checked={vector}
										onCheckedChange={(on) => setVector(!!on)}
										aria-label="With pgvector"
									/>
									With pgvector
								</label>
							</div>
						) : engine === 'clickhouse' ? (
							<div className="grid gap-1.5">
								<span className="font-medium">Version</span>
								<Choices
									label="ClickHouse version"
									value={version}
									onChange={setVersion}
									options={CLICKHOUSE_VERSIONS.map((v) => [v, v])}
								/>
							</div>
						) : mysqlLike(engine) ? (
							<div className="grid gap-1.5">
								<span className="font-medium">Version</span>
								<Choices
									label={engine === 'mysql' ? 'MySQL version' : 'MariaDB version'}
									value={version}
									onChange={setVersion}
									options={(engine === 'mysql' ? MYSQL_VERSIONS : MARIADB_NEW_VERSIONS).map((v) => [v, v])}
								/>
							</div>
						) : (
							<>
								<p>
									<span className="font-medium">Version</span>{' '}
									<span>{engine === 'valkey' ? 'Valkey 9' : 'Redis 8'}</span>
								</p>
								<div className="grid gap-1.5">
									<span className="font-medium">Persistence</span>
									<Choices
										label="Persistence"
										value={persistence}
										onChange={setPersistence}
										options={PERSISTENCE}
									/>
								</div>
								<div className="flex flex-wrap gap-4">
									<div className="grid gap-1.5">
										<span className="font-medium">When memory is full</span>
										<Pick
											label="Eviction policy"
											value={policy}
											onChange={setPolicy}
											options={POLICIES.map((p) => [p, p])}
											className="w-44"
										/>
									</div>
									<div className="grid gap-1.5">
										<label htmlFor="db-maxmem" className="font-medium">
											Memory limit (MB)
										</label>
										<Input
											id="db-maxmem"
											value={maxMb}
											onChange={(e) => setMaxMb(e.target.value.replace(/[^\d]/g, ''))}
											placeholder="No limit"
											inputMode="numeric"
											className="w-28"
										/>
									</div>
								</div>
								<p className="text-note text-ink-3">
									noeviction is safest for data you need; allkeys-lru suits a cache.
								</p>
							</>
						)}
						<FormError>{create.error?.message}</FormError>
						<DialogFooter>
							<Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
								Cancel
							</Button>
							<Button type="submit" disabled={!ok || create.isPending}>
								{create.isPending && <Spinner data-icon="inline-start" />}
								Create database
							</Button>
						</DialogFooter>
					</form>
				)}
			</DialogContent>
		</Dialog>
	)
}
