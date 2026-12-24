type Values = (number | null)[]

const MB = 1024 ** 2
/** Memory in words: "300 MB", "1.5 GB". */
export const memWords = (b: number) =>
	b >= 1024 * MB ? `${+(b / (1024 * MB)).toFixed(1)} GB` : `${Math.round(b / MB)} MB`

/** Point by point sum of several series; null where every series is missing. */
export function sumSeries(list: (Values | undefined)[]): Values {
	const len = Math.max(0, ...list.map((v) => v?.length ?? 0))
	return Array.from({ length: len }, (_, i) => {
		const known = list.map((v) => v?.[i]).filter((x): x is number => x != null)
		return known.length ? known.reduce((a, b) => a + b, 0) : null
	})
}
