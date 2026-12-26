'use client'

import { useState } from 'react'
import { cn } from '@/lib/utils'
import {
  ActionButton,
  Field,
  SelectField,
  TextAreaField,
  VantageModal,
} from '@/ui'
import { Bug, AlertTriangle, Lightbulb, MessageSquare, ExternalLink } from 'lucide-react'
import { EXTERNAL_ENDPOINTS, VERSION, VERSION_LABEL } from '@aelion/shared'
import { toast } from 'sonner'

export interface BugReporterProps {
  className?: string
  variant?: 'button' | 'floating' | 'minimal'
  position?: 'bottom-right' | 'bottom-left' | 'top-right' | 'top-left'
}

interface ReportType {
  id: string
  label: string
  description: string
  icon: typeof Bug
  color: string
}

const reportTypes: ReportType[] = [
  {
    id: 'bug',
    label: 'Bug Report',
    description: "Something isn't working as expected",
    icon: Bug,
    color: 'text-[var(--ae-status-fault)]',
  },
  {
    id: 'feature',
    label: 'Feature Request',
    description: 'Suggest a new feature or improvement',
    icon: Lightbulb,
    color: 'text-[var(--ae-status-warn)]',
  },
  {
    id: 'security',
    label: 'Security Issue',
    description: 'Report a security vulnerability',
    icon: AlertTriangle,
    color: 'text-[var(--ae-status-fault)]',
  },
  {
    id: 'feedback',
    label: 'General Feedback',
    description: 'Share your thoughts and suggestions',
    icon: MessageSquare,
    color: 'text-[var(--ae-accent)]',
  },
]

const positionClasses = {
  'bottom-right': 'fixed bottom-20 right-4',
  'bottom-left': 'fixed bottom-20 left-4',
  'top-right': 'fixed top-4 right-4',
  'top-left': 'fixed top-4 left-4',
}

const PRIORITY_OPTIONS = [
  { value: 'low', label: 'Low' },
  { value: 'medium', label: 'Medium' },
  { value: 'high', label: 'High' },
  { value: 'critical', label: 'Critical' },
] as const

const SECURITY_ADVISORY_URL =
  'https://github.com/Aelion-Solutions/aelion-cloud/security/advisories/new'

export function BugReporter({
  className,
  variant = 'button',
  position = 'bottom-right',
}: BugReporterProps) {
  const [isOpen, setIsOpen] = useState(false)
  const [step, setStep] = useState<'select' | 'form'>('select')
  const [selectedType, setSelectedType] = useState<string>('')
  const [title, setTitle] = useState('')
  const [description, setDescription] = useState('')
  const [priority, setPriority] = useState('medium')

  const handleClose = () => {
    setIsOpen(false)
    setTimeout(() => {
      setStep('select')
      setSelectedType('')
      setTitle('')
      setDescription('')
      setPriority('medium')
    }, 200)
  }

  const handleTypeSelect = (type: string) => {
    if (type === 'security') {
      window.open(SECURITY_ADVISORY_URL, '_blank', 'noopener,noreferrer')
      toast.info('Opened GitHub Private Vulnerability Reporting', {
        description: 'Please report security vulnerabilities privately rather than in public issues.',
      })
      handleClose()
      return
    }
    setSelectedType(type)
    setStep('form')
  }

  const handleBack = () => {
    setStep('select')
    setSelectedType('')
  }

  const handleSubmit = () => {
    if (!title.trim() || !description.trim()) {
      toast.error('Please fill in all required fields')
      return
    }

    const issueUrl = new URL(EXTERNAL_ENDPOINTS.bugReport)
    issueUrl.searchParams.set('title', title.trim())
    const labelMap: Record<string, string> = {
      bug: 'bug',
      feature: 'enhancement',
    }
    if (labelMap[selectedType]) {
      issueUrl.searchParams.set('labels', labelMap[selectedType])
    }
    const body = [
      description.trim(),
      '',
      '---',
      `- **Type:** ${selectedType}`,
      `- **Priority:** ${priority}`,
      `- **Version:** ${VERSION} (${VERSION_LABEL})`,
    ].join('\n')
    issueUrl.searchParams.set('body', body)

    window.open(issueUrl.toString(), '_blank', 'noopener,noreferrer')
    toast.success('Opened GitHub issue draft', {
      description: 'Review and submit your report on GitHub.',
    })
    handleClose()
  }

  const selectedTypeData = reportTypes.find((t) => t.id === selectedType)
  const ModalIcon = step === 'form' && selectedTypeData ? selectedTypeData.icon : Bug
  const modalIconColor =
    step === 'form' && selectedTypeData ? selectedTypeData.color : 'text-[var(--ae-accent)]'

  const trigger =
    variant === 'floating' ? (
      <ActionButton
        variant="primary"
        className={cn(positionClasses[position], 'z-50 shadow-lg', className)}
        leadingIcon={<Bug size={16} strokeWidth={1.5} />}
      >
        Report Bug
      </ActionButton>
    ) : variant === 'minimal' ? (
      <ActionButton
        variant="ghost"
        size="icon"
        className={cn('h-8 w-8', className)}
        title="Report a bug"
        aria-label="Report a bug"
      >
        <Bug size={16} strokeWidth={1.5} aria-hidden="true" />
      </ActionButton>
    ) : (
      <ActionButton
        variant="outline"
        className={className}
        leadingIcon={<Bug size={16} strokeWidth={1.5} />}
      >
        Report Issue
      </ActionButton>
    )

  return (
    <VantageModal
      open={isOpen}
      onOpenChange={(open) => (open ? setIsOpen(true) : handleClose())}
      trigger={trigger}
      size="sm"
      icon={<ModalIcon size={18} strokeWidth={1.5} className={modalIconColor} aria-hidden="true" />}
      title={step === 'form' && selectedTypeData ? selectedTypeData.label : 'Report an Issue'}
      description={
        step === 'select'
          ? 'Help improve Aelion Cloud by reporting issues or suggesting features'
          : 'Fill in the details below to open a pre-filled GitHub issue draft'
      }
      footer={
        step === 'form' ? (
          <>
            <ActionButton variant="outline" size="sm" onClick={handleBack}>
              Back
            </ActionButton>
            <ActionButton
              variant="primary"
              size="sm"
              leadingIcon={<ExternalLink size={14} strokeWidth={1.5} />}
              onClick={handleSubmit}
            >
              Open on GitHub
            </ActionButton>
          </>
        ) : (
          <ActionButton variant="ghost" size="sm" onClick={handleClose}>
            Close
          </ActionButton>
        )
      }
    >
      {step === 'select' ? (
        <div className="grid gap-2.5">
          {reportTypes.map((type) => (
            <button
              key={type.id}
              type="button"
              onClick={() => handleTypeSelect(type.id)}
              className={cn(
                'flex items-start gap-3 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] p-3 text-left',
                'transition-[background-color,border-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                'hover:border-[var(--ae-border-control)] hover:bg-[var(--ae-bg-hover)]',
              )}
            >
              <type.icon size={18} strokeWidth={1.5} className={cn('mt-0.5 shrink-0', type.color)} aria-hidden="true" />
              <div className="min-w-0 flex-1">
                <p className="text-[0.875rem] font-medium text-[var(--ae-text-primary)]">
                  {type.label}
                </p>
                <p className="text-[0.8125rem] text-[var(--ae-text-secondary)]">
                  {type.description}
                </p>
              </div>
            </button>
          ))}
        </div>
      ) : (
        <div className="space-y-4">
          <Field
            id="bug-report-title"
            label="Title"
            required
            placeholder="Brief summary of the issue"
            value={title}
            onChange={(event) => setTitle(event.target.value)}
          />

          <TextAreaField
            id="bug-report-description"
            label="Description"
            required
            placeholder="Steps to reproduce and expected behavior"
            rows={4}
            value={description}
            onChange={(event) => setDescription(event.target.value)}
          />

          <SelectField
            id="bug-report-priority"
            label="Priority"
            value={priority}
            onValueChange={setPriority}
            options={PRIORITY_OPTIONS}
          />
        </div>
      )}
    </VantageModal>
  )
}

export default BugReporter
