'use client'

import { useState } from 'react'
import { 
  Dialog, 
  DialogContent, 
  DialogDescription, 
  DialogHeader, 
  DialogTitle,
  DialogFooter,
} from '@/components/ui/dialog'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Label } from '@/components/ui/label'
import { Shield, Copy, Eye, EyeOff, AlertTriangle, Check } from 'lucide-react'
import { toast } from 'sonner'

interface RecoveryKeyDialogProps {
  open: boolean
  recoveryKey: string
  onAcknowledge: () => void
}

export function RecoveryKeyDialog({ open, recoveryKey, onAcknowledge }: RecoveryKeyDialogProps) {
  const [showKey, setShowKey] = useState(false)
  const [copied, setCopied] = useState(false)
  const [acknowledged, setAcknowledged] = useState(false)

  const copyKey = async () => {
    await navigator.clipboard.writeText(recoveryKey)
    setCopied(true)
    toast.success('Recovery key copied to clipboard')
    setTimeout(() => setCopied(false), 3000)
  }

  const handleContinue = () => {
    if (acknowledged) {
      onAcknowledge()
    }
  }

  return (
    <Dialog open={open} onOpenChange={() => {}}>
      <DialogContent 
        className="sm:max-w-lg [&>button]:hidden z-100"
        onPointerDownOutside={(e) => e.preventDefault()}
        onEscapeKeyDown={(e) => e.preventDefault()}
      >
        <DialogHeader>
          <div className="mx-auto mb-4 flex h-14 w-14 items-center justify-center rounded-full bg-primary/20 ring-2 ring-primary/50">
            <Shield className="h-7 w-7 text-primary" />
          </div>
          <DialogTitle className="text-center text-xl">Save Your Recovery Key</DialogTitle>
          <DialogDescription className="text-center">
            This key is required to recover node authentication data if you migrate servers or need to restore from backup.
          </DialogDescription>
        </DialogHeader>

        <div className="space-y-3 py-4">
          {/* Warning */}
          <div className="flex items-start gap-3 p-3 rounded-lg bg-warning/10 border border-warning/30">
            <AlertTriangle className="h-5 w-5 text-warning shrink-0 mt-0.5" />
            <div className="text-sm">
              <p className="font-medium text-warning">This key will only be shown once!</p>
              <p className="text-warning/80 mt-1">
                Store it in a secure location. You will need it to recover your node authentication if your server hardware changes.
              </p>
            </div>
          </div>

          {/* Recovery Key Display */}
          <div className="space-y-2">
            <Label className="text-sm text-muted-foreground">Recovery Key</Label>
            <div className="flex items-center gap-2 rounded-lg border border-primary/30 bg-muted/40 p-3">
              <code className="flex-1 font-mono text-sm tracking-wider text-primary">
                {showKey ? recoveryKey : '••••-••••-••••-••••-••••-••••'}
              </code>
              <Button
                type="button"
                variant="ghost"
                size="icon"
                className="h-8 w-8 text-muted-foreground hover:text-foreground"
                onClick={() => setShowKey(!showKey)}
              >
                {showKey ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
              </Button>
              <Button
                type="button"
                variant="ghost"
                size="icon"
                className="h-8 w-8 text-muted-foreground hover:text-foreground"
                onClick={copyKey}
              >
                {copied ? (
                  <Check className="h-4 w-4 text-success" />
                ) : (
                  <Copy className="h-4 w-4" />
                )}
              </Button>
            </div>
          </div>

          {/* Usage Info */}
          <div className="space-y-1 text-xs text-muted-foreground">
            <p className="font-medium text-foreground/80">You will need this key to:</p>
            <ul className="ml-2 list-inside list-disc space-y-0.5">
              <li>Migrate to a new server</li>
              <li>Recover after hardware changes</li>
              <li>Reset node authentication data</li>
            </ul>
          </div>

          {/* Acknowledgment Checkbox */}
          <div className="flex items-start gap-3 pt-2">
            <Checkbox 
              id="acknowledge" 
              checked={acknowledged}
              onCheckedChange={(checked) => setAcknowledged(checked === true)}
              className="mt-1"
            />
            <Label 
              htmlFor="acknowledge" 
              className="cursor-pointer text-sm leading-relaxed text-foreground/90"
            >
              I have saved this recovery key in a secure location and understand it will not be shown again.
            </Label>
          </div>
        </div>

        <DialogFooter>
          <Button
            onClick={handleContinue}
            disabled={!acknowledged}
            className="w-full disabled:opacity-50"
          >
            Continue to Dashboard
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
