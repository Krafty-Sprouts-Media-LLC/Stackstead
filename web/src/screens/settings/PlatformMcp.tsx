// Settings, This installation: whether AI clients may connect to this
// Stackstead at all (instance admins). On by default; each workspace still
// starts off until an owner or admin turns it on there.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/api/client'
import { mcpStateQuery } from '@/api/mcp'
import { FormError } from '@/auth/layout'
import { Section } from '@/components/section'
import { Switch } from '@/components/ui/switch'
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
		<Section title="AI clients on this installation">
			<div className="flex items-start justify-between gap-4 text-ui">
				<div className="min-w-0 space-y-1">
					<p>
						{on
							? 'AI clients may connect. Each workspace stays off until its owner or admin turns it on.'
							: 'No AI client can connect to any workspace here.'}
					</p>
					<p className="text-note break-words text-ink-3">
						Clients connect at {state.data?.address ?? 'this server'}, with a key made under Settings, AI
						clients.
					</p>
				</div>
				<Switch
					aria-label="MCP on this installation"
					checked={on}
					disabled={!state.data || set.isPending}
					onCheckedChange={(v) => set.mutate(v)}
				/>
			</div>
			<FormError>{set.error?.message}</FormError>
		</Section>
	)
}
