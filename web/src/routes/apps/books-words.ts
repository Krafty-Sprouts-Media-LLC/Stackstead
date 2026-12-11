// The words for the memory Stackstead sets aside on a server for a part (#1808), shared by
// the Add app page and the part's settings so the two say the same thing.

/** What setting memory aside means. */
export function keepsWords(server?: string): string {
	return `Stackstead keeps this much of ${server ?? 'its server'}'s memory free for it, so other apps can't take it.`
}

/** Why the figure is what it is before the part has run for a day; `limit` is its memory limit, such as "512 MB". */
export function startWords(why: 'kind' | 'half' | 'none', limit: string): string {
	switch (why) {
		case 'kind':
			return "Until it has run for a day, that's the usual figure for this kind of part; then it follows what it really uses."
		case 'half':
			return `Until it has run for a day, that's half of its ${limit} limit; then it follows what it really uses.`
		default:
			return 'It has no memory limit, so until it has run for a day this is a starting guess; then it follows what it really uses.'
	}
}
