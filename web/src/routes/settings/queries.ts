// Settings data for API tokens and integrations. Shapes follow
// internal/tokens (Token) and internal/integrations (Integration); neither
// list ever carries a secret.
import { queryOptions } from '@tanstack/react-query'
import { api } from '@/api/client'

/** An API token, without its value (GET /workspaces/{ws}/tokens). */
export type ApiToken = {
	id: string
	userId: string
	name: string
	scope: 'personal' | 'deploy' | 'mcp' | string
	/** The deploy group or service a deploy token may deploy. */
	targetId: string | null
	/** An MCP key: all the person's projects, or these. */
	allProjects?: boolean
	projectIds?: string[] | null
	/** An MCP key may read logs and deploy output. */
	logs?: boolean
	/** An AI client may ask for changes, which a person approves; without it, it only looks (#2452). */
	mayAsk?: boolean
	/** An AI client that signed in with the browser, not with a key. */
	signIn?: boolean
	expiresAt: string | null
	lastUsedAt: string | null
	createdAt: string
	/** A deploy token has a webhook secret: GitHub and GitLab webhooks sign with it (#111). */
	hasWebhookSecret?: boolean
	/** The last time it came in a webhook address (?t=), the old form; rotating clears it. */
	addressUsedAt?: string | null
	/** Its owner's sign-in address (#115). */
	ownerEmail?: string
}

/** POST /tokens and POST /tokens/{id}/rotate: the only time the value is sent. */
export type NewToken = { id: string; token: string; name?: string; scope?: string; expiresAt?: string | null }

/** A connection to an outside service, without its secret. */
export type Integration = {
	id: string
	kind: 'registry' | 'cloudflare' | string
	name: string
	meta: Record<string, string>
	createdAt: string
	lastCheckAt: string | null
	lastError?: string
}

/** GET /workspaces/{ws}/tokens: everyone's for owners and admins, otherwise your own. */
export const tokensQuery = (ws: string) =>
	queryOptions({
		queryKey: ['tokens', ws],
		queryFn: () => api<{ tokens: ApiToken[] }>(`/api/v1/workspaces/${ws}/tokens`).then((r) => r.tokens),
	})

/** GET /workspaces/{ws}/integrations. */
export const integrationsQuery = (ws: string) =>
	queryOptions({
		queryKey: ['integrations', ws],
		queryFn: () =>
			api<{ integrations: Integration[] }>(`/api/v1/workspaces/${ws}/integrations`).then(
				(r) => r.integrations,
			),
	})
