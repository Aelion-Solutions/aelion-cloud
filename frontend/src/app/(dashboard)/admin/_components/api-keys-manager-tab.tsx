'use client';

import { useEffect, useMemo, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { formatDistanceToNow } from 'date-fns';
import { AlertCircle, CheckCircle2, Eye, Key, Plus, Search, Trash2, Users, XCircle } from 'lucide-react';
import { toast } from 'sonner';
import { PermissionChecklist, type PermissionCategory } from '@/components/permission-checklist';
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { PanelShell, PanelToolbar, PanelBody, PanelEmpty, MetricStrip } from '@/components/shell';
import { Skeleton } from '@/components/ui/skeleton';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table';
import { api, getApiErrorMessage } from '@/lib/api';

interface ApiKeyRecord {
  id: string;
  name: string;
  keyPrefix: string;
  permissions: string[];
  userId: string;
  user?: {
    id?: string;
    username: string;
    email: string;
    role: string;
    roleId?: string | null;
  };
  createdAt: string;
  lastUsedAt: string | null;
  expiresAt: string | null;
  isActive: boolean;
}

interface CreatedAdminApiKey {
  id: string;
  key: string;
  name: string;
  permissions: string[];
}

interface ApiKeyStats {
  total: number;
  active: number;
  expired: number;
  neverUsed: number;
}

interface ApiKeysManagerTabProps {
  enabled?: boolean;
}

export function ApiKeysManagerTab({ enabled = true }: ApiKeysManagerTabProps) {
  const queryClient = useQueryClient();
  const [searchQuery, setSearchQuery] = useState('');
  const [selectedKey, setSelectedKey] = useState<ApiKeyRecord | null>(null);
  const [keyToDelete, setKeyToDelete] = useState<ApiKeyRecord | null>(null);
  const [createDialogOpen, setCreateDialogOpen] = useState(false);
  const [newKeyName, setNewKeyName] = useState('');
  const [newKeyExpiry, setNewKeyExpiry] = useState('');
  const [selectedPermissions, setSelectedPermissions] = useState<string[]>([]);
  const [newlyCreatedKey, setNewlyCreatedKey] = useState<CreatedAdminApiKey | null>(null);

  const { data: apiKeys = [], isLoading } = useQuery<ApiKeyRecord[]>({
    queryKey: ['admin', 'api-keys'],
    queryFn: async () => {
      const { data } = await api.get('/api/users/api-keys');
      return data.data;
    },
    refetchInterval: 10000,
    enabled,
  });

  const { data: permissionCategories = [], isLoading: permissionsLoading } = useQuery<PermissionCategory[]>({
    queryKey: ['api-key-permissions'],
    queryFn: async () => {
      const { data } = await api.get('/api/users/me/api-key-permissions');
      return data.data;
    },
    enabled,
  });

  const allGrantablePermissions = useMemo(
    () => permissionCategories.flatMap((category) => category.permissions.map((permission) => permission.key)),
    [permissionCategories]
  );

  useEffect(() => {
    if (!createDialogOpen || selectedPermissions.length > 0 || allGrantablePermissions.length === 0) {
      return;
    }

    setSelectedPermissions(allGrantablePermissions);
  }, [allGrantablePermissions, createDialogOpen, selectedPermissions.length]);

  const stats: ApiKeyStats = {
    total: apiKeys.length,
    active: apiKeys.filter((key) => key.isActive && (!key.expiresAt || new Date(key.expiresAt) > new Date())).length,
    expired: apiKeys.filter((key) => key.expiresAt && new Date(key.expiresAt) <= new Date()).length,
    neverUsed: apiKeys.filter((key) => !key.lastUsedAt).length,
  };

  const deleteMutation = useMutation({
    mutationFn: async (keyId: string) => {
      await api.delete(`/api/users/api-keys/${keyId}`);
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['admin', 'api-keys'] });
      setKeyToDelete(null);
      toast.success('API key deleted successfully');
    },
    onError: (error: unknown) => {
      toast.error(getApiErrorMessage(error, 'Failed to delete API key'));
    },
  });

  const createMutation = useMutation({
    mutationFn: async () => {
      const { data } = await api.post('/api/users/api-keys', {
        name: newKeyName,
        permissions: selectedPermissions,
        expiresAt: newKeyExpiry ? new Date(newKeyExpiry).toISOString() : null,
      });
      return data.data as CreatedAdminApiKey;
    },
    onSuccess: (data) => {
      void queryClient.invalidateQueries({ queryKey: ['admin', 'api-keys'] });
      setNewlyCreatedKey(data);
      setCreateDialogOpen(false);
      setNewKeyName('');
      setNewKeyExpiry('');
      setSelectedPermissions(allGrantablePermissions);
      toast.success('Admin API key created successfully');
    },
    onError: (error: unknown) => {
      toast.error(getApiErrorMessage(error, 'Failed to create admin API key'));
    },
  });

  const filteredKeys = apiKeys.filter((key) => {
    const query = searchQuery.toLowerCase();

    return (
      key.name.toLowerCase().includes(query) ||
      key.keyPrefix.toLowerCase().includes(query) ||
      key.user?.username.toLowerCase().includes(query) ||
      key.user?.email.toLowerCase().includes(query) ||
      key.permissions.some((permission) => permission.toLowerCase().includes(query))
    );
  });

  const getKeyStatus = (key: ApiKeyRecord) => {
    if (!key.isActive) return { label: 'Inactive', variant: 'secondary' as const, icon: XCircle };
    if (key.expiresAt && new Date(key.expiresAt) <= new Date()) {
      return { label: 'Expired', variant: 'destructive' as const, icon: AlertCircle };
    }
    if (!key.lastUsedAt) return { label: 'Never Used', variant: 'outline' as const, icon: AlertCircle };
    return { label: 'Active', variant: 'default' as const, icon: CheckCircle2 };
  };

  const copyCreatedKey = async () => {
    if (!newlyCreatedKey) return;
    await navigator.clipboard.writeText(newlyCreatedKey.key);
    toast.success('Copied to clipboard');
  };

  if (isLoading) {
    return (
      <div className="space-y-3">
        <div className="grid gap-2 sm:grid-cols-2 lg:grid-cols-4">
          {Array.from({ length: 4 }).map((_, i) => (
            <Skeleton key={i} className="h-16 w-full rounded-lg" />
          ))}
        </div>
        <PanelShell>
          <PanelToolbar>
            <div className="space-y-1">
              <Skeleton className="h-4 w-24" />
              <Skeleton className="h-3 w-64" />
            </div>
            <Skeleton className="h-8 w-40" />
          </PanelToolbar>
          <PanelBody className="space-y-2">
            {Array.from({ length: 5 }).map((_, i) => (
              <Skeleton key={i} className="h-10 w-full" />
            ))}
          </PanelBody>
        </PanelShell>
      </div>
    );
  }

  return (
    <div className="space-y-3">
      {newlyCreatedKey && (
        <PanelShell className="border-success/30 bg-success/10">
          <PanelToolbar>
            <div>
              <p className="text-sm font-medium">Admin API key created</p>
              <p className="text-xs text-muted-foreground">Copy this key now. It will not be shown again.</p>
            </div>
          </PanelToolbar>
          <PanelBody className="space-y-3">
            <code className="block rounded border bg-background p-3 text-xs break-all">{newlyCreatedKey.key}</code>
            <div className="flex flex-wrap gap-2">
              {newlyCreatedKey.permissions.length > 0 ? newlyCreatedKey.permissions.map((permission) => (
                <Badge key={permission} variant="secondary">{permission}</Badge>
              )) : (
                <Badge variant="outline">No permissions</Badge>
              )}
            </div>
            <div className="flex items-center gap-2">
              <Button variant="outline" size="sm" onClick={copyCreatedKey}>
                Copy key
              </Button>
              <Button variant="ghost" size="sm" onClick={() => setNewlyCreatedKey(null)}>
                Dismiss
              </Button>
            </div>
          </PanelBody>
        </PanelShell>
      )}

      <MetricStrip
        items={[
          { key: 'total', label: 'Total Keys', value: stats.total, icon: Key, tone: 'default' },
          { key: 'active', label: 'Active', value: stats.active, icon: CheckCircle2, tone: 'success' },
          { key: 'expired', label: 'Expired', value: stats.expired, icon: AlertCircle, tone: 'destructive' },
          { key: 'never-used', label: 'Never Used', value: stats.neverUsed, icon: AlertCircle, tone: 'warning' },
        ]}
      />

      <PanelShell>
        <PanelToolbar>
          <div>
            <p className="text-sm font-medium">API Keys</p>
            <p className="text-xs text-muted-foreground">
              Manage masked API key records across the system and issue admin-managed keys.
            </p>
          </div>
          <div className="flex items-center gap-2">
            <div className="relative flex-1 min-w-[200px]">
              <Search className="absolute left-2.5 top-2.5 h-4 w-4 text-muted-foreground" />
              <Input
                placeholder="Search by name, owner, prefix, or permission..."
                value={searchQuery}
                onChange={(event) => setSearchQuery(event.target.value)}
                className="pl-8 h-8"
              />
            </div>
            <Button size="sm" className="h-7 text-xs" onClick={() => setCreateDialogOpen(true)}>
              <Plus className="mr-1.5 h-3.5 w-3.5" />
              Create Admin Key
            </Button>
          </div>
        </PanelToolbar>
        <PanelBody className="p-0">
          {filteredKeys.length === 0 ? (
            <PanelEmpty
              title={searchQuery ? 'No API keys found matching your search.' : 'No API keys have been created yet.'}
              className="py-4"
            />
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead className="px-2.5">Name</TableHead>
                  <TableHead className="px-2.5">User</TableHead>
                  <TableHead className="px-2.5">Permissions</TableHead>
                  <TableHead className="px-2.5">Status</TableHead>
                  <TableHead className="px-2.5">Last Used</TableHead>
                  <TableHead className="px-2.5 hidden xl:table-cell">Expires</TableHead>
                  <TableHead className="px-2.5 hidden 2xl:table-cell">Created</TableHead>
                  <TableHead className="px-2.5 text-right whitespace-nowrap">Actions</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {filteredKeys.map((key) => {
                  const status = getKeyStatus(key);
                  const StatusIcon = status.icon;

                  return (
                    <TableRow key={key.id}>
                      <TableCell className="px-2.5">
                        <div className="font-medium leading-tight">{key.name}</div>
                        <code className="text-[11px] text-muted-foreground">{key.keyPrefix}...</code>
                      </TableCell>
                      <TableCell className="px-2.5">
                        <div className="flex items-center gap-1.5 min-w-0">
                          <Users className="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
                          <div className="min-w-0">
                            <div className="font-medium truncate max-w-[140px]">{key.user?.username || 'Unknown'}</div>
                            <div className="text-xs text-muted-foreground truncate max-w-[160px]">{key.user?.email}</div>
                          </div>
                        </div>
                      </TableCell>
                      <TableCell className="px-2.5">
                        <div className="flex flex-wrap gap-1 max-w-[170px]">
                          {key.permissions.length > 0 ? key.permissions.slice(0, 2).map((permission) => (
                            <Badge key={permission} variant="secondary" className="text-[10px]">
                              {permission}
                            </Badge>
                          )) : (
                            <Badge variant="outline">None</Badge>
                          )}
                          {key.permissions.length > 2 && <Badge variant="outline">+{key.permissions.length - 2}</Badge>}
                        </div>
                      </TableCell>
                      <TableCell className="px-2.5 whitespace-nowrap">
                        <Badge variant={status.variant} className="gap-1">
                          <StatusIcon className="h-3 w-3" />
                          {status.label}
                        </Badge>
                      </TableCell>
                      <TableCell className="px-2.5 whitespace-nowrap">
                        {key.lastUsedAt ? (
                          <span className="text-xs">{formatDistanceToNow(new Date(key.lastUsedAt), { addSuffix: true })}</span>
                        ) : (
                          <span className="text-xs text-muted-foreground">Never</span>
                        )}
                      </TableCell>
                      <TableCell className="px-2.5 hidden xl:table-cell whitespace-nowrap">
                        {key.expiresAt ? (
                          <span className="text-xs">{formatDistanceToNow(new Date(key.expiresAt), { addSuffix: true })}</span>
                        ) : (
                          <span className="text-xs text-muted-foreground">Never</span>
                        )}
                      </TableCell>
                      <TableCell className="px-2.5 hidden 2xl:table-cell whitespace-nowrap">
                        <span className="text-xs text-muted-foreground">{formatDistanceToNow(new Date(key.createdAt), { addSuffix: true })}</span>
                      </TableCell>
                      <TableCell className="px-2.5 text-right whitespace-nowrap">
                        <div className="flex items-center justify-end gap-1">
                          <Button
                            variant="ghost"
                            size="icon"
                            className="h-7 w-7"
                            aria-label="View API key details"
                            onClick={() => setSelectedKey(key)}
                          >
                            <Eye className="h-4 w-4" />
                          </Button>
                          <Button
                            variant="ghost"
                            size="icon"
                            className="h-7 w-7"
                            aria-label="Delete API key"
                            onClick={() => setKeyToDelete(key)}
                            disabled={deleteMutation.isPending}
                          >
                            <Trash2 className="h-4 w-4 text-destructive" />
                          </Button>
                        </div>
                      </TableCell>
                    </TableRow>
                  );
                })}
              </TableBody>
            </Table>
          )}
        </PanelBody>
      </PanelShell>

      <Dialog open={!!selectedKey} onOpenChange={() => setSelectedKey(null)}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>API Key Details</DialogTitle>
            <DialogDescription>Masked metadata for this API key.</DialogDescription>
          </DialogHeader>
          {selectedKey && (
            <div className="space-y-4">
              <div>
                <Label>Name</Label>
                <div className="mt-1 text-sm">{selectedKey.name}</div>
              </div>
              <div>
                <Label>User</Label>
                <div className="mt-1 text-sm">
                  {selectedKey.user?.username} ({selectedKey.user?.email})
                </div>
              </div>
              <div>
                <Label>Key Prefix</Label>
                <div className="mt-1">
                  <code className="block rounded bg-muted p-2 text-xs break-all">{selectedKey.keyPrefix}...</code>
                </div>
              </div>
              <div>
                <Label>Permissions</Label>
                <div className="mt-2 flex flex-wrap gap-2">
                  {selectedKey.permissions.length > 0 ? selectedKey.permissions.map((permission) => (
                    <Badge key={permission} variant="secondary">{permission}</Badge>
                  )) : (
                    <Badge variant="outline">No permissions</Badge>
                  )}
                </div>
              </div>
              <div className="grid grid-cols-2 gap-4">
                <div>
                  <Label>Status</Label>
                  <div className="mt-1">
                    <Badge variant={getKeyStatus(selectedKey).variant}>{getKeyStatus(selectedKey).label}</Badge>
                  </div>
                </div>
                <div>
                  <Label>Created</Label>
                  <div className="mt-1 text-sm">{new Date(selectedKey.createdAt).toLocaleString()}</div>
                </div>
              </div>
              <div className="grid grid-cols-2 gap-4">
                <div>
                  <Label>Last Used</Label>
                  <div className="mt-1 text-sm">
                    {selectedKey.lastUsedAt ? new Date(selectedKey.lastUsedAt).toLocaleString() : 'Never'}
                  </div>
                </div>
                <div>
                  <Label>Expires</Label>
                  <div className="mt-1 text-sm">
                    {selectedKey.expiresAt ? new Date(selectedKey.expiresAt).toLocaleString() : 'Never'}
                  </div>
                </div>
              </div>
            </div>
          )}
          <DialogFooter>
            <Button variant="outline" onClick={() => setSelectedKey(null)}>
              Close
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog open={createDialogOpen} onOpenChange={setCreateDialogOpen}>
        <DialogContent className="max-h-[85vh] overflow-y-auto sm:max-w-2xl">
          <DialogHeader>
            <DialogTitle>Create Admin API Key</DialogTitle>
            <DialogDescription>Issue a new API key with an explicit permission set.</DialogDescription>
          </DialogHeader>
          <div className="space-y-4">
            <div className="grid gap-4 sm:grid-cols-2">
              <div className="space-y-2">
                <Label htmlFor="admin-key-name">Key Name</Label>
                <Input
                  id="admin-key-name"
                  value={newKeyName}
                  onChange={(event) => setNewKeyName(event.target.value)}
                  placeholder="Admin automation"
                />
              </div>
              <div className="space-y-2">
                <Label htmlFor="admin-key-expiry">Expiration (optional)</Label>
                <Input
                  id="admin-key-expiry"
                  type="date"
                  value={newKeyExpiry}
                  onChange={(event) => setNewKeyExpiry(event.target.value)}
                />
              </div>
            </div>
            <div className="space-y-2">
              <Label>Permissions</Label>
              {permissionsLoading ? (
                <div className="rounded-lg border border-dashed p-4 text-sm text-muted-foreground">
                  Loading permission catalog...
                </div>
              ) : (
                <PermissionChecklist
                  categories={permissionCategories}
                  selectedPermissions={selectedPermissions}
                  onChange={setSelectedPermissions}
                  disabled={createMutation.isPending}
                />
              )}
            </div>
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setCreateDialogOpen(false)}>
              Cancel
            </Button>
            <Button
              onClick={() => createMutation.mutate()}
              disabled={!newKeyName.trim() || createMutation.isPending || permissionsLoading}
            >
              {createMutation.isPending ? 'Creating...' : 'Create key'}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <AlertDialog open={!!keyToDelete} onOpenChange={() => setKeyToDelete(null)}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Delete API Key</AlertDialogTitle>
            <AlertDialogDescription>
              Are you sure you want to delete the API key &quot;{keyToDelete?.name}&quot; belonging to {keyToDelete?.user?.username}?
              This action cannot be undone and will immediately revoke access for any applications using this key.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>Cancel</AlertDialogCancel>
            <AlertDialogAction
              onClick={() => keyToDelete && deleteMutation.mutate(keyToDelete.id)}
              disabled={deleteMutation.isPending}
              className="bg-destructive text-destructive-foreground hover:bg-destructive/90"
            >
              {deleteMutation.isPending ? 'Deleting...' : 'Delete'}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  );
}
