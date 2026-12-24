// Formatting numbers and times for people: sizes in GB, rates in Mb/s,
// "3 min ago", and percentages without false precision.

const GB = 1024 ** 3

/** Bytes as GB with one decimal under 10 GB, whole GB above ("3.4 GB", "160 GB"). */
export function gb(bytes: number): string {
	const v = bytes / GB
	return `${v < 10 ? v.toFixed(1) : Math.round(v)} GB`
}

/**
 * How old a figure is, for numbers that are re-read often (#1795): "as of 12 s ago",
 * then minutes and hours. `readAt` is when the figure was current, in ms on the browser's clock
 * (a sample's time, or the moment of a read); 0 is no figure yet and says nothing.
 */
export function asOf(readAt: number, now = Date.now()): string {
	if (!readAt) return ''
	const s = Math.max(0, Math.round((now - readAt) / 1000))
	if (s < 3) return 'as of just now'
	if (s < 60) return `as of ${s} s ago`
	if (s < 3600) return `as of ${Math.round(s / 60)} min ago`
	return `as of ${Math.round(s / 3600)} h ago`
}

/** Memory as V7's lists say it (the v7 drawing fmtMb): "512 MB" below a gigabyte, else gigabytes to one decimal, a whole one without it: "2 GB", "1.5 GB". */
export function mem(bytes: number): string {
	const mb = bytes / 1024 ** 2
	return mb >= 1000 ? `${+(mb / 1024).toFixed(1)} GB` : `${Math.round(mb)} MB`
}

/** Bytes for people, at most three figures: "412 KB", "61 MB", "2.4 GB". */
export function size(bytes: number): string {
	const units = ['bytes', 'KB', 'MB', 'GB', 'TB']
	let v = Math.abs(bytes)
	let i = 0
	while (v >= 1024 && i < units.length - 1) {
		v /= 1024
		i++
	}
	const n = i > 0 && v < 10 ? v.toFixed(1) : String(Math.round(v))
	return `${bytes < 0 ? '-' : ''}${n} ${units[i]}`
}

/** used as a whole percentage of total (0 when total is unknown). */
export function pct(used: number, total: number): number {
	return total > 0 ? Math.round((used / total) * 100) : 0
}

/** Bits per second from bytes per second, as Mb/s or kb/s. */
export function rate(bytesPerSec: number): string {
	const bits = bytesPerSec * 8
	if (bits >= 1e6) return `${(bits / 1e6).toFixed(bits >= 1e7 ? 0 : 1)} Mb/s`
	return `${Math.round(bits / 1e3)} kb/s`
}

/** How long ago, as V7's lists say it (the v7 drawing agoText): "just now", "5 min ago", "3 h ago", "2 d ago". */
export function agoShort(iso: string, now = Date.now()): string {
	const s = Math.max(0, (now - Date.parse(iso)) / 1000)
	if (s < 45) return 'just now'
	if (s < 3600) return `${Math.round(s / 60)} min ago`
	if (s < 86400) return `${Math.round(s / 3600)} h ago`
	return `${Math.round(s / 86400)} d ago`
}

/** How long ago, as v10's panels say it (redesign/v10 rel8): "just now", "41m ago", "7h ago", "2d ago". */
export function agoTiny(iso: string, now = Date.now()): string {
	return agoShort(iso, now).replace(' min ago', 'm ago').replace(' h ago', 'h ago').replace(' d ago', 'd ago')
}

/** "just now", "5 min ago", "3 h ago", "2 days ago". */
export function ago(iso: string | null | undefined, now = Date.now()): string {
	if (!iso) return 'never'
	const s = Math.max(0, Math.round((now - Date.parse(iso)) / 1000))
	if (s < 45) return 'just now'
	if (s < 3600) return `${Math.max(1, Math.round(s / 60))} min ago`
	if (s < 48 * 3600) return `${Math.round(s / 3600)} h ago`
	return `${Math.round(s / 86400)} days ago`
}

/** A short local time for chart labels: "14:05", or "Mon 14:05" for ranges over a day. */
export function chartTime(iso: string, withDay: boolean): string {
	const d = new Date(iso)
	const t = d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
	return withDay ? `${d.toLocaleDateString([], { weekday: 'short' })} ${t}` : t
}

/** The whole days from a to b, by the calendar in the viewer's zone (a 23- or 25-hour day is still one day). */
function dayGap(a: Date, b: Date): number {
	return Math.round(
		(new Date(b.getFullYear(), b.getMonth(), b.getDate()).getTime() -
			new Date(a.getFullYear(), a.getMonth(), a.getDate()).getTime()) /
			86_400_000,
	)
}

/** A day as "Nov 28", with the year ("Nov 28 2025") when it is not this year's. */
export function day(iso: string, now = new Date()): string {
	const d = new Date(iso)
	if (Number.isNaN(d.getTime())) return ''
	const date = d.toLocaleDateString([], { day: 'numeric', month: 'short' })
	return d.getFullYear() === now.getFullYear() ? date : `${date} ${d.getFullYear()}`
}

/**
 * Every date and time the dashboard writes for an event, as the drawings do (the v7 drawing when()),
 * 24-hour, in the viewer's time zone. Past: "today 11:37", "yesterday 06:50", "Thu 10:35" within the
 * week, else "Nov 28 10:35". Future: "today 18:00", "tomorrow 03:00", else the date ("Dec 12 03:00"),
 * never a weekday. A date (not a weekday) in another year carries the year ("Nov 28 2025 10:35"). A bad date is "".
 */
export function when(iso: string, now = new Date()): string {
	const d = new Date(iso)
	if (Number.isNaN(d.getTime())) return ''
	const t = d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', hour12: false })
	const days = dayGap(d, now)
	if (days === 0) return `today ${t}`
	if (days === 1) return `yesterday ${t}`
	if (days === -1) return `tomorrow ${t}`
	if (days > 1 && days < 7) return `${d.toLocaleDateString([], { weekday: 'short' })} ${t}`
	return `${day(iso, now)} ${t}`
}

/** A day as a label for a row or a picker, not an event: "Thu 19 Nov". */
export function dayLabel(iso: string): string {
	return new Date(iso)
		.toLocaleDateString('en-GB', { weekday: 'short', day: 'numeric', month: 'short' })
		.replace(',', '')
}

/** The day of a time in the viewer's zone, as a date field writes it: "2026-12-23". */
export function dayKey(at: string): string {
	const d = new Date(at)
	const two = (n: number) => String(n).padStart(2, '0')
	return `${d.getFullYear()}-${two(d.getMonth() + 1)}-${two(d.getDate())}`
}

/** A day's heading: "Wednesday 23 December", with the year when it is not this one. */
export function dayHead(at: string): string {
	const d = new Date(at)
	return d.toLocaleDateString('en-GB', {
		weekday: 'long',
		day: 'numeric',
		month: 'long',
		...(d.getFullYear() === new Date().getFullYear() ? {} : { year: 'numeric' }),
	})
}

/** The exact time, for a title on a relative one: "Thu 28 Nov 2026, 10:34:12 UTC+1". */
export function whenExact(iso: string): string {
	const d = new Date(iso)
	if (Number.isNaN(d.getTime())) return ''
	const s = d.toLocaleString([], {
		weekday: 'short',
		day: 'numeric',
		month: 'short',
		year: 'numeric',
		hour: '2-digit',
		minute: '2-digit',
		second: '2-digit',
		hour12: false,
	})
	return `${s} ${zoneName()}`
}

/** The offset of the viewer's time zone: "UTC+1". */
export function zoneName() {
	const m = -new Date().getTimezoneOffset()
	if (m === 0) return 'UTC'
	const h = Math.trunc(Math.abs(m) / 60)
	const r = Math.abs(m) % 60
	return `UTC${m > 0 ? '+' : '−'}${h}${r ? `:${String(r).padStart(2, '0')}` : ''}`
}

/**
 * A clock time as the V7 drawings write it: "9:24 PM" today, "3 Dec, 9:24 PM"
 * on another day (#947 review).
 */
export function clockWhen(iso: string, now = new Date()): string {
	const d = new Date(iso)
	const t = d.toLocaleTimeString('en-US', { hour: 'numeric', minute: '2-digit', hour12: true })
	return d.toDateString() === now.toDateString()
		? t
		: `${d.toLocaleDateString('en-GB', { day: 'numeric', month: 'short' })}, ${t}`
}

/**
 * A time inside a sentence ("kept the 21:07 version", "back to the Nov 28 10:35 deploy"): when()
 * without its "today", and the date, not a word, on another day. A bad date is "".
 */
export function whenIn(iso: string, now = new Date()): string {
	const d = new Date(iso)
	if (Number.isNaN(d.getTime())) return ''
	return d.toDateString() === now.toDateString() ? clock(iso) : `${day(iso, now)} ${clock(iso)}`
}

/** A local clock time with seconds: "14:32:07"; empty for no time. */
export function clockSeconds(iso?: string | null): string {
	return iso
		? new Date(iso).toLocaleTimeString([], {
				hour: '2-digit',
				minute: '2-digit',
				second: '2-digit',
				hour12: false,
			})
		: ''
}

/** A local clock time: "14:32". */
export function clock(iso: string): string {
	return new Date(iso).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', hour12: false })
}

/**
 * A deploy log line as the helper wrote it: the server's clock in UTC, then two spaces, then the
 * message ("16:49:07  Pulling the image"). The stored line never changes; this only moves the shown
 * clock by the viewer's offset from UTC, in minutes (zoneOffset). Lines without that exact
 * two-space form (an app's own output) are shown as they are, because their times are not ours.
 */
export function localLogLine(line: string, offsetMinutes: number): string {
	const m = /^(\d{2}):(\d{2}):(\d{2}) {2}/.exec(line)
	if (!m) return line
	const minutes = (((Number(m[1]) * 60 + Number(m[2]) + offsetMinutes) % 1440) + 1440) % 1440
	const hh = String(Math.trunc(minutes / 60)).padStart(2, '0')
	const mm = String(minutes % 60).padStart(2, '0')
	return `${hh}:${mm}:${m[3]}${line.slice(8)}`
}

/** The viewer's offset from UTC in minutes at the moment iso (summer time included). */
export function zoneOffset(iso: string): number {
	return -new Date(iso).getTimezoneOffset()
}

/**
 * Sentences from the control server give a time of day as "14:02 UTC" (#1806): it does not know
 * the viewer's zone. This shows each as the viewer's own clock ("15:02"), moved by the offset at
 * the moment `at` (an instant the sentence is about; now when none). Only "HH:MM UTC" alone is
 * moved: a longer time ("15:04:05 UTC") or one with a date is left as it is.
 */
export function localUtcClocks(text: string, at?: string | null): string {
	const t = at && !Number.isNaN(Date.parse(at)) ? at : new Date().toISOString()
	const offset = zoneOffset(t)
	return text.replace(
		/(?<![\d:])(?<!\d{1,2} [A-Z][a-z]{2,8} )(\d{2}):(\d{2}) UTC\b(?![+-]\d)/g,
		(_, h: string, m: string) => {
			const minutes = (((Number(h) * 60 + Number(m) + offset) % 1440) + 1440) % 1440
			return `${String(Math.trunc(minutes / 60)).padStart(2, '0')}:${String(minutes % 60).padStart(2, '0')}`
		},
	)
}

/**
 * localLogLine for a whole log: each line's offset is taken at that line's own moment, so lines
 * after a daylight-saving change are not an hour off (#1118). A line carries only a clock time,
 * so its day is the deploy's, and a time earlier than the line before it means midnight passed.
 */
export function localLogLines(lines: string[], createdAt: string): string[] {
	const start = new Date(createdAt)
	let day = Date.UTC(start.getUTCFullYear(), start.getUTCMonth(), start.getUTCDate())
	let prev = -1
	return lines.map((line) => {
		const m = /^(\d{2}):(\d{2}):(\d{2}) {2}/.exec(line)
		if (!m) return line
		const secs = Number(m[1]) * 3600 + Number(m[2]) * 60 + Number(m[3])
		if (secs < prev) day += 86_400_000
		prev = secs
		return localLogLine(line, zoneOffset(new Date(day + secs * 1000).toISOString()))
	})
}

/**
 * A moment as the viewer's own clock, with its offset: "2026-12-11 06:03:02.123+01:00". For a log
 * taken out of the page, whose first line says so (LOCAL_TIMES_NOTE). Not a date it can read: it
 * is returned as it came.
 */
export function localStamp(iso: string): string {
	const d = new Date(iso)
	if (Number.isNaN(d.getTime())) return iso
	const off = -d.getTimezoneOffset()
	const p = (n: number, w = 2) => String(Math.abs(n)).padStart(w, '0')
	const ms = /\.\d+/.test(iso) ? `.${p(d.getMilliseconds(), 3)}` : ''
	return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}${ms}${off < 0 ? '-' : '+'}${p(Math.trunc(off / 60))}:${p(off % 60)}`
}

/** The first line of a log taken out of the page: it says whose clock the times are on. */
export const LOCAL_TIMES_NOTE = () => `# Times are in your local time (${zoneName()}).`

/** A volume's name as people read it: an anonymous one's first 12 characters (#227). */
export function shortVolume(name: string): string {
	return /^[0-9a-f]{64}$/.test(name) ? `${name.slice(0, 12)}…` : name
}
