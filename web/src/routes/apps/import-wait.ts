// Add app waits for a database's look before it deploys (#1683). A MariaDB or
// MySQL made from a Compose file is held stopped while Stackstead looks on the
// server for data an earlier run of the stack left, which takes a few seconds;
// a deploy before that ends is refused. So Add app asks each database's import
// run until it has ended, then deploys by itself.
import { api } from '@/api/client'

/** One database's latest import run, as GET .../services/{id}/import answers it. */
type ImportAnswer = { run: null | { state: 'running' | 'passed' | 'failed'; reason: string } }

/** How often the run is asked, and how long Add app waits for it, in milliseconds. */
export const importWait = { every: 1500, upTo: 5 * 60 * 1000 }

/**
 * Waits until the import of each database has ended. It answers with one line
 * for each database that stays held (its import failed, or the look takes
 * longer than usual); none when every look is done and the deploy can go on.
 */
export async function waitForImports(
	ws: string,
	databases: { id: string; name: string }[],
): Promise<string[]> {
	const problems: string[] = []
	const until = Date.now() + importWait.upTo
	for (const d of databases) {
		for (;;) {
			// A status that cannot be read never blocks the deploy: the server refuses
			// a database that is really held, in words that say why.
			const a = await api<ImportAnswer>(`/api/v1/workspaces/${ws}/services/${d.id}/import`).catch(() => null)
			if (!a?.run || a.run.state === 'passed') break
			if (a.run.state === 'failed') {
				problems.push(`${d.name} is held: importing its data failed. ${a.run.reason}`)
				break
			}
			if (Date.now() > until) {
				problems.push(`Stackstead is still looking on the server for data an earlier run of ${d.name} left.`)
				break
			}
			await new Promise((resolve) => setTimeout(resolve, importWait.every))
		}
	}
	return problems
}
