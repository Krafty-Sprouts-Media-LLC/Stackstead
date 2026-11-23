// Copy to the clipboard and say so: shared by every screen with a command,
// link or key to copy.
import { toast } from 'sonner'

/** Copies text and says so. */
export function copy(text: string) {
	navigator.clipboard.writeText(text).then(
		() => toast.success('Copied.'),
		() => toast.error('Could not copy. Select the text and copy it yourself.'),
	)
}
