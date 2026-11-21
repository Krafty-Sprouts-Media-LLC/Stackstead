// Version 5 on a phone: the menu button slides version 3's sidebar in and
// out. Above 860px this does nothing and version 3's own folding applies.
;(() => {
	const app = document.querySelector('.app')
	const menu = document.getElementById('menu')
	if (!app || !menu) return
	const scrim = document.createElement('div')
	scrim.className = 'scrim'
	app.append(scrim)
	const phone = () => matchMedia('(max-width: 860px)').matches
	menu.addEventListener(
		'click',
		(e) => {
			if (!phone()) return
			e.stopImmediatePropagation()
			app.classList.toggle('drawer')
		},
		true,
	)
	scrim.addEventListener('click', () => app.classList.remove('drawer'))
	addEventListener('keydown', (e) => e.key === 'Escape' && app.classList.remove('drawer'))
})()
