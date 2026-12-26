// MCP (Phase 7): whether AI clients may connect to a workspace and to the
// installation, and the calls they made. Shapes follow internal/api
// mcp_handlers.go. MCP keys themselves are tokens of scope "mcp"
// (settings/queries.ts); a new one comes back with the line that adds it to
// Claude Code.
import { queryOptions } from '@tanstack/react-query'
import { api } from '@/api/client'

/** GET /workspaces/{ws}/mcp. */
export type McpState = {
	enabled: boolean
	installationEnabled: boolean
	/** Where clients connect: the control server's public address + /mcp. */
	address: string
	/** Owners and admins may turn MCP on or off for the workspace. */
	canSwitch: boolean
}

/** One logged call: what was looked at, never what came back. */
export type McpCall = {
	id: string
	at: string
	person: string
	key: string
	client: string
	tool: string
	targetKind: string
	target: string
	result: 'running' | 'answered' | 'refused' | 'failed' | string
	reason: string
	durationMs: number
}

/** POST /tokens with scope "mcp": the only time the key is sent. */
export type NewMcpKey = { id: string; token: string; claudeCode: string; address: string }

export const mcpStateQuery = (ws: string) =>
	queryOptions({
		queryKey: ['mcp', ws],
		queryFn: () => api<McpState>(`/api/v1/workspaces/${ws}/mcp`),
	})

/** Everyone's calls for owners and admins; your own for everyone else (the server decides). */
export const mcpCallsQuery = (ws: string) =>
	queryOptions({
		queryKey: ['mcp', ws, 'calls'],
		queryFn: () => api<{ calls: McpCall[] }>(`/api/v1/workspaces/${ws}/mcp/calls`).then((r) => r.calls),
	})

/** What each tool looks at, for "Looked at". */
const LOOKS: Record<string, string> = {
	list_services: 'the services',
	service_status: 'status',
	recent_changes: 'recent changes',
	service_settings: 'settings',
	list_deployments: 'deploys',
	list_alerts: 'alerts',
	service_metrics: 'metrics',
	server_status: 'status',
	list_servers: 'the servers',
	uptime: 'uptime',
	backup_status: 'backups',
	search_logs: 'logs',
	log_context: 'logs',
	error_summary: 'errors',
	deployment_detail: 'deploy',
	list_changes: 'what may be changed',
	request_changes: 'a request for a change',
	get_request: 'how a request went',
	withdraw_request: 'a request, taken back',
}

/** "booking-api's logs", or the tool's own words when it looks at no one thing. */
export function lookedAt(c: Pick<McpCall, 'tool' | 'target'>): string {
	const what = LOOKS[c.tool] ?? c.tool.replaceAll('_', ' ')
	return c.target ? `${c.target}'s ${what}` : what.charAt(0).toUpperCase() + what.slice(1)
}
