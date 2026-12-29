'use client'

import { useState } from 'react'
import { Check, Copy } from 'lucide-react'
import { toast } from 'sonner'
import { copyText } from '@/lib/clipboard'
import { ActionButton, SelectField } from '@/ui'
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
      await copyText(snippet)
      setCopied(true)
      toast.success('Copied to clipboard')
      setTimeout(() => setCopied(false), 2000)
    } catch {
      toast.error('Failed to copy')
    }
  }

  return (
    <div className="min-w-0 space-y-2.5">
      <SelectField
        id="registration-snippet-format"
        label="Copy as"
        value={format}
        onValueChange={(value) => setFormat(value as RegistrationSnippetFormat)}
        options={REGISTRATION_SNIPPET_OPTIONS.map((option) => ({
          value: option.value,
          label: option.label,
        }))}
      />

      <div className="relative min-w-0">
        <pre className="max-h-48 overflow-x-auto overflow-y-auto rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-console)] p-3 pr-12 font-mono text-[0.8125rem] leading-5 text-[var(--ae-console-text)] whitespace-pre">
          <code>{snippet}</code>
        </pre>
        <ActionButton
          type="button"
          variant="ghost"
          size="icon"
          className="absolute top-2 right-2 h-7 w-7 text-[var(--ae-console-muted)] hover:bg-[var(--ae-bg-elevated)] hover:text-[var(--ae-console-text)]"
          onClick={() => void copy()}
          aria-label="Copy to clipboard"
        >
          {copied ? (
            <Check size={15} strokeWidth={1.5} className="text-[var(--ae-status-live)]" aria-hidden="true" />
          ) : (
            <Copy size={15} strokeWidth={1.5} aria-hidden="true" />
          )}
        </ActionButton>
      </div>
    </div>
  )
}
