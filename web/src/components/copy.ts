// Copy to the clipboard and say so: shared by every screen with a command,
// link or key to copy.
import { toast } from 'sonner'

/**
 * Copies text and says whether it worked, without saying anything itself.
 * Over plain http `navigator.clipboard` is missing: that is false, not a throw.
 */
export async function copyQuietly(text: string): Promise<boolean> {
	try {
		if (!navigator.clipboard) return false
		await navigator.clipboard.writeText(text)
		return true
	} catch {
		return false
	}
}

/** Copies text and says so, in the words given; or that it could not. */
export function copy(text: string, said = 'Copied.') {
	void copyQuietly(text).then((ok) =>
		ok ? toast.success(said) : toast.error('Could not copy. Select the text and copy it yourself.'),
	)
}
