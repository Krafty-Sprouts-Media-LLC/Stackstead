"use client"

import * as React from "react"
import { Dialog as DialogPrimitive } from "@base-ui/react/dialog"
import { cn } from "@/lib/utils"

import { Glyph, type GlyphName } from "@/components/glyph"
import { Button } from "@/components/ui/button"

function Dialog({ ...props }: DialogPrimitive.Root.Props) {
  return <DialogPrimitive.Root data-slot="dialog" {...props} />
}

function DialogTrigger({ ...props }: DialogPrimitive.Trigger.Props) {
  return <DialogPrimitive.Trigger data-slot="dialog-trigger" {...props} />
}

function DialogPortal({ ...props }: DialogPrimitive.Portal.Props) {
  return <DialogPrimitive.Portal data-slot="dialog-portal" {...props} />
}

function DialogClose({ ...props }: DialogPrimitive.Close.Props) {
  return <DialogPrimitive.Close data-slot="dialog-close" {...props} />
}

function DialogOverlay({
  className,
  ...props
}: DialogPrimitive.Backdrop.Props) {
  return (
    <DialogPrimitive.Backdrop
      data-slot="dialog-overlay"
      className={cn(
        "fixed inset-0 isolate z-50 bg-black/10 duration-100 supports-backdrop-filter:backdrop-blur-xs data-open:animate-in data-open:fade-in-0 data-closed:animate-out data-closed:fade-out-0",
        className
      )}
      {...props}
    />
  )
}

/** The icon at a panel's head, handed from its content to its header. */
const HeadIcon = React.createContext<GlyphName | undefined>(undefined)

const BOX =
  "top-1/2 left-1/2 grid max-h-[calc(100dvh-2rem)] w-full max-w-[calc(100%-2rem)] -translate-x-1/2 -translate-y-1/2 gap-4 rounded-xl p-4 ring-1 ring-foreground/10 duration-100 sm:max-w-sm data-open:animate-in data-open:fade-in-0 data-open:zoom-in-95 data-closed:animate-out data-closed:fade-out-0 data-closed:zoom-out-95"

// A form fills the panel, so its buttons stand at the foot however short it is.
const PANEL =
  "inset-y-0 right-0 flex h-full w-full flex-col gap-4.5 border-l border-line px-slide tracking-body shadow-lg transition duration-200 ease-in-out data-ending-style:translate-x-[2.5rem] data-ending-style:opacity-0 data-starting-style:translate-x-[2.5rem] data-starting-style:opacity-0 [&>form]:flex [&>form]:min-h-0 [&>form]:flex-1 [&>form]:flex-col"

/**
 * What a dialog holds. With an icon it is v10's side panel (redesign/v10-refresh drawers.css): its
 * heading and its buttons stay while the middle scrolls, as components/side-panel.tsx, whose look
 * it shares (#2169). Without one it is a box in the middle, for Search anything.
 */
function DialogContent({
  className,
  children,
  showCloseButton = true,
  icon,
  wide,
  ...props
}: DialogPrimitive.Popup.Props & {
  showCloseButton?: boolean
  icon?: GlyphName
  /** For a table or a file. */
  wide?: boolean
}) {
  return (
    <DialogPortal>
      <DialogOverlay className={icon && "bg-slide-veil"} />
      <DialogPrimitive.Popup
        data-slot="dialog-content"
        className={cn(
          "fixed z-50 overflow-y-auto overscroll-contain bg-popover text-sm text-popover-foreground outline-none",
          icon ? PANEL : BOX,
          icon && (wide ? "sm:max-w-3xl" : "sm:max-w-131"),
          className
        )}
        {...props}
      >
        <HeadIcon.Provider value={icon}>{children}</HeadIcon.Provider>
        {showCloseButton && (
          <DialogPrimitive.Close
            data-slot="dialog-close"
            render={
              <Button
                variant={icon ? "outline" : "ghost"}
                className={
                  icon
                    ? "fixed top-6 right-slide z-20 max-sm:top-4"
                    : "absolute top-2 right-2"
                }
                size={icon ? "icon" : "icon-sm"}
              />
            }
          >
            <Glyph name="x" size="sm" />
            <span className="sr-only">Close</span>
          </DialogPrimitive.Close>
        )}
      </DialogPrimitive.Popup>
    </DialogPortal>
  )
}

function DialogHeader({
  className,
  children,
  ...props
}: React.ComponentProps<"div">) {
  const icon = React.useContext(HeadIcon)
  if (!icon)
    return (
      <div
        data-slot="dialog-header"
        className={cn("flex flex-col gap-2", className)}
        {...props}
      >
        {children}
      </div>
    )
  return (
    <div
      data-slot="dialog-header"
      className={cn(
        "sticky top-0 z-10 -mx-slide flex flex-none items-start gap-3.5 border-b border-line bg-popover px-slide py-5.25 pr-20 max-sm:gap-2.5 max-sm:py-3.75",
        className
      )}
      {...props}
    >
      <span
        aria-hidden
        className="grid size-10.5 shrink-0 place-items-center rounded-12 bg-brand-soft text-brand max-sm:size-8.75 max-sm:rounded-10"
      >
        <Glyph name={icon} size="lg" />
      </span>
      <div className="grid min-h-10.5 min-w-0 content-center gap-1 wrap-anywhere max-sm:min-h-8.75">
        {children}
      </div>
    </div>
  )
}

function DialogFooter({
  className,
  showCloseButton = false,
  children,
  ...props
}: React.ComponentProps<"div"> & {
  showCloseButton?: boolean
}) {
  const icon = React.useContext(HeadIcon)
  return (
    <div
      data-slot="dialog-footer"
      className={cn(
        icon
          ? // The main button first, at the left, as every side panel has it.
            "sticky bottom-0 z-10 -mx-slide mt-auto flex flex-none flex-row-reverse flex-wrap items-center justify-end gap-2.5 border-t border-line bg-popover px-slide py-4"
          : "-mx-4 -mb-4 flex flex-col-reverse gap-2 rounded-b-xl border-t bg-muted/50 p-4 sm:flex-row sm:justify-end",
        className
      )}
      {...props}
    >
      {children}
      {showCloseButton && (
        <DialogPrimitive.Close render={<Button variant="outline" />}>
          Close
        </DialogPrimitive.Close>
      )}
    </div>
  )
}

function DialogTitle({ className, ...props }: DialogPrimitive.Title.Props) {
  const icon = React.useContext(HeadIcon)
  return (
    <DialogPrimitive.Title
      data-slot="dialog-title"
      className={cn(
        icon
          ? "text-slide font-title8 tracking-slide max-sm:text-slide-s"
          : "cn-font-heading text-base leading-none font-medium",
        className
      )}
      {...props}
    />
  )
}

function DialogDescription({
  className,
  ...props
}: DialogPrimitive.Description.Props) {
  return (
    <DialogPrimitive.Description
      data-slot="dialog-description"
      className={cn(
        "text-note leading-normal text-ink-2 *:[a]:underline *:[a]:underline-offset-3 *:[a]:hover:text-foreground",
        className
      )}
      {...props}
    />
  )
}

export {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogOverlay,
  DialogPortal,
  DialogTitle,
  DialogTrigger,
}
