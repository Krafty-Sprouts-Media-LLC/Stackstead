import { Button as ButtonPrimitive } from "@base-ui/react/button"
import { cva, type VariantProps } from "class-variance-authority"
import { cn } from "@/lib/utils"

// V7's buttons (redesign/v7 app.css .btn and its kinds) in v10's colours (#2046 step 1): no border, an
// inset outline on the plain one, the brand colour for the primary, nothing for ghost; 34, 30 and
// 26 px high with 13.5, 13 and 12.5 px text and 9, 8 and 7 px corners; the
// background, outline and colour move in .14s, a press shrinks it to .97, and
// an unavailable one fades to .45.
const variants = cva(
  "group/button inline-flex items-center justify-center font-medium whitespace-nowrap transition-btn outline-none select-none focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand active:scale-97 disabled:pointer-events-none disabled:opacity-45 aria-invalid:shadow-focus [&_svg]:pointer-events-none [&_svg]:shrink-0 [&_svg:not([class*='size-'])]:size-4",
  {
    variants: {
      variant: {
        default: "bg-brand text-brand-ink shadow-primary hover:bg-brand-2",
        outline: "bg-surface text-ink shadow-edge hover:bg-fill aria-expanded:bg-fill",
        secondary: "bg-fill text-ink hover:bg-fill-2 aria-expanded:bg-fill-2",
        ghost: "bg-transparent text-ink hover:bg-fill aria-expanded:bg-fill",
        destructive: "bg-transparent text-err-ink shadow-edge hover:bg-fill",
        link: "text-brand underline-offset-4 hover:underline",
      },
      size: {
        default: "h-8.5 gap-1.75 rounded-lg px-3.25 text-ui",
        xs: "h-6.5 gap-1.25 rounded-7 px-2 text-note [&_svg:not([class*='size-'])]:size-3.5",
        sm: "h-7.5 gap-1.75 rounded-8 px-2.5 text-more [&_svg:not([class*='size-'])]:size-4",
        lg: "h-9 gap-1.75 rounded-lg px-3.5 text-ui",
        icon: "size-8.5 gap-1.75 rounded-lg text-ui",
        "icon-xs": "size-6.5 gap-1.25 rounded-7 text-note [&_svg:not([class*='size-'])]:size-3.5",
        "icon-sm": "size-7.5 gap-1.75 rounded-8 text-more",
        "icon-lg": "size-9 gap-1.75 rounded-lg text-ui",
      },
    },
    defaultVariants: {
      variant: "default",
      size: "default",
    },
  }
)

/** A button's classes with the ones that clash resolved (a size's corner over the base corner), as a link needs them. */
const buttonVariants = (props?: Parameters<typeof variants>[0]) => cn(variants(props))

function Button({
  className,
  variant = "default",
  size = "default",
  ...props
}: ButtonPrimitive.Props & VariantProps<typeof variants>) {
  return (
    <ButtonPrimitive
      data-slot="button"
      className={cn(buttonVariants({ variant, size, className }))}
      {...props}
    />
  )
}

export { Button, buttonVariants }
