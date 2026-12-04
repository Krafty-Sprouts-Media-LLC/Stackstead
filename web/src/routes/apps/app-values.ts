// What joining or leaving an app's deploy group does to the app's shared
// variables (#1244). A part in the app's group reads the values Add an app
// saved for its parts, from its next deploy; a value a person limited to
// other parts is never given without asking, so the words name it and the
// person can let the part read it.
import { api } from '@/api/client'
import { wsPath } from '@/routes/services/queries'

/** The server's answer to Add a part, joining or leaving a group. */
export type GroupValues = { reads?: string[]; could?: string[]; noLonger?: string[]; stillReads?: string[] }

/** " It reads A, B from its next deploy." or "". */
export const readsWords = (g?: GroupValues) =>
	g?.reads?.length ? ` It reads ${g.reads.join(', ')} from its next deploy.` : ''

/** " It stops reading A from its next deploy." or "", and the values it still reads as the only part listed (#1249). */
export const stopsWords = (g?: GroupValues) =>
	(g?.noLonger?.length ? ` It stops reading ${g.noLonger.join(', ')} from its next deploy.` : '') +
	(g?.stillReads?.length
		? ` It still reads ${g.stillReads.join(', ')}: it is the only part listed, and taking it off would give ${g.stillReads.length === 1 ? 'it' : 'them'} to every part. Change ${g.stillReads.length === 1 ? 'it' : 'them'} in Variables.`
		: '')

/** Names the values a part could also read, limited to other parts by hand. */
export const couldWords = (part: string, could: string[]) =>
	`${part} could also read ${could.join(', ')}, limited to other parts by hand.`

/** Lets a part read shared values a person limited to other parts. */
export const shareWith = (ws: string, serviceId: string, names: string[]) =>
	api<{ given: string[] }>(`${wsPath(ws)}/services/${serviceId}/shared-variables`, {
		method: 'POST',
		body: { names },
	})
