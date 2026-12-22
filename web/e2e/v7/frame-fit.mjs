// The frame a page not rebuilt yet sits in (#2046 step 2). Since step 2 the dashboard's frame is
// v10's (a 232px workspace menu, or its 62px strip and a page's own 222px column, and a 64px top
// bar), while such a page is still held to its v7 drawing, whose frame is v7's (248px and 54px).
// The page is what is compared, not the frame around it: so before the compare, the v7 drawing's
// frame takes the live frame's width and height, and the page in both has the same room and place.
// The frame itself is compared with v10 (frame.mjs, drawing: 'v10').

/** The live frame's menu width and top bar height, in px; a phone's menu takes no room (0). */
export async function liveFrame(live) {
	return live.evaluate(() => {
		const side = document.getElementById('sidebar')
		const top = document.querySelector('header[data-v7="top"]')
		const phone = matchMedia('(max-width: 1000px)').matches
		// Where the frame's column lists a page's sections, the page's own tabs step aside.
		const tabs = [...document.querySelectorAll('main nav[aria-label$="sections"]')]
		return {
			tabsGone: tabs.length > 0 && tabs.every((t) => t.getClientRects().length === 0),
			side: phone || !side ? 0 : Math.round(side.getBoundingClientRect().width),
			top: top ? Math.round(top.getBoundingClientRect().height) : 0,
		}
	})
}

/** Gives a v7 drawing's frame (redesign/v7 app.css .frame, .top) the live frame's room. */
export async function fitFrame(live, draw) {
	const g = await liveFrame(live)
	if (!g.top) return
	const css = [
		g.side ? `.frame{grid-template-columns:${g.side}px minmax(0,1fr) !important}` : '',
		g.tabsGone ? '.tabs{display:none !important}' : '',
		`.top{height:${g.top}px !important}`,
	].join('')
	await draw.addStyleTag({ content: css })
	await draw.waitForTimeout(200)
}
