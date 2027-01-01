// The line chart leaves a gap where nothing was read (#2311): a server that was off is not one that
// used nothing.
import { render, screen } from '@testing-library/react'
import { expect, it } from 'vitest'
import { LineChart } from '@/components/line-chart'

it('draws each run of readings by itself, and nothing at zero for the times between', () => {
	render(<LineChart name="CPU" values={[null, null, 40, 50, null, 20, null]} height={145} max={100} />)
	const lines = [...screen.getByRole('img', { name: 'CPU' }).querySelectorAll('path')].map(
		(p) => p.getAttribute('d') ?? '',
	)
	const line = lines[lines.length - 1]
	expect(line.match(/M/g)).toHaveLength(2)
	expect(line).toMatch(/^M33\.33,/)
	expect(line).not.toContain(',144.00')
})
