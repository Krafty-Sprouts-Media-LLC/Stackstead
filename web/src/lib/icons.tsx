// Icons: demo v2 used Phosphor names ("ph-rocket-launch"); v4 uses Lucide (the
// shadcn default). This maps every v2 name, so ported screens keep v2's choices.

import type { LucideIcon, LucideProps } from 'lucide-react'
import * as L from 'lucide-react'

const MAP: Record<string, LucideIcon> = {
	'ph-arrow-clockwise': L.RotateCw,
	'ph-arrow-counter-clockwise': L.RotateCcw,
	'ph-arrow-left': L.ArrowLeft,
	'ph-arrow-right': L.ArrowRight,
	'ph-arrow-square-in': L.SquareArrowDownLeft,
	'ph-arrow-up-right': L.ArrowUpRight,
	'ph-arrows-clockwise': L.RefreshCw,
	'ph-arrows-left-right': L.ArrowLeftRight,
	'ph-article': L.Newspaper,
	'ph-bell': L.Bell,
	'ph-bell-ringing': L.BellRing,
	'ph-bell-simple-ringing': L.BellRing,
	'ph-brackets-curly': L.Braces,
	'ph-brain': L.Brain,
	'ph-broadcast': L.Radio,
	'ph-broom': L.Brush,
	'ph-browser': L.AppWindow,
	'ph-calendar': L.Calendar,
	'ph-caret-down': L.ChevronDown,
	'ph-caret-right': L.ChevronRight,
	'ph-caret-up-down': L.ChevronsUpDown,
	'ph-chart-bar': L.ChartColumn,
	'ph-chart-line': L.ChartLine,
	'ph-chart-line-up': L.TrendingUp,
	'ph-chart-pie-slice': L.ChartPie,
	'ph-chat-circle': L.MessageCircle,
	'ph-chats': L.MessagesSquare,
	'ph-check': L.Check,
	'ph-check-circle': L.CircleCheck,
	'ph-circle': L.Circle,
	'ph-circle-notch': L.LoaderCircle,
	'ph-clock': L.Clock,
	'ph-clock-counter-clockwise': L.History,
	'ph-cloud': L.Cloud,
	'ph-cloud-arrow-up': L.CloudUpload,
	'ph-code': L.Code,
	'ph-copy': L.Copy,
	'ph-cube': L.Box,
	'ph-database': L.Database,
	'ph-dots-three': L.Ellipsis,
	'ph-download-simple': L.Download,
	'ph-envelope': L.Mail,
	'ph-export': L.Share,
	'ph-file-code': L.FileCode,
	'ph-file-html': L.FileCode2,
	'ph-file-text': L.FileText,
	'ph-flask': L.FlaskConical,
	'ph-floppy-disk': L.Save,
	'ph-flow-arrow': L.Workflow,
	'ph-folder-dashed': L.FolderDot,
	'ph-folder-plus': L.FolderPlus,
	'ph-folder-simple': L.Folder,
	'ph-folders': L.Folders,
	'ph-gauge': L.Gauge,
	'ph-gear': L.Settings,
	'ph-gear-six': L.Settings2,
	'ph-git-branch': L.GitBranch,
	'ph-git-commit': L.GitCommitHorizontal,
	'ph-git-diff': L.GitCompare,
	'ph-git-pull-request': L.GitPullRequest,
	'ph-github-logo': L.GitMerge, // Lucide has no brand logos
	'ph-globe': L.Globe,
	'ph-globe-hemisphere-west': L.Earth,
	'ph-hand': L.Hand,
	'ph-hard-drives': L.HardDrive,
	'ph-heartbeat': L.HeartPulse,
	'ph-hexagon': L.Hexagon,
	'ph-house': L.House,
	'ph-leaf': L.Leaf,
	'ph-lightbulb': L.Lightbulb,
	'ph-link': L.Link,
	'ph-lightning': L.Zap,
	'ph-list': L.Menu,
	'ph-list-checks': L.ListChecks,
	'ph-lock-simple': L.Lock,
	'ph-magnifying-glass': L.Search,
	'ph-minus': L.Minus,
	'ph-moon': L.Moon,
	'ph-paper-plane-right': L.SendHorizontal,
	'ph-paper-plane-tilt': L.Send,
	'ph-play': L.Play,
	'ph-plugs': L.Plug,
	'ph-plugs-connected': L.PlugZap,
	'ph-plus': L.Plus,
	'ph-power': L.Power,
	'ph-queue': L.ListOrdered,
	'ph-rocket': L.Rocket,
	'ph-rocket-launch': L.Rocket,
	'ph-scroll': L.ScrollText,
	'ph-seal-check': L.BadgeCheck,
	'ph-shield': L.Shield,
	'ph-shield-check': L.ShieldCheck,
	'ph-sliders': L.SlidersVertical,
	'ph-sliders-horizontal': L.SlidersHorizontal,
	'ph-sparkle': L.Sparkles,
	'ph-squares-four': L.LayoutGrid,
	'ph-stack': L.Layers,
	'ph-stop': L.Square,
	'ph-storefront': L.Store,
	'ph-sun': L.Sun,
	'ph-table': L.Table,
	'ph-terminal-window': L.SquareTerminal,
	'ph-user': L.User,
	'ph-sign-in': L.LogIn,
	'ph-user-plus': L.UserPlus,
	'ph-users': L.Users,
	'ph-warning': L.TriangleAlert,
	'ph-warning-circle': L.CircleAlert,
	'ph-wrench': L.Wrench,
	'ph-x': L.X,
	'ph-x-circle': L.CircleX,
}

const pascal = (name: string) =>
	name
		.split('-')
		.map((w) => w.charAt(0).toUpperCase() + w.slice(1))
		.join('')

/**
 * The Lucide icon for a name: a v2 name ("ph-bell") or a Lucide name as the
 * redesign uses them ("triangle-alert"); a plain box if unknown.
 */
export function iconFor(name: string): LucideIcon {
	if (MAP[name]) return MAP[name]
	const found = (L as unknown as Record<string, LucideIcon | undefined>)[pascal(name)]
	return found && name.length > 0 && !name.startsWith('ph-') ? found : L.Box
}

/** Renders an icon by name: <Icon name="ph-rocket-launch" /> or <Icon name="rocket" />. */
export function Icon({ name, ...props }: { name: string } & LucideProps) {
	const C = iconFor(name)
	return <C aria-hidden {...props} />
}
