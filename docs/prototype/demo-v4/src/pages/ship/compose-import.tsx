// Compose import (New service, Docker Compose) and Import again (an
// environment's Services tab): paste or upload a Compose file and the small
// files it mounts (nginx.conf and the like), read the plan (the services it
// makes, with Managed database or As an app for postgres and redis images),
// and the report grouped by level: info, warning, not supported. Values never
// appear in the report. Everything is staged: nothing runs until the first
// deploy. Import again stages only what differs, and never overwrites
// variables: it notes them instead.
import { FileUpIcon, PlusIcon, XIcon } from 'lucide-react'
import { useRef, useState } from 'react'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Label } from '@/components/ui/label'
import { Textarea } from '@/components/ui/textarea'
import { Hint, SimpleTable, Status, Tag, type Tone } from '../../components/kit'
import type { Service } from '../../data/types'
import { useApp } from '../../state'
import { logActivity, memLabel, Pick, Segmented } from './common'
import { getShip, markFresh, setRequired, setVars, varsOf } from './store'

/* ---------- A small Compose reader ---------- */

export interface ComposeSvc {
	name: string
	image?: string
	build?: string
	envFile: string[]
	labels: string[]
	depends: string[]
	volumes: string[]
	ports: string[]
	env: [string, string][]
	networks: string[]
	memLimit?: string
}

export interface ComposeFile {
	services: ComposeSvc[]
	networks: string[]
	error?: string
}

const unq = (v: string) => v.trim().replace(/^['"]|['"]$/g, '')
const inlineList = (v: string) =>
	v.trim().startsWith('[')
		? v
				.trim()
				.slice(1, -1)
				.split(',')
				.map(unq)
				.filter(Boolean)
		: null

/** Reads the parts of a Compose file the import uses. Not a full YAML parser. */
export function readCompose(text: string): ComposeFile {
	const out: ComposeFile = { services: [], networks: [] }
	let top = ''
	let svc: ComposeSvc | null = null
	let k = ''
	for (const raw of text.replace(/\t/g, '  ').split(/\r?\n/)) {
		if (!raw.trim() || raw.trim().startsWith('#')) continue
		const ind = raw.length - raw.trimStart().length
		const line = raw.trim()
		if (ind === 0) {
			top = line.replace(/:.*$/, '')
			svc = null
			continue
		}
		if (top === 'networks' && ind === 2 && line.endsWith(':')) {
			out.networks.push(line.slice(0, -1))
			continue
		}
		if (top !== 'services') continue
		if (ind === 2) {
			svc = { name: line.replace(/:.*$/, ''), envFile: [], labels: [], depends: [], volumes: [], ports: [], env: [], networks: [] }
			out.services.push(svc)
			k = ''
			continue
		}
		if (!svc) continue
		if (ind === 4) {
			const i = line.indexOf(':')
			k = i < 0 ? line : line.slice(0, i)
			const v = i < 0 ? '' : line.slice(i + 1).trim()
			if (!v) continue
			const list = inlineList(v)
			if (k === 'image') svc.image = unq(v)
			else if (k === 'build') svc.build = unq(v)
			else if (k === 'env_file') svc.envFile.push(...(list ?? [unq(v)]))
			else if (k === 'depends_on') svc.depends.push(...(list ?? [unq(v)]))
			else if (k === 'mem_limit') svc.memLimit = unq(v)
			else if (k === 'ports') svc.ports.push(...(list ?? []))
			else if (k === 'networks') svc.networks.push(...(list ?? []))
			continue
		}
		if (ind >= 6) {
			const item = line.startsWith('- ') ? unq(line.slice(2)) : null
			const mapKey = !item && line.includes(':') ? line.slice(0, line.indexOf(':')).trim() : null
			const mapVal = mapKey != null ? unq(line.slice(line.indexOf(':') + 1)) : ''
			if (k === 'build' && !svc.build) svc.build = mapVal || 'context'
			if (k === 'environment') {
				if (item) {
					const j = item.indexOf('=')
					svc.env.push(j < 0 ? [item, ''] : [item.slice(0, j), item.slice(j + 1)])
				} else if (mapKey && ind === 6) svc.env.push([mapKey, mapVal])
			} else if (k === 'labels') svc.labels.push(item ?? `${mapKey}=${mapVal}`)
			else if (k === 'depends_on') {
				if (item) svc.depends.push(item)
				else if (mapKey && ind === 6) svc.depends.push(mapKey)
			} else if (k === 'volumes' && item) svc.volumes.push(item)
			else if (k === 'ports' && item) svc.ports.push(item)
			else if (k === 'env_file' && item) svc.envFile.push(item)
			else if (k === 'networks') {
				if (item) svc.networks.push(item)
				else if (mapKey && ind === 6) svc.networks.push(mapKey)
			} else if (k === 'deploy' && mapKey === 'memory' && !svc.memLimit) svc.memLimit = mapVal
		}
	}
	if (!out.services.length) out.error = 'No services found. A Compose file starts with services: and lists each service under it.'
	return out
}

/* ---------- Plan and report ---------- */

export type ReportLevel = 'info' | 'warning' | 'not supported'
export interface ReportLine {
	level: ReportLevel
	text: string
}

const dbKind = (img = '') => (/^(postgres|postgis\/postgis|bitnami\/postgresql)/.test(img) ? 'postgres' : /^(redis|valkey\/valkey|bitnami\/redis)/.test(img) ? 'redis' : /^(mariadb|mysql|bitnami\/mariadb)/.test(img) ? 'mariadb' : null)
const typeFor = (img = '') => {
	const d = dbKind(img)
	if (d) return d
	if (/wordpress/.test(img)) return 'wordpress'
	if (/n8n/.test(img)) return 'n8n'
	if (/nginx|caddy|httpd/.test(img)) return 'static'
	if (/plausible/.test(img)) return 'plausible'
	return 'container'
}
const isFileMount = (v: string) => /^\.{0,2}\//.test(v.split(':')[0]) && /\.[a-z0-9]+$/i.test(v.split(':')[0])
const isDirMount = (v: string) => /^\.{0,2}\//.test(v.split(':')[0]) && !isFileMount(v)
const memMb = (m?: string) => {
	if (!m) return undefined
	const r = m.toLowerCase().match(/^(\d+(?:\.\d+)?)\s*([mg])?b?$/)
	return r ? Math.round(+r[1] * (r[2] === 'g' ? 1024 : 1)) : undefined
}

/** The files a Compose file mounts from beside it (./nginx.conf and the like). */
export const mountedFiles = (f: ComposeFile) => [...new Set(f.services.flatMap((s) => s.volumes.filter(isFileMount).map((v) => v.split(':')[0].replace(/^\.\//, ''))))]

export function report(f: ComposeFile, files: Record<string, string>, asApp: Record<string, boolean>, again = false): ReportLine[] {
	const L: ReportLine[] = []
	const nets = new Set([...f.networks, ...f.services.flatMap((s) => s.networks)].filter((n) => n !== 'default'))
	for (const n of nets) L.push({ level: 'info', text: `${n}: dropped. Every environment has its own private network, where services reach each other by name.` })
	for (const s of f.services) {
		const n = s.name
		if (s.build && !s.image) L.push({ level: 'not supported', text: `${n}: builds its image from source. Build it in CI and use the image, or wait for Git builds (Phase 3).` })
		else if (s.build) L.push({ level: 'info', text: `${n}: has both build and image; the image ${s.image} is used and build is ignored.` })
		if (!s.build && !s.image) L.push({ level: 'not supported', text: `${n}: has no image, so it cannot be made.` })
		if (s.envFile.length) L.push({ level: 'not supported', text: `${n}: env_file is not supported; set those variables in Stackstead after the import` })
		if (s.labels.some((l) => /traefik/i.test(l))) L.push({ level: 'warning', text: `${n}: traefik labels were dropped; set its web address in Domains.` })
		if (s.depends.length) L.push({ level: 'warning', text: `${n}: depends_on (${s.depends.join(', ')}) does not order starts here; all services start together and apps should retry their connections.` })
		const d = dbKind(s.image)
		if (d === 'mariadb') L.push({ level: 'info', text: `${n}: imported as an app; managed ${/mysql/.test(s.image ?? '') ? 'MySQL' : 'MariaDB'} comes later. Its data stays on its volume.` })
		if (d === 'postgres' || d === 'redis')
			L.push(
				asApp[n]
					? { level: 'info', text: `${n}: imported as an app. Its data stays on its volume.` }
					: { level: 'info', text: `${n}: becomes a managed ${d === 'postgres' ? 'PostgreSQL' : 'Redis'} database (new and empty). Copy your data in after the import.` },
			)
		if (s.env.length && !again) L.push({ level: 'info', text: `${n}: ${s.env.length} variable${s.env.length === 1 ? '' : 's'} imported. Values are not shown here; check them in Variables.` })
		for (const v of s.volumes) {
			const [src, dst] = v.split(':')
			if (isFileMount(v)) {
				const file = src.replace(/^\.\//, '')
				L.push(files[file] != null ? { level: 'info', text: `${n}: ${file} is mounted as a file at ${dst}.` } : { level: 'warning', text: `${n}: mounts ${file}, which was not added. Add the file, or ${n} starts without it.` })
			} else if (isDirMount(v)) L.push({ level: 'not supported', text: `${n}: the folder ${src} cannot be mounted from beside the Compose file; use a volume and copy the files in.` })
			else if (dst) L.push({ level: 'info', text: `${n}: volume ${src} is kept, mounted at ${dst}.` })
		}
		for (const p of s.ports) L.push({ level: 'warning', text: `${n}: publishes port ${p.split(':')[0]}. This port is open to the internet.` })
	}
	return L
}

/** What one Compose service becomes. */
function becomes(s: ComposeSvc, asApp: Record<string, boolean>): 'skip' | 'app' | 'database' {
	if (!s.image) return 'skip'
	const d = dbKind(s.image)
	return (d === 'postgres' || d === 'redis') && !asApp[s.name] ? 'database' : 'app'
}

/* ---------- Samples ---------- */

export const SAMPLE_COMPOSE = `services:
  wordpress:
    image: wordpress:6.8-php8.3-apache
    depends_on:
      - db
      - cache
    environment:
      WORDPRESS_DB_HOST: db
      WORDPRESS_DB_USER: shop
      WORDPRESS_DB_PASSWORD: change-me
      WORDPRESS_DB_NAME: shop
    volumes:
      - wp-content:/var/www/html/wp-content
    labels:
      - traefik.enable=true
      - traefik.http.routers.wp.rule=Host(\`shop.example.com\`)
    networks:
      - dokploy-network
  db:
    image: mariadb:11.4
    environment:
      MARIADB_ROOT_PASSWORD: change-me
    volumes:
      - db-data:/var/lib/mysql
  cache:
    image: redis:8
  web:
    image: nginx:1.27-alpine
    env_file: .env
    ports:
      - "8080:80"
    volumes:
      - ./nginx.conf:/etc/nginx/nginx.conf:ro
  api:
    build: ./api
    environment:
      - API_KEY=change-me

volumes:
  wp-content:
  db-data:

networks:
  dokploy-network:
    external: true
`

const NGINX = `events {}
http {
  server {
    listen 80;
    location / { proxy_pass http://wordpress; }
  }
}
`

/** A Compose file for an environment as it runs now, with a few edits, for Import again. */
function againSample(svcs: Service[], wsId: string): string {
	const apps = svcs.filter((s) => s.kind === 'app')
	const dbs = svcs.filter((s) => s.kind === 'database')
	const lines = ['services:']
	apps.forEach((s, i) => {
		const img = s.source?.image ?? `ghcr.io/harbourpine/${s.name}:latest`
		lines.push(`  ${s.name}:`, `    image: ${i === 0 ? img.replace(/8\.3/, '8.4').replace(/:latest$/, ':v2') : img}`)
		const vars = varsOf(getShip(), wsId, s).filter((v) => !v.secret)
		if (vars.length) {
			const odd = Math.max(0, vars.findIndex((v) => /USER/.test(v.key)))
			lines.push('    environment:')
			vars.forEach((v, j) => lines.push(`      ${v.key}: ${j === odd && i === 0 ? `${v.value}_admin` : v.value}`))
		}
	})
	dbs.forEach((d, i) => {
		lines.push(`  ${d.name}:`, `    image: ${d.type === 'postgres' ? 'postgres:18' : d.type === 'redis' ? 'redis:8' : 'mariadb:11.4'}`)
		if (i === 0) lines.push(`    mem_limit: ${Math.round((d.memLimitMb * 2) / 1024) >= 1 ? `${Math.round((d.memLimitMb * 2) / 1024)}g` : `${d.memLimitMb * 2}m`}`)
	})
	lines.push('  mailpit:', '    image: axllent/mailpit:v1.27', '    ports:', '      - "8025:8025"')
	return `${lines.join('\n')}\n`
}

/* ---------- Dialog ---------- */

const LEVELS: [ReportLevel, Tone, string][] = [
	['not supported', 'err', 'Not supported'],
	['warning', 'warn', 'Warning'],
	['info', 'idle', 'Info'],
]

interface Change {
	svc: Service
	field: string
	from: string
	to: string
}

export function ComposeImportDialog({ open, onOpenChange, project, env, again }: { open: boolean; onOpenChange: (o: boolean) => void; project?: string; env?: string; again?: boolean }) {
	const { ws, wsId, update, stage, go } = useApp()
	const envSvcs = (p?: string, e?: string) => ws.services.filter((s) => s.project === p && s.env === e)
	const [where, setWhere] = useState(() => (project && env ? `${project}|${env}` : `${ws.projects[0]?.id ?? ''}|${ws.projects[0]?.envs[0] ?? ''}`))
	const [pid, eid] = where.split('|')
	const [text, setText] = useState(() => (again ? againSample(envSvcs(project, env), wsId) : SAMPLE_COMPOSE))
	const [files, setFiles] = useState<Record<string, string>>({})
	const [editing, setEditing] = useState<string | null>(null)
	const [asApp, setAsApp] = useState<Record<string, boolean>>({})
	const [step, setStep] = useState<'file' | 'plan' | 'done'>('file')
	const [result, setResult] = useState('')
	const upload = useRef<HTMLInputElement>(null)
	const fileUpload = useRef<HTMLInputElement>(null)
	const uploadFor = useRef('')

	const parsed = readCompose(text)
	const mounts = mountedFiles(parsed)
	const lines = report(parsed, files, asApp, again)
	const existing = envSvcs(pid, eid)
	const pName = ws.projects.find((p) => p.id === pid)?.name ?? pid

	// Import again: what differs from what is there now.
	const changes: Change[] = []
	const notes: string[] = []
	const added: ComposeSvc[] = []
	for (const c of parsed.services) {
		if (becomes(c, asApp) === 'skip') continue
		const s = existing.find((x) => x.name === c.name)
		if (!s) {
			added.push(c)
			continue
		}
		if (s.kind === 'app' && c.image && s.source?.image && c.image !== s.source.image) changes.push({ svc: s, field: 'Image', from: s.source.image, to: c.image })
		const mb = memMb(c.memLimit)
		if (mb && mb !== s.memLimitMb) changes.push({ svc: s, field: 'Memory limit', from: String(s.memLimitMb), to: String(mb) })
		const have = varsOf(getShip(), wsId, s)
		for (const [k, v] of c.env) {
			const h = have.find((x) => x.key === k)
			if (h && !h.secret && h.value !== v) notes.push(`${c.name}: ${k} differs in the file; change it in Variables if the file is right.`)
			if (!h) notes.push(`${c.name}: ${k} is in the file but not set here; add it in Variables if it is needed.`)
		}
	}
	const changedSvcs = new Set(changes.map((c) => c.svc.id))

	const reset = () => {
		setStep('file')
		setFiles({})
		setAsApp({})
		setEditing(null)
		setResult('')
		setText(again ? againSample(envSvcs(project, env), wsId) : SAMPLE_COMPOSE)
	}
	const close = (o: boolean) => {
		onOpenChange(o)
		if (!o) setTimeout(reset, 200)
	}

	const doImport = () => {
		const made: Service[] = []
		const toMake = again ? added : parsed.services.filter((c) => becomes(c, asApp) !== 'skip')
		for (const c of toMake) {
			const kind = becomes(c, asApp) === 'database' ? 'database' : 'app'
			const type = typeFor(c.image)
			const taken = ws.services.some((s) => s.id === c.name) || made.some((s) => s.id === c.name)
			const id = taken ? `${c.name}-${eid}` : c.name
			const final = ws.services.some((s) => s.id === id) ? `${id}-${Date.now() % 1000}` : id
			const vol = c.volumes.find((v) => !isFileMount(v) && !isDirMount(v) && v.includes(':'))
			const files = c.volumes.filter(isFileMount)
			made.push({
				id: final,
				name: c.name,
				title: c.name,
				project: pid,
				env: eid,
				kind,
				type: kind === 'database' ? (dbKind(c.image) ?? type) : type,
				engine: kind === 'database' ? (dbKind(c.image) === 'postgres' ? 'PostgreSQL 18' : 'Redis 8') : undefined,
				status: 'stopped',
				url: kind === 'database' ? `${c.name}:${dbKind(c.image) === 'postgres' ? 5432 : 6379} (private)` : `${c.name}.${eid}.stackstead.example`,
				urls: kind === 'database' ? [] : [`${c.name}.${eid}.stackstead.example`],
				server: ws.servers.find((s) => s.role !== 'Builds' && s.status !== 'offline')?.id ?? ws.servers[0]?.id ?? '',
				source: kind === 'app' ? { type: 'image', image: c.image } : undefined,
				builder: kind === 'app' ? 'Docker image' : undefined,
				port: Number(c.ports[0]?.replace(/"/g, '').split(':').pop()) || 80,
				replicas: 1,
				cpu: 0,
				memMb: 0,
				memLimitMb: memMb(c.memLimit) ?? (kind === 'database' ? 512 : 1024),
				cpuLimit: 1,
				uptime30: 100,
				backup: { db: kind === 'database' || dbKind(c.image) ? 'ok' : 'na', files: vol ? 'ok' : 'na', settings: 'ok' },
				volumes: [...(vol ? [{ name: `${c.name}-${vol.split(':')[0]}`, mount: vol.split(':')[1], size: 'empty' }] : []), ...files.map((f) => ({ name: `file ${f.split(':')[0].replace(/^\.\//, '')}`, mount: f.split(':')[1], size: '1 KB' }))],
				depends: c.depends.length ? c.depends : undefined,
				lastDeploy: null,
			})
		}
		update((w) => {
			w.services.push(...made)
			const p = w.projects.find((x) => x.id === pid)
			if (p && !p.envs.includes(eid)) p.envs.push(eid)
			logActivity(w, again ? `imported the Compose file again: ${made.length} added, ${changedSvcs.size} changed, staged` : `imported a Compose file: ${made.length} services, staged`, `${pName} / ${eid}`)
		})
		for (const s of made) {
			const c = parsed.services.find((x) => x.name === s.name)
			stage({ svc: s.id, field: 'Service', from: '(none)', to: 'added' })
			markFresh(wsId, s.id, true)
			if (c?.env.length) {
				setVars(wsId, s, () => c.env.map(([k, v]) => ({ key: k, value: v, secret: /PASS|SECRET|KEY|TOKEN/.test(k) })))
				setRequired(wsId, s, c.env.map(([k]) => k))
			}
		}
		for (const c of changes) stage({ svc: c.svc.id, field: c.field, from: c.from, to: c.to })
		setResult(
			again
				? `${made.length} added, ${changedSvcs.size} changed, staged. Nothing changes on the server until you deploy.`
				: `Made ${made.length} service${made.length === 1 ? '' : 's'} in ${pName} / ${eid}, staged. Nothing runs until the first deploy.`,
		)
		setStep('done')
		toast.success(again ? `${made.length} added, ${changedSvcs.size} changed, staged.` : `Imported ${made.length} services. Nothing runs until the first deploy.`)
	}

	const readFile = (f: File | undefined, then: (t: string) => void) => {
		if (!f) return
		if (f.size > 256 * 1024) {
			toast.error(`${f.name} is larger than 256 KB. Only small files can be added.`)
			return
		}
		void f.text().then(then)
	}

	const grouped = LEVELS.map(([lv, tone, word]) => [lv, tone, word, lines.filter((l) => l.level === lv)] as const)

	return (
		<Dialog open={open} onOpenChange={close}>
			<DialogContent className="gap-0 p-0 sm:max-w-3xl">
				<DialogHeader className="border-b px-5 py-3">
					<DialogTitle>{again ? `Import again into ${pName} / ${eid}` : 'Import a Compose file'}</DialogTitle>
					<DialogDescription>
						{again ? 'Compares the file with what this environment has now and stages only the differences. Variables are never overwritten.' : 'Each service in the file becomes a Stackstead service. Everything is staged: nothing runs until the first deploy.'}
					</DialogDescription>
				</DialogHeader>
				<div className="max-h-[65dvh] overflow-y-auto p-5">
					{step === 'file' && (
						<div className="space-y-4">
							{!again && (
								<div className="space-y-1.5">
									<Label>Into</Label>
									<Pick className="w-full" label="Project and environment" value={where} onChange={setWhere} options={ws.projects.flatMap((p) => p.envs.map((e): [string, string] => [`${p.id}|${e}`, `${p.name} / ${e}`]))} />
								</div>
							)}
							<div className="space-y-1.5">
								<div className="flex flex-wrap items-center justify-between gap-2">
									<Label htmlFor="compose-text">Compose file</Label>
									<Button size="sm" variant="outline" onClick={() => upload.current?.click()}>
										<FileUpIcon data-icon="inline-start" />
										Upload
									</Button>
									<input ref={upload} type="file" accept=".yml,.yaml,text/yaml" className="hidden" onChange={(e) => readFile(e.target.files?.[0], setText)} />
								</div>
								<Textarea id="compose-text" rows={14} className="font-mono text-[12px]" value={text} onChange={(e) => setText(e.target.value)} />
								{parsed.error ? <p className="text-[12px] text-destructive">{parsed.error}</p> : <Hint>Found {parsed.services.length} services: {parsed.services.map((s) => s.name).join(', ')}.</Hint>}
							</div>
							<div className="space-y-1.5">
								<Label>Files it mounts</Label>
								{mounts.length === 0 ? (
									<p className="text-[13px] text-muted-foreground">The file mounts no small files from beside it.</p>
								) : (
									<ul className="divide-y rounded-lg border">
										{mounts.map((m) => (
											<li key={m} className="px-3 py-2 text-[13px]">
												<div className="flex flex-wrap items-center gap-2">
													<span className="font-mono text-[12px]">{m}</span>
													{files[m] != null ? <Status tone="ok">Added</Status> : <Status tone="warn">Not added</Status>}
													<span className="ml-auto flex gap-1">
														<Button
															size="xs"
															variant="outline"
															onClick={() => {
																uploadFor.current = m
																fileUpload.current?.click()
															}}
														>
															Upload
														</Button>
														<Button
															size="xs"
															variant="ghost"
															onClick={() => {
																setFiles((f) => ({ ...f, [m]: f[m] ?? (m === 'nginx.conf' ? NGINX : '') }))
																setEditing(editing === m ? null : m)
															}}
														>
															{files[m] != null ? 'Edit' : 'Paste'}
														</Button>
														{files[m] != null && (
															<Button
																size="icon-xs"
																variant="ghost"
																aria-label={`Remove ${m}`}
																onClick={() =>
																	setFiles((f) => {
																		const x = { ...f }
																		delete x[m]
																		return x
																	})
																}
															>
																<XIcon />
															</Button>
														)}
													</span>
												</div>
												{editing === m && files[m] != null && <Textarea aria-label={`${m} contents`} rows={6} className="mt-2 font-mono text-[12px]" value={files[m]} onChange={(e) => setFiles((f) => ({ ...f, [m]: e.target.value }))} />}
											</li>
										))}
									</ul>
								)}
								<input ref={fileUpload} type="file" className="hidden" onChange={(e) => readFile(e.target.files?.[0], (t) => setFiles((f) => ({ ...f, [uploadFor.current]: t })))} />
								<Hint>Small text files only (up to 256 KB each), such as nginx.conf. Stackstead never reads files from the control server.</Hint>
							</div>
						</div>
					)}

					{step === 'plan' && (
						<div className="space-y-5">
							<div>
								<p className="mb-2 text-[13px] font-medium">{again ? 'What changes' : 'Services it will make'}</p>
								<div className="-mx-5 overflow-x-auto border-y">
									<SimpleTable
										rows={parsed.services}
										cols={[
											{ h: 'Service', cell: (c) => <span className="font-mono text-[12px]">{c.name}</span> },
											{ h: 'Image', cell: (c) => <span className="font-mono text-[12px] break-all">{c.image ?? 'none (builds from source)'}</span> },
											{
												h: 'Becomes',
												cell: (c) => {
													const d = dbKind(c.image)
													if (!c.image) return <Status tone="err">Not made</Status>
													const here = again ? existing.find((x) => x.name === c.name) : undefined
													if (here) return <span>Already here, {here.kind === 'database' ? 'a managed database' : 'an app'}</span>
													if (d === 'postgres' || d === 'redis')
														return (
															<Segmented
																label={`${c.name} becomes`}
																value={asApp[c.name] ? 'app' : 'managed'}
																onChange={(v) => setAsApp((a) => ({ ...a, [c.name]: v === 'app' }))}
																options={[
																	['managed', 'Managed database'],
																	['app', 'As an app'],
																]}
															/>
														)
													return <span>An app{c.memLimit ? `, ${memLabel(memMb(c.memLimit) ?? 0)}` : ''}</span>
												},
											},
											...(again
												? [
														{
															h: 'Change',
															cell: (c: ComposeSvc) => {
																if (!c.image) return null
																if (added.includes(c)) return <Status tone="run">Added</Status>
																const ch = changes.filter((x) => x.svc.name === c.name)
																return ch.length ? (
																	<span className="text-[12px]">
																		<Status tone="warn">Changed</Status>
																		<span className="block text-muted-foreground">{ch.map((x) => `${x.field}: ${x.from} → ${x.to}`).join('; ')}</span>
																	</span>
																) : (
																	<Status tone="idle">Same</Status>
																)
															},
														},
													]
												: []),
										]}
									/>
								</div>
								{again && (
									<p className="mt-2 text-[13px]">
										<b>
											{added.length} added, {changedSvcs.size} changed
										</b>
										, staged. Services in {eid} that are not in the file are left alone.
									</p>
								)}
							</div>
							<div className="space-y-3">
								<p className="text-[13px] font-medium">Report</p>
								{grouped.map(([lv, tone, word, ls]) =>
									ls.length ? (
										<section key={lv}>
											<p className="mb-1">
												<Status tone={tone}>
													{word} ({ls.length})
												</Status>
											</p>
											<ul className="space-y-1 pl-3.5 text-[13px]">
												{ls.map((l, i) => (
													<li key={i}>{l.text}</li>
												))}
											</ul>
										</section>
									) : null,
								)}
								{again && notes.length > 0 && (
									<section>
										<p className="mb-1">
											<Status tone="warn">Variables ({notes.length})</Status>
										</p>
										<ul className="space-y-1 pl-3.5 text-[13px]">
											{notes.map((n, i) => (
												<li key={i}>{n}</li>
											))}
										</ul>
									</section>
								)}
								<Hint>Values never appear in this report. Secrets in the file are stored encrypted and shown only as set.</Hint>
							</div>
						</div>
					)}

					{step === 'done' && (
						<div className="space-y-3 text-[13px]">
							<p>
								<Status tone="ok">Imported</Status> {result}
							</p>
							<p className="text-muted-foreground">Review the staged changes from the bar on the environment page, then deploy. Fix the warnings above first if they matter for you.</p>
							<div className="flex flex-wrap gap-1">
								{(again ? added : parsed.services.filter((c) => c.image)).map((c) => (
									<Tag key={c.name}>{c.name}</Tag>
								))}
							</div>
						</div>
					)}
				</div>
				<DialogFooter className="m-0 flex-row justify-between px-5 py-3 sm:justify-between">
					{step === 'plan' ? (
						<Button variant="ghost" onClick={() => setStep('file')}>
							Back
						</Button>
					) : (
						<span />
					)}
					{step === 'file' && (
						<Button disabled={!!parsed.error} onClick={() => setStep('plan')}>
							See the plan
						</Button>
					)}
					{step === 'plan' && (
						<Button disabled={again ? added.length + changes.length === 0 : parsed.services.every((c) => !c.image)} onClick={doImport}>
							<PlusIcon data-icon="inline-start" />
							{again ? 'Stage the differences' : 'Import, staged'}
						</Button>
					)}
					{step === 'done' && (
						<Button
							onClick={() => {
								close(false)
								go(`#/project/${pid}?env=${eid}`)
							}}
						>
							Open {eid}
						</Button>
					)}
				</DialogFooter>
				{again && step === 'plan' && added.length + changes.length === 0 && <p className="px-5 pb-3 text-[12px] text-muted-foreground">The file matches what {eid} has now. Nothing to stage.</p>}
			</DialogContent>
		</Dialog>
	)
}
