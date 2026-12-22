// The pages the V7 match check compares (e2e/v7-match.mjs): where each opens in
// the drawing and on the dev seed, and its key elements, each a drawing
// selector and the name its live twin carries in `data-v7`. `skip` leaves out
// properties that follow the content (the seed's data is not the drawing's),
// and `deliberate` names a difference kept on purpose, with its reason.
import { addApp7 } from './add-app.mjs'
import { addresses7 } from './addresses.mjs'
import { deployments } from './deployments.mjs'
import { environments } from './environments.mjs'
import { files7, filesNone7 } from './files.mjs'
import { frame } from './frame.mjs'
import { home } from './home.mjs'
import { homeEmpty7 } from './home-empty.mjs'
import { logs } from './logs.mjs'
import { map7, mapProxy7 } from './map.mjs'
import { metrics7 } from './metrics.mjs'
import { overview } from './overview.mjs'
import { restore7 } from './restore.mjs'
import { settings7 } from './settings.mjs'
import { appsFind7, controlSettings7, serverSettings7, wsSettings7 } from './settings-shared.mjs'
import { terminal7 } from './terminal.mjs'
import { variables7 } from './variables.mjs'

export const PAGES = [
	frame,
	home,
	overview,
	deployments,
	logs,
	metrics7,
	terminal7,
	files7,
	filesNone7,
	variables7,
	addresses7,
	settings7,
	wsSettings7,
	serverSettings7,
	controlSettings7,
	appsFind7,
	map7,
	mapProxy7,
	restore7,
	addApp7,
	homeEmpty7,
	environments,
]
