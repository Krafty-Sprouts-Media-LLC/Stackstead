// Class names joined and merged (clsx + tailwind-merge, by the cn package),
// told about v6's own font sizes (styles.css @theme: text-title, text-ui,
// text-note, text-tag) so they are not mistaken for colours and dropped.
import { createCn } from 'cn/config'

export const cn = createCn({
	extend: { classGroups: { 'font-size': [{ text: ['title', 'ui', 'note', 'tag'] }] } },
})
