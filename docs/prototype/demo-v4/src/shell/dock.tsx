// The assistant dock: a side sheet with suggested questions and a chat. Every
// action the assistant proposes still needs approval (Approvals & AI).
import { SendHorizontalIcon, SparklesIcon } from 'lucide-react'
import { useState } from 'react'
import { Button } from '@/components/ui/button'
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { Textarea } from '@/components/ui/textarea'
import { cn } from '@/lib/utils'
import { useApp } from '../state'

const SUGGESTIONS = ['Why is Booking API slow?', 'Why is a backup failing?', 'Is edge-01 running out of disk?', 'What changed today?']

export function AssistantDock() {
	const { dockOpen, closeDock, chat, send, ws } = useApp()
	const [text, setText] = useState('')
	const submit = () => {
		const t = text.trim()
		if (!t) return
		send(t)
		setText('')
	}
	return (
		<Sheet open={dockOpen} onOpenChange={(o: boolean) => !o && closeDock()}>
			<SheetContent side="right" className="flex w-full flex-col gap-0 p-0 sm:max-w-[440px]">
				<SheetHeader className="border-b">
					<SheetTitle className="flex items-center gap-2">
						<SparklesIcon className="size-4 text-cobalt-600 dark:text-cobalt-300" />
						Assistant
					</SheetTitle>
					<SheetDescription>
						Reads your apps, servers, logs and metrics. It never sees secret values, and anything risky waits for your approval.
					</SheetDescription>
				</SheetHeader>
				<div className="scroll-thin flex-1 space-y-3 overflow-y-auto p-4">
					{chat.length === 0 && (
						<div className="space-y-2">
							<p className="text-[13px] text-muted-foreground">
								{ws.approvals.length > 0
									? `${ws.approvals.length} proposed fix${ws.approvals.length > 1 ? 'es are' : ' is'} waiting for your approval. Ask me about anything:`
									: 'Ask me about anything in this workspace:'}
							</p>
							{SUGGESTIONS.map((s) => (
								<Button key={s} variant="outline" size="sm" className="w-full justify-start" onClick={() => send(s)}>
									{s}
								</Button>
							))}
						</div>
					)}
					{chat.map((m, i) => (
						<div
							key={i}
							className={cn(
								'max-w-[90%] rounded-lg px-3 py-2 text-[13px] leading-relaxed',
								m.from === 'you' ? 'ml-auto bg-primary text-primary-foreground' : 'bg-muted',
							)}
						>
							{m.text}
						</div>
					))}
				</div>
				<form
					className="flex items-end gap-2 border-t p-3"
					onSubmit={(e) => {
						e.preventDefault()
						submit()
					}}
				>
					<Textarea
						value={text}
						onChange={(e) => setText(e.target.value)}
						onKeyDown={(e) => {
							if (e.key === 'Enter' && !e.shiftKey) {
								e.preventDefault()
								submit()
							}
						}}
						placeholder="Ask about an app, a server, a backup..."
						rows={2}
						className="min-h-0 resize-none text-[13px]"
						aria-label="Message the assistant"
					/>
					<Button type="submit" size="icon" aria-label="Send">
						<SendHorizontalIcon />
					</Button>
				</form>
			</SheetContent>
		</Sheet>
	)
}
