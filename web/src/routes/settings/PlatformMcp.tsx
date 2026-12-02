// Settings, This installation: whether AI clients may connect to this
// Stackstead at all (instance admins). On by default; each workspace still
// starts off until an owner or admin turns it on there.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/api/client'
import { mcpStateQuery } from '@/api/mcp'
import { FormError } from '@/auth/layout'
import { Switch } from '@/components/ui/switch'
import { LineRow } from '@/routes/settings/engine'
import { useCurrentWorkspace } from '@/workspace'

export function PlatformMcp() {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const state = useQuery(mcpStateQuery(w.id))
	const set = useMutation({
		mutationFn: (enabled: boolean) => api('/api/v1/platform/mcp', { method: 'PUT', body: { enabled } }),
		onSuccess: () => qc.invalidateQueries({ queryKey: ['mcp'] }),
	})
	const on = !!state.data?.installationEnabled
	return (
		<>
			<LineRow
				label="AI clients may connect"
				tip={`Whether AI clients may connect to this Stackstead at all. Each workspace stays off until its owner or admin turns it on. Clients connect at ${state.data?.address ?? 'this server'}, with a key made under Settings, AI clients.`}
				sub={
					on
						? 'AI clients may connect. Each workspace stays off until its owner or admin turns it on.'
						: 'No AI client can connect to any workspace here.'
				}
			>
				<Switch
					aria-label="MCP on this installation"
					checked={on}
					disabled={!state.data || set.isPending}
					onCheckedChange={(v) => set.mutate(v)}
				/>
			</LineRow>
			<FormError>{set.error?.message}</FormError>
		</>
	)
}
