// The pages the match check compares (e2e/match.mjs): where each opens in
// the drawing and on the dev seed, and its key elements, each a drawing
// selector and the name its live twin carries in `data-match`. `skip` leaves out
// properties that follow the content (the seed's data is not the drawing's),
// and `deliberate` names a difference kept on purpose, with its reason.
import { addApp } from './add-app.mjs'
import { appAlerts } from './app-alerts.mjs'
import {
	addresses7,
	deployments,
	files7,
	logs,
	metrics7,
	terminal7,
	variableNeeds,
	variables7,
} from './app-tools.mjs'
import { gitReturn, invite, lost, signIn } from './door.mjs'
import { environments } from './environments.mjs'
import { frame } from './frame.mjs'
import { home } from './home.mjs'
import { homeEmpty7 } from './home-empty.mjs'
import { ids } from './ids.mjs'
import { activityList, addressList, alertList, appList, backupList, deploymentList } from './lists.mjs'
import { map7, mapProxy7 } from './map.mjs'
import { move, moves } from './moves.mjs'
import { overview } from './overview.mjs'
import { restore7 } from './restore.mjs'
import { addServer, control, server, serverLogs, servers, serverTerminal, updates } from './servers.mjs'
import { appSettings, controlSettings, people, serverSettings, wsSettings } from './settings.mjs'
import { way } from './way.mjs'

export const PAGES = [
	frame,
	home,
	overview,
	deployments,
	appAlerts,
	logs,
	metrics7,
	terminal7,
	files7,
	variables7,
	variableNeeds,
	addresses7,
	appSettings,
	ids,
	wsSettings,
	serverSettings,
	controlSettings,
	map7,
	mapProxy7,
	restore7,
	moves,
	move,
	addApp,
	homeEmpty7,
	environments,
	servers,
	server,
	serverLogs,
	serverTerminal,
	control,
	addServer,
	updates,
	appList,
	deploymentList,
	alertList,
	activityList,
	addressList,
	backupList,
	signIn,
	invite,
	gitReturn,
	lost,
	way,
	people,
]
