'use client'

import { useState } from 'react'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Textarea } from '@/components/ui/textarea'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
  DialogFooter,
} from '@/components/ui/dialog'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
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
    description: 'Something isn\'t working as expected',
    icon: Bug,
    color: 'text-destructive',
  },
  {
    id: 'feature',
    label: 'Feature Request',
    description: 'Suggest a new feature or improvement',
    icon: Lightbulb,
    color: 'text-warning',
  },
  {
    id: 'security',
    label: 'Security Issue',
    description: 'Report a security vulnerability',
    icon: AlertTriangle,
    color: 'text-orange-500',
  },
  {
    id: 'feedback',
    label: 'General Feedback',
    description: 'Share your thoughts and suggestions',
    icon: MessageSquare,
    color: 'text-primary',
  },
]

const positionClasses = {
  'bottom-right': 'fixed bottom-20 right-4',
  'bottom-left': 'fixed bottom-20 left-4',
  'top-right': 'fixed top-4 right-4',
  'top-left': 'fixed top-4 left-4',
}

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

  const selectedTypeData = reportTypes.find(t => t.id === selectedType)

  const dialogContent = (
    <DialogContent className="sm:max-w-md">
      <DialogHeader>
        <DialogTitle className="flex items-center gap-2">
          {step === 'form' && selectedTypeData ? (
            <>
              <selectedTypeData.icon className={cn('h-5 w-5', selectedTypeData.color)} />
              {selectedTypeData.label}
            </>
          ) : (
            <>
              <Bug className="h-5 w-5 text-primary" />
              Report an Issue
            </>
          )}
        </DialogTitle>
        <DialogDescription>
          {step === 'select' 
            ? 'Help us improve Aelion Cloud by reporting issues or suggesting features.'
            : 'Fill in the details below to open a pre-filled GitHub issue draft.'}
        </DialogDescription>
      </DialogHeader>
      
      {step === 'select' ? (
        <div className="grid gap-3 py-4">
          {reportTypes.map((type) => (
            <button
              key={type.id}
              onClick={() => handleTypeSelect(type.id)}
              className={cn(
                'flex items-start gap-3 p-3 rounded-lg border border-border',
                'bg-card hover:bg-accent/50 transition-colors text-left',
                'focus:outline-none focus:ring-2 focus:ring-ring focus:ring-offset-2'
              )}
            >
              <type.icon className={cn('h-5 w-5 mt-0.5', type.color)} />
              <div className="flex-1">
                <p className="font-medium text-card-foreground">{type.label}</p>
                <p className="text-sm text-muted-foreground">{type.description}</p>
              </div>
            </button>
          ))}
        </div>
      ) : (
        <div className="space-y-4 py-4">
          <div className="space-y-2">
            <Label htmlFor="title">Title <span className="text-destructive">*</span></Label>
            <Input
              id="title"
              placeholder="Brief summary of the issue"
              value={title}
              onChange={(e) => setTitle(e.target.value)}
            />
          </div>
          
          <div className="space-y-2">
            <Label htmlFor="description">Description <span className="text-destructive">*</span></Label>
            <Textarea
              id="description"
              placeholder="Detailed description of the issue, steps to reproduce, expected behavior..."
              rows={4}
              value={description}
              onChange={(e) => setDescription(e.target.value)}
            />
          </div>
          
          <div className="space-y-2">
            <Label htmlFor="priority">Priority</Label>
            <Select value={priority} onValueChange={setPriority}>
              <SelectTrigger>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="low">Low</SelectItem>
                <SelectItem value="medium">Medium</SelectItem>
                <SelectItem value="high">High</SelectItem>
                <SelectItem value="critical">Critical</SelectItem>
              </SelectContent>
            </Select>
          </div>
        </div>
      )}

      <DialogFooter className="flex-col sm:flex-row gap-2">
        {step === 'form' ? (
          <>
            <Button variant="outline" onClick={handleBack}>
              Back
            </Button>
            <Button onClick={handleSubmit}>
              <ExternalLink className="h-4 w-4 mr-2" />
              Open on GitHub
            </Button>
          </>
        ) : (
          <Button variant="ghost" size="sm" className="w-full sm:w-auto" onClick={handleClose}>
            Close
          </Button>
        )}
      </DialogFooter>
    </DialogContent>
  )

  // Floating button variant (fixed position)
  if (variant === 'floating') {
    return (
      <Dialog open={isOpen} onOpenChange={(open) => open ? setIsOpen(true) : handleClose()}>
        <DialogTrigger asChild>
          <button
            className={cn(
              positionClasses[position],
              'z-50 flex items-center gap-2 px-4 py-2 rounded-full',
              'bg-primary text-primary-foreground shadow-lg',
              'hover:bg-primary/90 transition-all hover:scale-105',
              'focus:outline-none focus:ring-2 focus:ring-ring focus:ring-offset-2',
              className
            )}
          >
            <Bug className="h-4 w-4" />
            <span className="text-sm font-medium">Report Bug</span>
          </button>
        </DialogTrigger>
        {dialogContent}
      </Dialog>
    )
  }

  // Minimal variant (just an icon button)
  if (variant === 'minimal') {
    return (
      <Dialog open={isOpen} onOpenChange={(open) => open ? setIsOpen(true) : handleClose()}>
        <DialogTrigger asChild>
          <Button
            variant="ghost"
            size="icon"
            className={cn('h-8 w-8', className)}
            title="Report a bug"
          >
            <Bug className="h-4 w-4" />
          </Button>
        </DialogTrigger>
        {dialogContent}
      </Dialog>
    )
  }

  // Default button variant
  return (
    <Dialog open={isOpen} onOpenChange={(open) => open ? setIsOpen(true) : handleClose()}>
      <DialogTrigger asChild>
        <Button variant="outline" className={cn('gap-2', className)}>
          <Bug className="h-4 w-4" />
          Report Issue
        </Button>
      </DialogTrigger>
      {dialogContent}
    </Dialog>
  )
}

export default BugReporter
