'use client'

import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { PanelShell, PanelToolbar, PanelBody, PanelFooter, PanelEmpty } from '@/components/shell'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { PermissionChecklist, type PermissionCategory } from '@/components/permission-checklist'
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogTrigger,
} from '@/components/ui/alert-dialog'
import { AppLoader } from '@/components/app-loader'
import { Copy, Key, Trash2 } from 'lucide-react'

export interface ApiKey {
  id: string
  name: string
  keyPrefix: string
  permissions: string[]
  expiresAt: string | null
  lastUsedAt: string | null
  createdAt: string
}

interface ApiKeysTabProps {
  apiKeys: ApiKey[]
  apiKeysLoading: boolean
  permissionCategories: PermissionCategory[]
  permissionCategoriesLoading: boolean
  selectedPermissions: string[]
  setSelectedPermissions: (permissions: string[]) => void
  newKeyName: string
  setNewKeyName: (value: string) => void
  newKeyExpiry: string
  setNewKeyExpiry: (value: string) => void
  newlyCreatedKey: string | null
  setNewlyCreatedKey: (value: string | null) => void
  creatingKey: boolean
  onCreateApiKey: () => void
  onDeleteApiKey: (keyId: string) => void
  copyToClipboard: (text: string) => void
}

export function ApiKeysTab({
  apiKeys,
  apiKeysLoading,
  permissionCategories,
  permissionCategoriesLoading,
  selectedPermissions,
  setSelectedPermissions,
  newKeyName,
  setNewKeyName,
  newKeyExpiry,
  setNewKeyExpiry,
  newlyCreatedKey,
  setNewlyCreatedKey,
  creatingKey,
  onCreateApiKey,
  onDeleteApiKey,
  copyToClipboard,
}: ApiKeysTabProps) {
  return (
    <div className="space-y-4">
      <PanelShell>
        <PanelToolbar>
          <div>
            <p className="text-sm font-medium">Create API Key</p>
            <p className="text-xs text-muted-foreground">Generate a new API key for programmatic access</p>
          </div>
        </PanelToolbar>
        <PanelBody className="space-y-4">
          {newlyCreatedKey && (
            <div className="p-4 border rounded-lg bg-success/10 border-success/30">
              <p className="text-sm font-medium text-success mb-2">
                API Key Created! Copy it now - it won&apos;t be shown again.
              </p>
              <div className="flex items-center gap-2">
                <code className="flex-1 p-2 bg-white dark:bg-black rounded text-sm font-mono break-all">
                  {newlyCreatedKey}
                </code>
                <Button size="icon" variant="outline" onClick={() => copyToClipboard(newlyCreatedKey)}>
                  <Copy className="h-4 w-4" />
                </Button>
              </div>
              <Button 
                variant="ghost" 
                size="sm" 
                className="mt-2"
                onClick={() => setNewlyCreatedKey(null)}
              >
                Dismiss
              </Button>
            </div>
          )}

          <div className="grid gap-4 sm:grid-cols-2">
            <div className="space-y-2">
              <Label htmlFor="keyName">Key Name</Label>
              <Input
                id="keyName"
                value={newKeyName}
                onChange={(e) => setNewKeyName(e.target.value)}
                placeholder="My API Key"
              />
            </div>
            <div className="space-y-2">
              <Label htmlFor="keyExpiry">Expiration (optional)</Label>
              <Input
                id="keyExpiry"
                type="date"
                value={newKeyExpiry}
                onChange={(e) => setNewKeyExpiry(e.target.value)}
              />
            </div>
          </div>

          <div className="space-y-2">
            <Label>Permissions</Label>
            {permissionCategoriesLoading ? (
              <div className="rounded-lg border border-dashed p-4 text-sm text-muted-foreground">
                Loading available permissions...
              </div>
            ) : (
              <PermissionChecklist
                categories={permissionCategories}
                selectedPermissions={selectedPermissions}
                onChange={setSelectedPermissions}
                disabled={creatingKey}
              />
            )}
            <p className="text-xs text-muted-foreground">
              API keys only receive the permissions selected here.
            </p>
          </div>

        </PanelBody>
        <PanelFooter>
          <Button onClick={onCreateApiKey} disabled={creatingKey || permissionCategoriesLoading}>
            {creatingKey ? (
              <>
                <AppLoader size="sm" className="mr-2" />
                Creating...
              </>
            ) : (
              <>
                <Key className="mr-2 h-4 w-4" />
                Create API Key
              </>
            )}
          </Button>
        </PanelFooter>
      </PanelShell>

      <PanelShell>
        <PanelToolbar>
          <div>
            <p className="text-sm font-medium">Your API Keys</p>
            <p className="text-xs text-muted-foreground">Manage your existing API keys</p>
          </div>
        </PanelToolbar>
        <PanelBody>
          {apiKeysLoading ? (
            <div className="flex items-center justify-center py-8">
              <AppLoader size="md" />
            </div>
          ) : apiKeys.length === 0 ? (
            <PanelEmpty
              icon={Key}
              title="No API keys yet"
              description="Create one above to get started."
            />
          ) : (
            <div className="space-y-3">
              {apiKeys.map((key) => (
                <div key={key.id} className="flex items-center justify-between p-4 border rounded-lg">
                  <div className="flex items-center gap-4">
                    <div className="h-10 w-10 rounded-full bg-muted flex items-center justify-center">
                      <Key className="h-5 w-5 text-muted-foreground" />
                    </div>
                    <div>
                      <p className="font-medium">{key.name}</p>
                      <p className="text-sm text-muted-foreground font-mono">{key.keyPrefix}...</p>
                      <div className="mt-2 flex flex-wrap gap-1">
                        {key.permissions.length > 0 ? key.permissions.map((permission) => (
                          <Badge key={permission} variant="secondary" className="text-[10px]">
                            {permission}
                          </Badge>
                        )) : (
                          <Badge variant="outline">No permissions</Badge>
                        )}
                      </div>
                      <p className="text-xs text-muted-foreground">
                        Created {new Date(key.createdAt).toLocaleDateString()}
                        {key.expiresAt && ` • Expires ${new Date(key.expiresAt).toLocaleDateString()}`}
                      </p>
                    </div>
                  </div>
                  <AlertDialog>
                    <AlertDialogTrigger asChild>
                      <Button variant="ghost" size="icon" className="text-destructive hover:text-destructive">
                        <Trash2 className="h-4 w-4" />
                      </Button>
                    </AlertDialogTrigger>
                    <AlertDialogContent>
                      <AlertDialogHeader>
                        <AlertDialogTitle>Delete API Key</AlertDialogTitle>
                        <AlertDialogDescription>
                          Are you sure you want to delete &quot;{key.name}&quot;? Any applications using this key will stop working.
                        </AlertDialogDescription>
                      </AlertDialogHeader>
                      <AlertDialogFooter>
                        <AlertDialogCancel>Cancel</AlertDialogCancel>
                        <AlertDialogAction
                          onClick={() => onDeleteApiKey(key.id)}
                          className="bg-destructive text-destructive-foreground hover:bg-destructive/90"
                        >
                          Delete
                        </AlertDialogAction>
                      </AlertDialogFooter>
                    </AlertDialogContent>
                  </AlertDialog>
                </div>
              ))}
            </div>
          )}
        </PanelBody>
      </PanelShell>
    </div>
  )
}
