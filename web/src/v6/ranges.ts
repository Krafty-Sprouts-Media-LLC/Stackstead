// The time ranges the metrics API accepts (internal/metrics ParseRange), with
// their names, shortest first: the choices above every v6 chart.
import type { MetricsRange } from '@/api/types'

export const RANGES: [MetricsRange, string][] = [
	['1h', '1 hour'],
	['6h', '6 hours'],
	['24h', '24 hours'],
	['7d', '7 days'],
	['30d', '30 days'],
]
