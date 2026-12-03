// Class names joined and merged (clsx + tailwind-merge, by the cn package),
// told about v6's own font sizes (styles.css @theme: text-title, text-ui,
// text-note, text-tag, and text-title-s, text-say, text-head, text-h2, text-more, and V7's text-figure, text-lead,
// text-mono, text-mini, text-tile-xs, text-tile-lg, text-smaller, text-chip) so they are not mistaken for colours and dropped.
import { createCn } from 'cn/config'

export const cn = createCn({
	extend: {
		classGroups: {
			'font-size': [
				{
					text: [
						'title',
						'title-s',
						's7',
						'say',
						'head',
						'h2',
						'sec',
						'fine',
						'mono',
						'ui',
						'note',
						'more',
						'tag',
						'figure',
						'lead',
						'mono',
						'mini',
						'tile-xs',
						'tile-lg',
						'smaller',
						'chip',
						'fine',
						'avatar',
						'log',
						'log-tag',
						'pick-tag',
						'log-note',
						'fine',
						'h3',
						'sline',
					],
				},
			],
			tracking: [{ tracking: ['h2', 'say', 'lead', 'tile', 'cap', 'figure', 'log-tag', 'log-cap', 'say-s'] }],
			'font-weight': [{ font: ['row', 'tile'] }],
			leading: [
				{
					leading: [
						'term',
						'ws',
						'side',
						'name',
						'bar',
						'log-note',
						'log-ctx',
						'cmd',
						'env',
						'row',
						'say-s',
						'sh',
					],
				},
			],
			rounded: [{ rounded: ['chip', 'night', 'avatar', 'panel', 'warn', 'try', 'tick', 'dot'] }],
		},
	},
})
