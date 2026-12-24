// The CI entry for select.mjs (#1818): chooses the pages once and prints every shard's share of
// them on stdout (a JSON array of space separated names, then one line with the reason); the
// explanation goes to stderr (the job log).
//
//   node e2e/match/select-cli.mjs --event pull_request --head-ref feat/x \
//        --files changed.txt --total 4
//
// `--files` is a file with one changed path per line, from the repository root.
// Without --event the run is a full one, so a local run compares everything.
import { readdirSync, readFileSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { PAGES } from './pages.mjs'
import { choose, ownersOf, pageCost, shardOf } from './select.mjs'

const here = dirname(fileURLToPath(import.meta.url))
const arg = (name, fallback = '') => {
	const i = process.argv.indexOf(`--${name}`)
	return i < 0 ? fallback : process.argv[i + 1]
}

/** Every spec file under web/e2e/match with its text and the pages it exports. */
export async function loadSpecs() {
	const specs = {}
	for (const f of readdirSync(here).filter((x) => x.endsWith('.mjs') && !x.startsWith('select'))) {
		const mod = await import(pathToFileURL(resolve(here, f)).href)
		specs[`web/e2e/match/${f}`] = {
			text: readFileSync(resolve(here, f), 'utf8'),
			exports: Object.values(mod),
		}
	}
	return specs
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
	const total = Number(arg('total', '1'))
	const filesPath = arg('files')
	const files = filesPath
		? readFileSync(filesPath, 'utf8')
				.split('\n')
				.map((l) => l.trim())
				.filter(Boolean)
		: []
	const names = PAGES.map((p) => p.name)
	const cost = Object.fromEntries(PAGES.map((p) => [p.name, pageCost(p)]))
	const owners = ownersOf(PAGES, await loadSpecs())
	// --full "reason": the changed files could not all be listed (the API stops at 3000), so run everything.
	const forced = arg('full')
	const picked = forced
		? { all: true, reason: forced, pages: names, lines: [] }
		: choose({ event: arg('event'), headRef: arg('head-ref'), files }, names, owners)
	const log = (s) => process.stderr.write(`${s}\n`)
	log(`match: ${picked.all ? 'FULL RUN' : 'affected pages only'}: ${picked.reason}`)
	for (const l of picked.lines) log(`  ${l}`)
	log(`  pages chosen (${picked.pages.length} of ${names.length})`)
	const shards = []
	for (let i = 1; i <= total; i++) {
		const shard = shardOf(picked.pages, (n) => cost[n], i, total)
		log(`  shard ${i}/${total} (cost ${shard.cost}): ${shard.names.join(' ') || 'none'}`)
		shards.push(shard.names.join(' '))
	}
	// stdout: the pages of every shard as a JSON array, one string (space separated names) per shard,
	// and the reason on the next line for the shards to print.
	process.stdout.write(
		`${JSON.stringify(shards)}\n${picked.all ? 'full run' : 'affected pages'}: ${picked.reason}\n`,
	)
}
