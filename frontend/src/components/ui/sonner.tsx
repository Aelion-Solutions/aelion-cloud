"use client"

import {
  CircleCheckIcon,
  InfoIcon,
  Loader2Icon,
  OctagonXIcon,
  TriangleAlertIcon,
} from "lucide-react"
import { useTheme } from "next-themes"
import { Toaster as Sonner, type ToasterProps } from "sonner"

const toastIcons = {
  success: <CircleCheckIcon className="size-3.5 text-success" />,
  info: <InfoIcon className="size-3.5 text-primary" />,
  warning: <TriangleAlertIcon className="size-3.5 text-warning" />,
  error: <OctagonXIcon className="size-3.5 text-destructive" />,
  loading: <Loader2Icon className="size-3.5 animate-spin text-muted-foreground" />,
}

const toastClassNames = {
  toast:
    "ae-toast group toast group-[.toaster]:bg-card group-[.toaster]:text-foreground group-[.toaster]:border-border/70 group-[.toaster]:shadow-none",
  title: "ae-toast__title",
  description: "ae-toast__description group-[.toast]:text-muted-foreground",
  actionButton:
    "ae-toast__action group-[.toast]:bg-primary group-[.toast]:text-primary-foreground",
  cancelButton:
    "ae-toast__cancel group-[.toast]:bg-muted group-[.toast]:text-muted-foreground",
  closeButton:
    "ae-toast__close group-[.toast]:border-border/70 group-[.toast]:bg-card group-[.toast]:text-muted-foreground",
  success: "ae-toast--success",
  error: "ae-toast--error",
  warning: "ae-toast--warning",
  info: "ae-toast--info",
  loading: "ae-toast--loading",
}

const toastCssVars = {
  "--normal-bg": "var(--card)",
  "--normal-text": "var(--foreground)",
  "--normal-border": "color-mix(in oklab, var(--border) 70%, transparent)",
  "--border-radius": "var(--radius-md)",
  "--success-bg": "var(--card)",
  "--success-text": "var(--foreground)",
  "--success-border": "color-mix(in oklab, var(--border) 70%, transparent)",
  "--error-bg": "var(--card)",
  "--error-text": "var(--foreground)",
  "--error-border": "color-mix(in oklab, var(--border) 70%, transparent)",
  "--warning-bg": "var(--card)",
  "--warning-text": "var(--foreground)",
  "--warning-border": "color-mix(in oklab, var(--border) 70%, transparent)",
  "--info-bg": "var(--card)",
  "--info-text": "var(--foreground)",
  "--info-border": "color-mix(in oklab, var(--border) 70%, transparent)",
} as React.CSSProperties

const Toaster = ({ ...props }: ToasterProps) => {
  const { theme = "system" } = useTheme()

  return (
    <Sonner
      theme={theme as ToasterProps["theme"]}
      className="toaster group ae-toaster"
      position="bottom-left"
      gap={8}
      offset={12}
      visibleToasts={4}
      icons={toastIcons}
      toastOptions={{ classNames: toastClassNames }}
      style={toastCssVars}
      {...props}
    />
  )
}

export { Toaster }
