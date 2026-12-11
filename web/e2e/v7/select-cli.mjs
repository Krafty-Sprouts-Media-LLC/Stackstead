// The CI entry for select.mjs (#1818): prints the pages one shard of the V7 match
// check compares, space separated, on stdout; why, on stderr (the job log).
//
//   node e2e/v7/select-cli.mjs --event pull_request --head-ref feat/x \
//        --files changed.txt --shard 2 --total 4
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

/** Every spec file under web/e2e/v7 with its text and the pages it exports. */
export async function loadSpecs() {
	const specs = {}
	for (const f of readdirSync(here).filter((x) => x.endsWith('.mjs') && !x.startsWith('select'))) {
		const mod = await import(pathToFileURL(resolve(here, f)).href)
		specs[`web/e2e/v7/${f}`] = { text: readFileSync(resolve(here, f), 'utf8'), exports: Object.values(mod) }
	}
	return specs
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
	const index = Number(arg('shard', '1'))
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
	const picked = choose({ event: arg('event'), headRef: arg('head-ref'), files }, names, owners)
	const shard = shardOf(picked.pages, (n) => cost[n], index, total)
	const log = (s) => process.stderr.write(`${s}\n`)
	log(
		`v7-match shard ${index}/${total}: ${picked.all ? 'FULL RUN' : 'affected pages only'}: ${picked.reason}`,
	)
	for (const l of picked.lines) log(`  ${l}`)
	log(`  pages chosen (${picked.pages.length} of ${names.length}), cost per shard: ${shard.costs.join(', ')}`)
	log(`  this shard (cost ${shard.cost}): ${shard.names.join(' ') || 'none'}`)
	process.stdout.write(shard.names.join(' '))
}
