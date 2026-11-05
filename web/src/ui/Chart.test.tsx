// Chart: gaps for missing samples, the empty state, hover readout, threshold.
import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { Chart } from './Chart'

const box = {
	left: 0,
	width: 200,
	top: 0,
	height: 100,
	right: 200,
	bottom: 100,
	x: 0,
	y: 0,
	toJSON: () => ({}),
}

describe('Chart', () => {
	it('renders a gap for null values', () => {
		const { container } = render(<Chart series={[{ name: 'CPU', values: [1, 2, null, 4] }]} unit="%" />)
		// The line is drawn as one path per run of samples: [1, 2] and [4].
		expect(container.querySelectorAll('path[data-line]')).toHaveLength(2)
	})

	it('draws one path when nothing is missing', () => {
		const { container } = render(<Chart series={[{ name: 'CPU', values: [1, 2, 3, 4] }]} unit="%" />)
		expect(container.querySelectorAll('path[data-line]')).toHaveLength(1)
	})

	it('says so when there is no data at all', () => {
		render(<Chart series={[{ name: 'CPU', values: [null, null, null] }]} unit="%" />)
		expect(screen.getByText('No samples in this time range yet.')).toBeInTheDocument()
	})

	it('shows the value under the pointer, and "No sample" for a gap', () => {
		render(
			<Chart
				series={[{ name: 'CPU', values: [10, null, 30] }]}
				labels={['09:00', '09:01', '09:02']}
				unit="%"
			/>,
		)
		const plot = screen.getByTestId('chart-plot')
		plot.getBoundingClientRect = () => box
		fireEvent.mouseMove(plot, { clientX: 0 })
		expect(screen.getByRole('tooltip')).toHaveTextContent('09:00')
		expect(screen.getByRole('tooltip')).toHaveTextContent('10%')
		fireEvent.mouseMove(plot, { clientX: 100 })
		expect(screen.getByRole('tooltip')).toHaveTextContent('No sample')
		fireEvent.mouseLeave(plot)
		expect(screen.queryByRole('tooltip')).toBeNull()
	})

	it('draws a labelled threshold line', () => {
		render(
			<Chart
				series={[{ name: 'Disk', values: [50, 60] }]}
				unit="%"
				max={100}
				threshold={{ value: 90, label: 'Alert at 90%' }}
			/>,
		)
		expect(screen.getByText('Alert at 90%')).toBeInTheDocument()
	})
})
