// Does what `shadcn add` does for the base-nova style, from registry JSON on disk:
// writes each file, rewrites registry import paths to project paths, and turns
// <IconPlaceholder lucide="X" ... /> into the Lucide icon X.
// Usage: node install.cjs <itemsDir> <projectSrcDir>
const fs = require('node:fs')
const path = require('node:path')

const [itemsDir, srcDir] = process.argv.slice(2)
const report = []

for (const f of fs.readdirSync(itemsDir).filter((f) => f.endsWith('.json'))) {
	const item = JSON.parse(fs.readFileSync(path.join(itemsDir, f), 'utf8'))
	for (const file of item.files) {
		let code = file.content
		const icons = new Set()
		code = code.replace(/import \{ IconPlaceholder \} from "[^"]+"\n/g, '')
		// Attributes come in any order: keep the Lucide name, drop the other
		// icon libraries' attributes, keep everything else (className, data-slot...).
		code = code.replace(/<IconPlaceholder\b([\s\S]*?)\/>/g, (_, attrs) => {
			const m = attrs.match(/\blucide="(\w+)"/)
			if (!m) throw new Error(`${item.name}: IconPlaceholder without a lucide icon`)
			icons.add(m[1])
			const rest = attrs.replace(/\s*\b(lucide|tabler|hugeicons|phosphor|remixicon)="[^"]*"/g, '')
			return `<${m[1]}${rest}/>`
		})
		if (code.includes('IconPlaceholder')) throw new Error(`${item.name}: IconPlaceholder left after rewrite`)
		if (icons.size) code = `import { ${[...icons].sort().join(', ')} } from "lucide-react"\n${code}`
		code = code
			.replaceAll('@/registry/base-nova/ui/', '@/components/ui/')
			.replaceAll('@/registry/base-nova/lib/', '@/lib/')
			.replaceAll('@/registry/base-nova/hooks/', '@/hooks/')
		if (/@\/registry\/|@\/app\//.test(code))
			throw new Error(`${item.name}: registry path left in ${file.path}`)

		const rel = file.path.replace(/^registry\/base-nova\//, '')
		const out = path.join(srcDir, rel.replace(/^ui\//, 'components/ui/'))
		fs.mkdirSync(path.dirname(out), { recursive: true })
		fs.writeFileSync(out, code)
		report.push(
			`${item.name} -> ${path.relative(srcDir, out)}${icons.size ? ` (icons: ${[...icons].join(', ')})` : ''}`,
		)
	}
}
console.log(report.join('\n'))
