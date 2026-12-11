// Build on GitHub (#1800): the pieces the pages share. A viewer sees where an
// app builds and its pull request, with nothing to press; a deploy built on
// GitHub says so and links to its run.
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import { BuiltOnGitHub, pullNumber, runNumber, WhereItBuilds } from '@/routes/apps/build-where'

afterEach(cleanup)

describe('Where it builds', () => {
	it('shows a viewer the choice and the pull request, and no action', () => {
		render(
			<QueryClientProvider client={new QueryClient()}>
				<WhereItBuilds
					ws="w1"
					projectId="p1"
					where="github"
					pullRequestUrl="https://github.com/acme/telema/pull/7"
					can={false}
				/>
			</QueryClientProvider>,
		)
		expect(screen.getByText('On GitHub')).toBeInTheDocument()
		expect(screen.getByRole('link', { name: 'Pull request #7' })).toBeInTheDocument()
		expect(screen.queryByRole('button')).not.toBeInTheDocument()
	})
})

describe('Built on GitHub', () => {
	it('names the run and links to it', () => {
		render(<BuiltOnGitHub builtOn="github" ciRun="https://github.com/acme/telema/actions/runs/1234" />)
		expect(screen.getByRole('link', { name: 'Built on GitHub, run 1234' })).toHaveAttribute(
			'href',
			'https://github.com/acme/telema/actions/runs/1234',
		)
	})
	it('is plain text, not a link, when the address is not on GitHub', () => {
		render(<BuiltOnGitHub builtOn="github" ciRun="https://evil.example/actions/runs/1234" />)
		expect(screen.queryByRole('link')).not.toBeInTheDocument()
		expect(screen.getByText('Built on GitHub, run 1234')).toBeInTheDocument()
	})
	it('says nothing for a deploy built on the server', () => {
		const { container } = render(<BuiltOnGitHub builtOn="" ciRun="" />)
		expect(container).toBeEmptyDOMElement()
	})
	it('reads the numbers out of the addresses', () => {
		expect(pullNumber('https://github.com/a/b/pull/12')).toBe('12')
		expect(runNumber('https://github.com/a/b/actions/runs/99/attempts/2')).toBe('99')
		expect(runNumber('')).toBeNull()
	})
})
