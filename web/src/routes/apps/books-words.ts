// The words for the memory Stackstead sets aside on a server for a part (#1808), shared by
// the Add app page and the part's settings so the two say the same thing.

/** What setting memory aside means. */
export function keepsWords(server?: string): string {
	return `Stackstead keeps this much of ${server ?? 'its server'}'s memory free for it, so other apps can't take it.`
}

/** The most memory a part may use, as the words say it: "its 512 MB limit", or "its memory limit" when it is not known. */
export function limitWords(limitMb: number, fmt: (mb: number) => string): string {
	return limitMb > 0 ? `its ${fmt(limitMb)} limit` : 'its memory limit'
}

/**
 * Why the figure is what it is before the part has run for a day (internal/booking Book).
 * `why` is the server's reason; `limitMb` the part's memory limit (0 when not known) and
 * `bookedMb` what is set aside. The server sets aside half the limit, never less than 128 MB
 * and never more than the limit, so the words say which of those applied.
 */
export function startWords(
	why: 'yours' | 'kind' | 'half' | 'no-ceiling',
	limitMb: number,
	bookedMb: number,
	fmt: (mb: number) => string,
): string {
	const then = 'then it follows what it really uses.'
	const limit = limitWords(limitMb, fmt)
	const all = limitMb > 0 && bookedMb >= limitMb
	switch (why) {
		case 'yours':
			return all
				? `Until it has run for a day, that's all of ${limit}, as your own parts of this kind use at least that; ${then}`
				: `Until it has run for a day, that's what your own parts of this kind use at their busiest; ${then}`
		case 'kind':
			return all
				? `Until it has run for a day, that's all of ${limit}, as the usual figure for this kind of part is at least that; ${then}`
				: `Until it has run for a day, that's the usual figure for this kind of part; ${then}`
		case 'half':
			if (limitMb <= 0) return `Until it has run for a day, that's half of ${limit}; ${then}`
			if (all) return `Until it has run for a day, that's all of ${limit}; ${then}`
			return bookedMb * 2 > limitMb
				? `Until it has run for a day, that's half of ${limit}, and never less than 128 MB; ${then}`
				: `Until it has run for a day, that's half of ${limit}; ${then}`
		default:
			return `It has no memory limit, so until it has run for a day this is a starting guess; ${then}`
	}
}
