// Shapes of the control server API responses, matching internal/api. Times are
// RFC 3339 strings; ids are UUID strings.

/** A workspace role, lowest to highest. */
export type Role = 'viewer' | 'developer' | 'admin' | 'owner'

/** GET /api/v1/setup/status */
/**
 * GET /api/v1/setup/status. devSignIn is the email the local-development
 * sign-in signs in as, set only on a control server started for local dev.
 */
/** GET /api/v1/setup/status. forgot: Sign in offers "Forgot your password?" (the installation has a mail service). */
export type SetupStatus = { needed: boolean; devSignIn?: string; forgot?: boolean }

/** POST /api/v1/auth/login. The snake_case name is tracked in issue #20. */
export type LoginResult = { mfaRequired: boolean }

/** GET /api/v1/me */
export type Me = {
	user: {
		id: string
		email: string
		instanceAdmin: boolean
		totpEnabled: boolean
		/** False for an account made from an invitation link passed on by hand (#11). */
		emailConfirmed?: boolean
		/** A confirmation code can be emailed: the installation has a mail service. */
		canConfirmEmail?: boolean
	}
	/**
	 * The workspaces the person is in. id is the workspace's short name, which
	 * the dashboard's addresses carry and the API accepts in place of its id
	 * (issue 453); uuid is its id.
	 */
	workspaces: { id: string; uuid?: string; slug?: string; name: string; role: Role }[]
}

/** GET /api/v1/invites/{token} */
export type InviteInfo = { workspace: string; role: Role; email: string; hasAccount: boolean }

/** POST /api/v1/invites/accept */
export type InviteAccepted = { signedIn: boolean; workspace: { id: string; name: string; slug?: string } }

/** POST /api/v1/me/2fa/begin */
export type TwoFactorBegin = { otpauthUrl: string }

/** A row of GET /api/v1/admin/workspaces */
export type WorkspaceSummary = { id: string; name: string; owners: string[]; servers: number }

/** Server connection state, from the helper's last contact. */
/** reconnecting: silent for under a few minutes, most likely a short pause on the network (#1953). */
export type ServerStatus = 'waiting' | 'online' | 'reconnecting' | 'offline'

/** The most recent sample for a server. */
export type LatestSample = {
	at: string
	cpuPct: number
	memUsedBytes: number
	diskUsedBytes: number
	load1: number
	/** What Stackstead itself uses on the server (#781): its helper, the web proxy, builds, Docker. Absent or null from a helper older than 1.7.0. */
	own?: OwnPart[] | null
}

/** One piece of Stackstead on a server, and the memory it uses. */
export type OwnPart = { name: string; memBytes: number }

/** A server, as listed and as fetched alone. */
export type Server = {
	id: string
	name: string
	hostname: string
	os: string
	osVersion: string
	arch: string
	agentVersion: string
	cpuCount: number
	memTotalBytes: number
	diskTotalBytes: number
	lastSeenAt: string | null
	createdAt: string
	status: ServerStatus
	/** A plain sentence saying what the status means, ready to show. */
	statusSentence: string
	latest: LatestSample | null
	/** The address its helper connects from, the server's public one. Absent until a helper has. */
	ip?: string
	/** How long its helper took to answer the control server's last ping, in milliseconds; absent when none has been answered. */
	answersInMs?: number
	/** Whether terminals open on the server and its apps (owners switch it). */
	terminalsOn?: boolean
	/** Its helper found its move record damaged, in the helper's own words: what a move stops stays stopped until "move end" (#1527 item 3). */
	moveDamaged?: string
	/** This server is the machine the control server itself runs on (#1448). */
	controlMachine?: boolean
	/** On the control machine: an instance admin allowed apps there. */
	controlApps?: boolean
	/** Who last switched terminals, and when. */
	terminalsChangedBy?: string
	terminalsChangedAt?: string
	/** The most it really used this week, and its room for new apps (#2050); an older control server sends neither. */
	usedBytes?: number
	roomBytes?: number
}

/** POST /api/v1/workspaces/{ws}/servers/join-codes */
export type JoinCode = { code: string; expiresAt: string; command: string }

/** A metrics time range. */
export type MetricsRange = '1h' | '6h' | '24h' | '7d' | '30d'

/** GET /api/v1/workspaces/{ws}/servers/{id}/metrics. Null means no sample in that bucket. */
export type ServerMetrics = {
	range: MetricsRange
	stepSeconds: number
	times: string[]
	cpuPct: (number | null)[]
	memUsedBytes: (number | null)[]
	diskUsedBytes: (number | null)[]
	load1: (number | null)[]
	netRxBps: (number | null)[]
	netTxBps: (number | null)[]
	memTotalBytes: number
	diskTotalBytes: number
	/** Days until the disk is full at its pace over the last 7 days; null when it is not filling (Phase 8). */
	fullInDays?: number | null
	/** The highest reading in each bucket (Phase 5), by the same names. */
	peak?: Partial<
		Record<'cpuPct' | 'memUsedBytes' | 'diskUsedBytes' | 'load1' | 'netRxBps' | 'netTxBps', (number | null)[]>
	>
}

/** Who did something. */
export type ActorKind = 'person' | 'assistant' | 'mcp' | 'github' | 'system'

/** A row of GET /api/v1/workspaces/{ws}/activity */
export type ActivityItem = {
	id: number
	at: string
	actorKind: ActorKind
	actorLabel: string
	action: string
	targetKind: string
	targetId: string
	summary: string
	/** The name of the thing acted on, when it still exists; written in bold inside the summary. */
	thing?: string
	/** The app it is about (#2514), with the part, and the copy when that is not production. */
	app?: { name: string; part?: string; copy?: string }
	tag: string
	detail: Record<string, unknown> | null
}

/** A row of GET /api/v1/workspaces/{ws}/members */
export type Member = {
	userId: string
	email: string
	role: Role
	totpEnabled: boolean
	/** False for an account made from a link passed on by hand (#11). */
	emailConfirmed?: boolean
	lastLoginAt: string | null
	joinedAt: string
}

/** A row of GET /api/v1/workspaces/{ws}/invites (the link itself is never stored). */
export type PendingInvite = {
	id: string
	email: string
	role: Role
	invitedBy: string
	createdAt: string
	expiresAt: string
	/** When its link was emailed to the address; null when it was shown to pass on. */
	emailedAt?: string | null
}

/** A row of GET /api/v1/admin/users: how many workspaces, never which. */
export type Account = {
	id: string
	email: string
	totpEnabled: boolean
	instanceAdmin: boolean
	workspaces: number
	lastLoginAt: string | null
	createdAt: string
}

/** A source read directly by Add an app, without a repository. */
export type AppSource =
	| { kind: 'image'; image: string }
	| { kind: 'compose'; file: string; files?: Record<string, string> }

/** A file the Compose source mounts from beside itself. */
export type AppSourceFile = { service: string; path: string; target: string }

/** Source-specific fields returned alongside the shared Add an app proposal. */
export type AppSourceProposal = {
	source?: AppSource
	needFiles?: AppSourceFile[]
	needPort?: boolean
	/** False when create would refuse whatever is filled in (the registry could not be read, or a folder cannot be kept); cantMakeWhy says why in plain words. Absent means it can be made. */
	canMake?: boolean
	cantMakeWhy?: string
	/** Registry watching, set only for an image named with a version: its pattern and the line it follows, such as "1.x". */
	watch?: { pattern: string; line: string }
}
