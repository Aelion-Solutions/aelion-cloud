'use client'

import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import type { Node } from '@aelion/shared'
import { api, getApiErrorMessage } from '@/lib/api'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import {
  Alert,
  AlertDescription,
  AlertTitle,
} from '@/components/ui/alert'
import { toast } from 'sonner'
import { 
  RotateCcw, 
  AlertTriangle,
  CheckCircle,
  Shield,
  Loader2,
} from 'lucide-react'
import { RegistrationTokenPicker } from '@/components/registration-token-picker'

interface NodeMigrationDialogProps {
  node: Pick<Node, 'id' | 'name' | 'hostname' | 'isRegistered'>
  open: boolean
  onOpenChange: (open: boolean) => void
}

interface MigrationResult {
  success: boolean
  token: string
  expiresAt: string
}

export function NodeMigrationDialog({ node, open, onOpenChange }: NodeMigrationDialogProps) {
  const queryClient = useQueryClient()
  const [confirmation, setConfirmation] = useState('')
  const [migrationResult, setMigrationResult] = useState<MigrationResult | null>(null)
  
  const expectedConfirmation = `migrate ${node.name}`

  const migrationMutation = useMutation({
    mutationFn: async () => {
      const response = await api.post(`/api/nodes/${node.id}/migrate`)
      return response.data.data as MigrationResult
    },
    onSuccess: (data) => {
      setMigrationResult(data)
      void queryClient.invalidateQueries({ queryKey: ['nodes'] })
      void queryClient.invalidateQueries({ queryKey: ['node', node.id] })
      toast.success('Migration initiated! Use the new token to register the daemon.')
    },
    onError: (error: unknown) => {
      toast.error(getApiErrorMessage(error, 'Failed to initiate migration'))
    },
  })

  const isConfirmationValid = confirmation.trim().toLowerCase() === expectedConfirmation.toLowerCase()

  const handleMigrate = () => {
    if (!isConfirmationValid) {
      toast.error('Please type the confirmation text exactly')
      return
    }
    migrationMutation.mutate()
  }

  const handleClose = () => {
    setConfirmation('')
    setMigrationResult(null)
    onOpenChange(false)
  }

  return (
    <Dialog open={open} onOpenChange={handleClose}>
      <DialogContent className="min-w-0 overflow-hidden sm:max-w-lg">
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2">
            <RotateCcw className="h-5 w-5" />
            Machine Migration
          </DialogTitle>
          <DialogDescription>
            Migrate the daemon to a new machine by revoking current registration.
          </DialogDescription>
        </DialogHeader>

        {!migrationResult ? (
          <>
            <Alert className="border-warning/30 bg-warning/10">
              <AlertTriangle className="h-4 w-4 text-warning" />
              <AlertTitle className="text-warning">Important</AlertTitle>
              <AlertDescription className="text-sm">
                Machine migration will invalidate the current daemon registration.
                The daemon on the old machine will no longer be able to connect.
                You will need to register the daemon again on the new machine.
              </AlertDescription>
            </Alert>

            <div className="space-y-3">
              <div className="space-y-2">
                <Label htmlFor="confirmation">Confirmation</Label>
                <p className="text-sm text-muted-foreground">
                  To confirm migration, type <code className="px-1.5 py-0.5 rounded bg-muted font-mono text-sm">{expectedConfirmation}</code>
                </p>
                <Input
                  id="confirmation"
                  placeholder={expectedConfirmation}
                  value={confirmation}
                  onChange={(e) => setConfirmation(e.target.value)}
                  className="font-mono"
                />
              </div>

              <div className="rounded-lg bg-muted/50 p-4">
                <h4 className="font-medium text-sm mb-2 flex items-center gap-2">
                  <Shield className="h-4 w-4" />
                  What happens during migration?
                </h4>
                <ul className="text-sm text-muted-foreground space-y-1">
                  <li>• Current node registration is revoked</li>
                  <li>• A new registration token is generated</li>
                  <li>• You&apos;ll receive CLI instructions for the new machine</li>
                  <li>• Existing server configurations are preserved</li>
                </ul>
              </div>
            </div>

            <DialogFooter>
              <Button variant="outline" onClick={handleClose}>
                Cancel
              </Button>
              <Button 
                onClick={handleMigrate}
                disabled={!isConfirmationValid || migrationMutation.isPending}
              >
                {migrationMutation.isPending ? (
                  <>
                    <Loader2 className="h-4 w-4 mr-2 animate-spin" />
                    Initiating...
                  </>
                ) : (
                  <>
                    <RotateCcw className="h-4 w-4 mr-2" />
                    Initiate Migration
                  </>
                )}
              </Button>
            </DialogFooter>
          </>
        ) : (
          <>
            <Alert className="border-success/30 bg-success/10">
              <CheckCircle className="h-4 w-4 text-success" />
              <AlertTitle className="text-success">Migration Initiated</AlertTitle>
              <AlertDescription className="text-sm">
                Use the registration token below to set up the daemon on the new machine.
              </AlertDescription>
            </Alert>

            <div className="min-w-0 space-y-3">
              <RegistrationTokenPicker token={migrationResult.token} />
              <p className="text-xs text-muted-foreground">
                Expires: {new Date(migrationResult.expiresAt).toLocaleString()}
              </p>
            </div>

            <DialogFooter>
              <Button onClick={handleClose}>
                Done
              </Button>
            </DialogFooter>
          </>
        )}
      </DialogContent>
    </Dialog>
  )
}
