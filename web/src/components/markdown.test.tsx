// The Markdown renderer: the assistant's answers and the release notes show
// formatted text, and nothing an answer writes can become HTML or a link to
// somewhere unsafe.
import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { Markdown } from '@/components/markdown'

describe('Markdown', () => {
	it('renders bold, italic and inline code', () => {
		const { container } = render(<Markdown text="A **bold** word, an *italic* one and `code`." />)
		expect(container.querySelector('strong')).toHaveTextContent('bold')
		expect(container.querySelector('em')).toHaveTextContent('italic')
		expect(container.querySelector('code')).toHaveTextContent('code')
		expect(container).toHaveTextContent('A bold word, an italic one and code.')
	})

	it('does not italicise words that contain underscores', () => {
		const { container } = render(<Markdown text="Set snake_case_name here" />)
		expect(container.querySelector('em')).toBeNull()
		expect(container).toHaveTextContent('Set snake_case_name here')
	})

	it('renders bullet and numbered lists', () => {
		const { container } = render(<Markdown text={'- first\n- second\n\n1. one\n2. two'} />)
		const ul = container.querySelector('ul')
		const ol = container.querySelector('ol')
		expect(ul?.querySelectorAll('li')).toHaveLength(2)
		expect(ul).toHaveTextContent('second')
		expect(ol?.querySelectorAll('li')).toHaveLength(2)
		expect(ol).toHaveTextContent('two')
	})

	it('renders paragraphs, line breaks and headings', () => {
		const { container } = render(<Markdown text={'### Fixed\nFirst line\nsecond line\n\nNew paragraph'} />)
		expect(screen.getByText('Fixed')).toBeInTheDocument()
		expect(container.querySelectorAll('p')).toHaveLength(3)
		expect(container.querySelector('br')).not.toBeNull()
		expect(screen.getByText('New paragraph')).toBeInTheDocument()
	})

	it('turns an https link into a link', () => {
		render(<Markdown text="See [#745](https://example.com/issues/745)." />)
		const link = screen.getByRole('link', { name: '#745' })
		expect(link).toHaveAttribute('href', 'https://example.com/issues/745')
		expect(link).toHaveAttribute('rel', 'noopener noreferrer')
	})

	it('turns a path inside the dashboard into a link', () => {
		render(<Markdown text="Open [Activity](/w1/activity)" />)
		expect(screen.getByRole('link', { name: 'Activity' })).toHaveAttribute('href', '/w1/activity')
	})

	it('keeps a javascript: link as text, not a link', () => {
		const { container } = render(<Markdown text="[click](javascript:alert(1))" />)
		expect(container.querySelector('a')).toBeNull()
		expect(container).toHaveTextContent('click')
	})

	it('keeps other schemes, protocol-relative and data links as text', () => {
		const { container } = render(
			<Markdown
				text={'[a](http://example.com) [b](//evil.example) [c](data:text/html,x) [d](JaVaScRiPt:x)'}
			/>,
		)
		expect(container.querySelector('a')).toBeNull()
		expect(container).toHaveTextContent('a b c d')
	})

	it('keeps a script tag and HTML as text', () => {
		const { container } = render(<Markdown text={'<script>alert(1)</script> <img src=x onerror=alert(2)>'} />)
		expect(container.querySelector('script')).toBeNull()
		expect(container.querySelector('img')).toBeNull()
		expect(container).toHaveTextContent('<script>alert(1)</script> <img src=x onerror=alert(2)>')
	})
})
