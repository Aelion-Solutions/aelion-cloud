'use client'

import { useState } from 'react'
import { Check, Copy } from 'lucide-react'
import { toast } from 'sonner'
import { Label } from '@/components/ui/label'
import { Button } from '@/components/ui/button'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import {
  REGISTRATION_SNIPPET_OPTIONS,
  buildRegistrationSnippet,
  type RegistrationSnippetFormat,
} from '@/lib/registration-snippet'

interface RegistrationTokenPickerProps {
  token: string
  backendUrl?: string
  defaultFormat?: RegistrationSnippetFormat
}

export function RegistrationTokenPicker({
  token,
  backendUrl,
  defaultFormat = 'daemonctl',
}: RegistrationTokenPickerProps) {
  const [format, setFormat] = useState<RegistrationSnippetFormat>(defaultFormat)
  const [copied, setCopied] = useState(false)

  const snippet = buildRegistrationSnippet(format, token, backendUrl)

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(snippet)
      setCopied(true)
      toast.success('Copied to clipboard')
      setTimeout(() => setCopied(false), 2000)
    } catch {
      toast.error('Failed to copy')
    }
  }

  return (
    <div className="min-w-0 space-y-2">
      <Label htmlFor="registration-snippet-format">Copy as</Label>
      <Select
        value={format}
        onValueChange={(value) => setFormat(value as RegistrationSnippetFormat)}
      >
        <SelectTrigger id="registration-snippet-format" className="w-full">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          {REGISTRATION_SNIPPET_OPTIONS.map((option) => (
            <SelectItem key={option.value} value={option.value}>
              {option.label}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>

      <div className="relative min-w-0">
        <pre className="max-h-48 overflow-x-auto overflow-y-auto rounded-lg bg-muted p-3 pr-12 font-mono text-xs whitespace-pre">
          <code>{snippet}</code>
        </pre>
        <Button
          type="button"
          variant="ghost"
          size="icon"
          className="absolute top-2 right-2 h-7 w-7"
          onClick={copy}
          aria-label="Copy to clipboard"
        >
          {copied ? (
            <Check className="h-4 w-4 text-success" />
          ) : (
            <Copy className="h-4 w-4" />
          )}
        </Button>
      </div>
    </div>
  )
}
