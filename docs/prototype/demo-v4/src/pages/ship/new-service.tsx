// New service wizard (demo v2's wizard): Source, Configure, Review, then the
// deploy runs step by step and the new service is added to the workspace.
import { CircleCheckIcon, RocketIcon } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Textarea } from '@/components/ui/textarea'
import { Icon } from '@/lib/icons'
import { cn } from '@/lib/utils'
import { Hint } from '../../components/kit'
import { StepRunner } from '../../components/steps'
import type { Service } from '../../data/types'
import { useApp } from '../../state'
import { CheckList, Pick } from './common'
import { ComposeImportDialog } from './compose-import'

const SOURCES: [key: string, title: string, desc: string, icon: string][] = [
	['git', 'Git repository', 'GitHub, GitLab, Gitea or any Git URL. Builds on every push.', 'ph-git-branch'],
	['image', 'Docker image', 'Any public or private registry image.', 'ph-cube'],
	['compose', 'Docker Compose', 'Paste or upload a Compose file and the small files it mounts. Each part becomes a service, staged until the first deploy.', 'ph-stack'],
	['template', 'Template', 'WordPress, n8n, Ghost and 20+ more.', 'ph-squares-four'],
	['database', 'Database', 'PostgreSQL, MySQL, MariaDB, Redis, MongoDB, ClickHouse.', 'ph-database'],
	['import', 'Import from another platform', 'Dokploy, Coolify, CapRover, or a server over SSH.', 'ph-arrow-square-in'],
]

const TPL_IMAGE: Record<string, [image: string, type: string, port: number]> = {
	WordPress: ['wordpress:php8.3-fpm-alpine', 'wordpress', 80],
	WooCommerce: ['wordpress:php8.3-fpm-alpine', 'wordpress', 80],
	n8n: ['n8nio/n8n:stable', 'n8n', 5678],
	Plausible: ['ghcr.io/plausible/community-edition:v3', 'plausible', 8000],
}

const slug = (t: string) => t.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '')

export function NewServiceDialog({ open, onOpenChange, template }: { open: boolean; onOpenChange: (o: boolean) => void; template?: string }) {
	const { ws, update, go } = useApp()
	const [step, setStep] = useState(template ? 1 : 0)
	const [src, setSrc] = useState(template ? 'template' : 'git')
	const [running, setRunning] = useState<'no' | 'run' | 'done'>('no')
	const [repo, setRepo] = useState('harbourpine/customer-portal')
	const [name, setName] = useState(template ? slug(template) : 'customer-portal-2')
	const [image, setImage] = useState(template ? (TPL_IMAGE[template]?.[0] ?? `${slug(template)}:latest`) : 'ghcr.io/you/app:latest')
	const [where, setWhere] = useState(() => `${ws.projects[0]?.id}|${ws.projects[0]?.envs[0]}`)
	const [srv, setSrv] = useState('auto')
	const [addr, setAddr] = useState('')
	const [newId, setNewId] = useState('')
	const [compose, setCompose] = useState(false)

	const roomiest = [...ws.servers].filter((s) => s.role !== 'Builds').sort((a, b) => a.cpu + a.mem - (b.cpu + b.mem))[0]
	const target = srv === 'auto' ? roomiest?.id : srv
	const builder = ws.servers.find((s) => s.role === 'Builds')?.name ?? target
	const isGit = src === 'git'
	const reset = () => {
		setStep(template ? 1 : 0)
		setSrc(template ? 'template' : 'git')
		setRunning('no')
		setNewId('')
	}
	const close = (o: boolean) => {
		if (running === 'run') return
		onOpenChange(o)
		if (!o) setTimeout(reset, 200)
	}

	const review = isGit
		? [
				`Clone ${repo} at main`,
				`Build with Railpack on ${builder} (detected Next.js)`,
				`Run on ${target} with 1 CPU and 1 GB memory limits`,
				'Health check GET / every 30 s, roll back automatically if it fails',
				'HTTPS for the address, renewed automatically',
				'Nightly settings backup (no volumes to back up)',
				'Deploy automatically on every push to main',
				'Preview environment for each pull request',
			]
		: [
				`Pull ${image}`,
				`Run on ${target} with 1 CPU and 1 GB memory limits`,
				'Health check GET / every 30 s, roll back automatically if it fails',
				'HTTPS for the address, renewed automatically',
				template ? `Smart defaults for ${template}: caching, safe updates, nightly backups of its data and files` : 'Nightly backup of settings and any volumes',
				'Check for a new image every night and update with a safety net',
			]
	const runSteps = isGit
		? ['Cloning repository', 'Building image (cache hit 82%)', `Starting container on ${target}`, 'Health check passed', 'Issuing HTTPS certificate']
		: [`Pulling ${image}`, `Starting container on ${target}`, 'Health check passed', 'Issuing HTTPS certificate']

	const finish = () => {
		const [project, env] = where.split('|')
		const id = ws.services.some((s) => s.id === name) ? `${name}-${Date.now() % 1000}` : name
		const tpl = template ? TPL_IMAGE[template] : undefined
		const svc: Service = {
			id,
			name,
			title: template ?? name,
			project,
			env,
			kind: 'app',
			type: isGit ? 'next' : (tpl?.[1] ?? 'static'),
			status: 'healthy',
			url: addr || `${name}.stackstead.example`,
			urls: [addr || `${name}.stackstead.example`],
			server: target ?? '',
			source: isGit ? { type: 'git', repo, branch: 'main', provider: 'GitHub' } : { type: 'image', image },
			builder: isGit ? 'Railpack' : 'Docker image',
			port: isGit ? 3000 : (tpl?.[2] ?? 80),
			replicas: 1,
			cpu: 2,
			memMb: 120,
			memLimitMb: 1024,
			cpuLimit: 1,
			p95: 180,
			rps: 0,
			errRate: 0,
			uptime30: 100,
			backup: { db: 'na', files: 'na', settings: 'ok' },
			volumes: [],
			lastDeploy: null,
		}
		update((w) => {
			w.services.push(svc)
			w.activity.unshift({ t: 'now', day: 'Today', actor: 'user', who: 'Kingsley', what: 'created a new service', target: name })
		})
		setNewId(id)
		setRunning('done')
		toast.success(`${name} is live at ${svc.url}.`)
	}

	const steps = ['Source', 'Configure', 'Review']
	return (
		<>
		<Dialog open={open} onOpenChange={close}>
			<DialogContent className="gap-0 p-0 sm:max-w-3xl">
				<DialogHeader className="border-b px-5 py-3">
					<DialogTitle>{template ? `New service from ${template}` : 'New service'}</DialogTitle>
					<DialogDescription className="sr-only">Choose a source, configure it, then review and deploy.</DialogDescription>
					<ol className="mt-1 flex flex-wrap items-center gap-2 text-[13px]">
						{steps.map((s, i) => (
							<li key={s} className={cn('inline-flex items-center gap-1.5', i === step ? 'font-semibold' : 'text-muted-foreground')}>
								<span
									className={cn(
										'grid size-5 place-items-center rounded-full text-[11px]',
										i < step ? 'bg-emerald-500 text-white' : i === step ? 'bg-foreground text-background' : 'bg-muted',
									)}
								>
									{i < step ? <Icon name="ph-check" className="size-3" /> : i + 1}
								</span>
								{s}
								{i < 2 && <Icon name="ph-caret-right" className="size-3.5 text-muted-foreground" />}
							</li>
						))}
					</ol>
				</DialogHeader>

				<div className="max-h-[65dvh] overflow-y-auto">
					{step === 0 && (
						<div className="grid gap-2 p-5 sm:grid-cols-2">
							{SOURCES.map(([k, t, d, ic]) => (
								<button
									key={k}
									type="button"
									onClick={() => {
										if (k === 'template') {
											close(false)
											go('#/templates')
											return
										}
										if (k === 'database') {
											close(false)
											go('#/databases')
											return
										}
										if (k === 'compose') {
											close(false)
											setCompose(true)
											return
										}
										if (k === 'import') {
											toast('Import reads the other platform, lists what it found and copies nothing until you confirm.')
											return
										}
										setSrc(k)
										setStep(1)
									}}
									className="flex items-start gap-3 rounded-lg border p-3 text-left hover:border-foreground/40 hover:bg-muted/40"
								>
									<Icon name={ic} className="mt-0.5 size-5 text-muted-foreground" />
									<span>
										<span className="block text-[13px] font-semibold">{t}</span>
										<span className="text-[12px] text-muted-foreground">{d}</span>
									</span>
								</button>
							))}
						</div>
					)}

					{step === 1 && (
						<div className="grid gap-4 p-5 sm:grid-cols-2">
							{isGit ? (
								<>
									<div className="space-y-1.5 sm:col-span-2">
										<Label>Repository</Label>
										<Pick className="w-full" label="Repository" value={repo} onChange={setRepo} options={['harbourpine/customer-portal', 'harbourpine/booking-api', 'harbourpine/status']} />
										<Hint>Connected through the Harbour &amp; Pine GitHub App. Only repositories you granted are listed.</Hint>
									</div>
									<div className="space-y-1.5">
										<Label>Branch</Label>
										<Pick className="w-full" label="Branch" options={['main', 'develop']} />
									</div>
									<div className="space-y-1.5">
										<Label htmlFor="ns-root">Root directory</Label>
										<Input id="ns-root" className="font-mono" defaultValue="/" />
									</div>
									<div className="space-y-1.5">
										<Label>How to build</Label>
										<Pick className="w-full" label="How to build" options={['Detect automatically (Railpack)', 'Dockerfile', 'Static files']} />
										<p className="flex items-center gap-1 text-[12px] text-emerald-700 dark:text-emerald-400">
											<CircleCheckIcon className="size-3.5" /> Detected Next.js 16, Node 24, pnpm
										</p>
									</div>
									<div className="space-y-1.5">
										<Label htmlFor="ns-port">Port the app listens on</Label>
										<Input id="ns-port" defaultValue="3000" />
									</div>
								</>
							) : (
								<div className="space-y-1.5 sm:col-span-2">
									<Label htmlFor="ns-image">Image</Label>
									<Input id="ns-image" className="font-mono" value={image} onChange={(e) => setImage(e.target.value)} />
									{template && <Hint>The {template} template sets up backups, health checks, HTTPS and resource limits for you.</Hint>}
								</div>
							)}
							<div className="space-y-1.5">
								<Label htmlFor="ns-name">Name</Label>
								<Input id="ns-name" className="font-mono" value={name} onChange={(e) => setName(slug(e.target.value) || 'app')} />
							</div>
							<div className="space-y-1.5">
								<Label>Project / environment</Label>
								<Pick
									className="w-full"
									label="Project and environment"
									value={where}
									onChange={setWhere}
									options={ws.projects.flatMap((p) => p.envs.map((e): [string, string] => [`${p.id}|${e}`, `${p.name} / ${e}`]))}
								/>
							</div>
							<div className="space-y-1.5 sm:col-span-2">
								<Label>Server</Label>
								<Pick
									className="w-full"
									label="Server"
									value={srv}
									onChange={setSrv}
									options={[['auto', `Choose automatically (${roomiest?.name} has most room)`], ...ws.servers.filter((s) => s.role !== 'Builds').map((s): [string, string] => [s.id, s.name])]}
								/>
							</div>
							<div className="space-y-1.5 sm:col-span-2">
								<Label htmlFor="ns-addr">Address</Label>
								<Input id="ns-addr" value={addr} onChange={(e) => setAddr(e.target.value.trim())} placeholder="app.yourdomain.com (optional, a free *.stackstead.example address is used otherwise)" />
							</div>
							<div className="space-y-1.5 sm:col-span-2">
								<Label htmlFor="ns-env">Environment variables</Label>
								<Textarea id="ns-env" rows={3} className="font-mono text-[13px]" placeholder="Paste a .env file or KEY=value lines" />
							</div>
						</div>
					)}

					{step === 2 && (
						<div className="space-y-4 p-5">
							<p className="text-[13px]">Here is what will happen. Nothing is created until you press Deploy.</p>
							<CheckList items={review} />
							{running !== 'no' && <StepRunner steps={runSteps} onDone={() => running === 'run' && finish()} />}
						</div>
					)}
				</div>

				<DialogFooter className="m-0 flex-row justify-between px-5 py-3 sm:justify-between">
					{step > 0 && running === 'no' && !(template && step === 1) ? (
						<Button variant="ghost" onClick={() => setStep(step - 1)}>
							Back
						</Button>
					) : (
						<span />
					)}
					{step === 1 && <Button onClick={() => setStep(2)}>Review</Button>}
					{step === 2 &&
						(running === 'done' ? (
							<Button
								onClick={() => {
									close(false)
									go(`#/service/${newId}`)
								}}
							>
								Open {name}
							</Button>
						) : (
							<Button disabled={running === 'run'} onClick={() => setRunning('run')}>
								<RocketIcon data-icon="inline-start" />
								Deploy
							</Button>
						))}
				</DialogFooter>
			</DialogContent>
		</Dialog>
		<ComposeImportDialog open={compose} onOpenChange={setCompose} />
		</>
	)
}
