// Shapes of the demo's sample data (carried over from demo v2's data.js).

export type ServiceStatus = 'healthy' | 'degraded' | 'failed' | 'sleeping' | 'stopped' | 'deploying'
export type DeployStatus = 'live' | 'superseded' | 'failed' | 'cancelled' | 'building' | 'queued'
export type Severity = 'outage' | 'action' | 'advisory'
export type BackupState = 'ok' | 'fail' | 'na'

export interface Control {
	name: string
	provider: string
	region: string
	plan: string
	spec: string
	version: string
	db: string
	uptime: string
	backup: string
	cpu: number
	mem: number
	disk: number
}

export interface Server {
	id: string
	name: string
	label: string
	provider: string
	region: string
	plan: string
	vcpu: number
	ram: number
	diskGb: number
	os: string
	docker: string
	ip: string
	ipv6: string
	role: string
	cpu: number
	mem: number
	disk: number
	load: number[]
	uptime: string
	agent: string
	seen: string
	status: string
	containers: number
	net: string
}

export interface Project {
	id: string
	name: string
	desc: string
	envs: string[]
	color: string
	tags: string[]
}

export interface Service {
	id: string
	name: string
	title: string
	project: string
	env: string
	kind: 'app' | 'database'
	type: string
	status: ServiceStatus
	url: string
	urls?: string[]
	server: string
	source?: { type: string; image?: string; repo?: string; branch?: string; provider?: string }
	builder?: string
	port?: number
	replicas?: number
	cpu: number
	memMb: number
	memLimitMb: number
	cpuLimit: number
	p95?: number
	rps?: number
	errRate?: number
	uptime30?: number
	backup: { db: BackupState; files: BackupState; settings: BackupState }
	volumes?: { name: string; mount: string; size: string }[]
	workers?: { name: string; cmd: string; replicas: number; status: string }[]
	depends?: string[]
	lastDeploy: string | null
	engine?: string
	sizeGb?: number
	conns?: number
	maxConns?: number
	pitr?: boolean
	preview?: { pr: number; title: string; ttl: string }
}

export interface Deployment {
	id: string
	svc: string
	status: DeployStatus
	commit: string | null
	msg: string
	branch: string | null
	by: string
	via: string
	started: string
	duration: string | null
	stage?: number
	failedStage?: number
	failReason?: string
}

export interface Issue {
	id: string
	sev: Severity
	kind: string
	target: string
	title: string
	what: string
	matters: string
	todo: string
	since: string
	tech: string
	autoFixable: boolean
	approval?: string
}

export interface Approval {
	id: string
	title: string
	by: string
	when: string
	risk: string
	reason: string
	steps?: string[]
	diff?: [string, string, string][]
	effect: string
	undo: string
	secret?: string
}

export interface ActivityItem {
	t: string
	day: string
	actor: 'user' | 'assistant' | 'mcp' | 'github' | 'system'
	who: string
	what: string
	target: string
	tag?: string
}

export interface Backups {
	destinations: {
		id: string
		name: string
		type: string
		bucket: string
		region: string
		usedGb: number
		quotaGb: number | null
		encrypted: boolean
		status: string
		note: string
	}[]
	policies: { id: string; name: string; schedule: string; keep: string; what: string; dest: string; applied: number }[]
	runs: {
		id: string
		target: string
		kind: string
		policy: string
		started: string
		duration: string
		size: string
		status: string
		dest: string
		error?: string
	}[]
	drills: { when: string; target: string; result: string; detail: string }[]
}

export interface Domain {
	host: string
	svc: string
	dns: string
	cert: string
	expires: number | null
	redirect: string | null
}

export interface Monitor {
	name: string
	url: string
	every: string
	regions: string
	up: number
	avg: number | null
	status: string
	incidents: number[]
}

export interface AlertRule {
	name: string
	when: string
	scope: string
	notify: string
	sev: Severity
	on: boolean
}

export interface Channel {
	name: string
	target: string
	events: string
	on: boolean
}

export interface Member {
	name: string
	email: string
	role: string
	twofa: boolean
	scope: string
	last: string
}

export interface Token {
	name: string
	scope: string
	created: string
	last: string
	expires: string
}

export interface McpCall {
	t: string
	client: string
	user: string
	tool: string
	target: string
	result: string
}

/** [name, category, v2 icon name] */
export type Template = [string, string, string]

export interface WorkspaceData {
	control: Control
	servers: Server[]
	projects: Project[]
	services: Service[]
	deployments: Deployment[]
	issues: Issue[]
	approvals: Approval[]
	activity: ActivityItem[]
	backups: Backups
	domains: Domain[]
	monitors: Monitor[]
	alertRules: AlertRule[]
	channels: Channel[]
	members: Member[]
	tokens: Token[]
	mcpCalls: McpCall[]
	templates: Template[]
}

export interface WorkspaceMeta {
	id: string
	name: string
	initials: string
	plan: string
	role: string
}
