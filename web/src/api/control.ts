// The control server's own machine (#827): what it is, how busy it is now
// and its charts, measured by the control server itself. Instance admins.
import { queryOptions } from '@tanstack/react-query'
import { api } from './client'
import type { LatestSample, MetricsRange, ServerMetrics } from './types'

/** GET /api/v1/admin/control/machine. latest is null while there is no fresh sample. */
export type ControlMachine = {
	hostname: string
	os: string
	osVersion: string
	arch: string
	cpuCount: number
	memTotalBytes: number
	diskTotalBytes: number
	latest: LatestSample | null
}

/** What the control server's machine is, and its last sample (taken every 15 seconds). */
export const controlMachineQuery = queryOptions({
	queryKey: ['control', 'machine'],
	queryFn: () => api<ControlMachine>('/api/v1/admin/control/machine'),
	refetchInterval: 15_000,
})

/** GET /api/v1/admin/control/metrics: the control server's charts, in the shape of a server's. */
export const controlMetricsQuery = (range: MetricsRange) =>
	queryOptions({
		queryKey: ['control', 'metrics', range],
		queryFn: () => api<ServerMetrics>(`/api/v1/admin/control/metrics?range=${range}`),
		refetchInterval: 60_000,
	})
