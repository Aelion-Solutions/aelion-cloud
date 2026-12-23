import { Metadata } from 'next'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Badge } from '@/components/ui/badge'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { AlertCircle, KeyRound, Plus, Server, Shield, Users } from 'lucide-react'

export const metadata: Metadata = {
  title: 'Users & Permissions - Aelion Cloud',
  description: 'Manage users, roles, and server access in Aelion Cloud',
}

export default function UsersPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="flex items-center gap-3 mb-2">
          <Users className="h-8 w-8 text-slate-400" />
          <h1 className="text-3xl font-bold text-white">Users &amp; Permissions</h1>
        </div>
        <p className="text-slate-400">
          Manage panel users, roles, direct server access, and Server Group access inheritance.
        </p>
      </div>

      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <CardTitle className="text-white">Where users live</CardTitle>
          <CardDescription className="text-slate-400">Management page</CardDescription>
        </CardHeader>
        <CardContent className="space-y-3 text-slate-400">
          <p>
            User accounts are managed under <strong className="text-white">Management</strong> at
            <code className="bg-slate-900 px-1 rounded ml-1">/users</code>.
          </p>
          <p>
            Roles still control broad panel permissions. Server access is controlled separately through
            per-server and per-group ACL rows.
          </p>
        </CardContent>
      </Card>

      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-white">
            <Plus className="h-5 w-5 text-emerald-400" />
            Creating users
          </CardTitle>
        </CardHeader>
        <CardContent>
          <ol className="space-y-3 text-sm text-slate-400 list-decimal list-inside">
            <li>Open <strong className="text-white">Management</strong> and go to <strong className="text-white">Users</strong>.</li>
            <li>Create the user with username, email, password, and role.</li>
            <li>Grant server access from the server&apos;s Access tab or through Server Group membership.</li>
          </ol>
        </CardContent>
      </Card>

      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-white">
            <Server className="h-5 w-5 text-slate-400" />
            Direct server access
          </CardTitle>
          <CardDescription className="text-slate-400">ServerMember ACL rows</CardDescription>
        </CardHeader>
        <CardContent className="space-y-3 text-slate-400">
          <p>
            Use a server&apos;s <strong className="text-white">Access</strong> tab to grant direct access.
            The REST endpoint is <code className="bg-slate-900 px-1 rounded">/api/servers/:id/members</code>,
            backed by <code className="bg-slate-900 px-1 rounded">ServerMember</code>.
          </p>
          <div className="grid gap-4 md:grid-cols-3">
            {[
              ['viewer', 'Read access to view the server.'],
              ['operator', 'Operational access such as console control.'],
              ['owner', 'Highest server ACL level for ownership transfer and management.'],
            ].map(([level, desc]) => (
              <div key={level} className="p-4 rounded-lg bg-slate-900/50 border border-slate-700">
                <Badge className="mb-2 bg-slate-700/50 text-slate-400 border-slate-600">{level}</Badge>
                <p className="text-sm text-slate-400">{desc}</p>
              </div>
            ))}
          </div>
        </CardContent>
      </Card>

      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-white">
            <KeyRound className="h-5 w-5 text-slate-400" />
            Server Group access inheritance
          </CardTitle>
          <CardDescription className="text-slate-400">GroupMember rows on Server Groups</CardDescription>
        </CardHeader>
        <CardContent className="space-y-3 text-slate-400">
          <p>
            Aelion does not have a separate User Groups model. Group access means users are members of a
            <strong className="text-white"> Server Group</strong>. Those <code className="bg-slate-900 px-1 rounded">GroupMember</code>
            rows can grant inherited access to servers in that group.
          </p>
          <p>
            Group membership uses the same <code className="bg-slate-900 px-1 rounded">viewer</code>,
            <code className="bg-slate-900 px-1 rounded mx-1">operator</code>, and
            <code className="bg-slate-900 px-1 rounded ml-1">owner</code> levels.
          </p>
        </CardContent>
      </Card>

      <Alert className="bg-slate-800/60 border-slate-600">
        <AlertCircle className="h-4 w-4 text-amber-400" />
        <AlertTitle className="text-amber-400">No User Groups model</AlertTitle>
        <AlertDescription className="text-slate-400">
          Do not look for a global user-group assignment feature. Use roles for global permissions,
          ServerMember for direct server ACLs, and GroupMember for Server Group inheritance.
        </AlertDescription>
      </Alert>

      <Card className="bg-slate-800/60 border-slate-600">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-white">
            <Shield className="h-5 w-5 text-emerald-400" />
            Best practices
          </CardTitle>
        </CardHeader>
        <CardContent>
          <ul className="space-y-2 text-sm text-slate-400">
            <li>- Grant the lowest role and ACL level needed.</li>
            <li>- Prefer Server Group membership when many servers share the same access.</li>
            <li>- Remove ServerMember or GroupMember rows when access is no longer needed.</li>
            <li>- Keep admin accounts limited to trusted operators.</li>
          </ul>
        </CardContent>
      </Card>
    </div>
  )
}
