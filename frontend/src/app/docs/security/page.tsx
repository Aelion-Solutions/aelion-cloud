import { Metadata } from 'next'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { AlertCircle, CheckCircle2, FileKey, Globe, Key, Lock, Server, Shield } from 'lucide-react'

export const metadata: Metadata = {
  title: 'Security - Aelion Cloud',
  description: 'Security practices and current limitations for Aelion Cloud',
}

export default function SecurityPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="flex items-center gap-3 mb-2">
          <Shield className="h-8 w-8 text-muted-foreground" />
          <h1 className="text-3xl font-bold text-foreground">Security</h1>
        </div>
        <p className="text-muted-foreground">
          Secure the panel, backend, database, daemon nodes, and Minecraft server hosts.
        </p>
      </div>

      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="text-foreground">Security model</CardTitle>
          <CardDescription className="text-muted-foreground">What the shipped product does today</CardDescription>
        </CardHeader>
        <CardContent>
          <div className="grid gap-4 md:grid-cols-2">
            {[
              { icon: Lock, title: 'JWT sessions', desc: 'Access JWTs expire quickly; refresh cookies last longer and stay httpOnly.' },
              { icon: Key, title: 'Password hashing', desc: 'User passwords and API keys are hashed, not stored as plaintext.' },
              { icon: Server, title: 'Node key auth', desc: 'Registered daemons use RSA key material for node authentication.' },
              { icon: FileKey, title: 'Master secret', desc: 'Encrypts node private keys. It is not used to decrypt API keys.' },
            ].map((item) => (
              <div key={item.title} className="p-4 rounded-lg bg-muted/50 border border-border">
                <div className="flex items-center gap-2 mb-2">
                  <item.icon className="h-4 w-4 text-emerald-600 dark:text-emerald-400" />
                  <span className="font-medium text-foreground">{item.title}</span>
                </div>
                <p className="text-sm text-muted-foreground">{item.desc}</p>
              </div>
            ))}
          </div>
        </CardContent>
      </Card>

      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-foreground">
            <Globe className="h-5 w-5 text-muted-foreground" />
            Network exposure
          </CardTitle>
          <CardDescription className="text-muted-foreground">Expose only what needs to be public</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <p className="text-muted-foreground">
            Use HTTPS in production and put the panel behind a reverse proxy.
            Daemons connect outbound to the panel; players connect to Minecraft ports on nodes.
          </p>
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <tbody>
                {[
                  ['80/443', 'Panel (UI + /api + /rpc)', 'Public web and daemon access'],
                  ['8080', 'Panel (dev)', 'Local development'],
                  ['3000', 'Next.js HMR', 'Development only'],
                  ['25565+', 'Minecraft servers', 'Public player traffic as needed'],
                ].map(([port, service, exposure]) => (
                  <tr key={port} className="border-b border-border/60">
                    <td className="py-2 px-4 font-mono text-amber-600 dark:text-amber-400">{port}</td>
                    <td className="py-2 px-4 text-muted-foreground">{service}</td>
                    <td className="py-2 px-4 text-muted-foreground">{exposure}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </CardContent>
      </Card>

      <Card className="bg-muted/60 border-border">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-amber-600 dark:text-amber-400">
            <Key className="h-5 w-5 text-amber-600 dark:text-amber-400" />
            Recovery key
          </CardTitle>
          <CardDescription className="text-muted-foreground">Shown once on first admin login</CardDescription>
        </CardHeader>
        <CardContent className="space-y-3 text-muted-foreground">
          <p>
            The recovery key is generated on the first admin login and displayed once. Store it somewhere
            separate from your database and server file backups.
          </p>
          <p>
            It is tied to recovery of the master secret, which encrypts node private keys in the database.
            API keys are hashed and cannot be recovered from the master secret.
          </p>
        </CardContent>
      </Card>

      <Alert className="bg-muted/60 border-border">
        <AlertCircle className="h-4 w-4 text-destructive" />
        <AlertTitle className="text-destructive">Migration limitation</AlertTitle>
        <AlertDescription className="text-muted-foreground">
          Aelion does not currently ship an unlock or migrate-with-recovery API. If a hardware identity change
          causes <code className="bg-muted text-foreground px-1 rounded">requiresMigration: true</code> while loading the master
          secret, backend startup fails until the deployment issue is resolved.
        </AlertDescription>
      </Alert>

      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-foreground">
            <Server className="h-5 w-5 text-muted-foreground" />
            Node security
          </CardTitle>
        </CardHeader>
        <CardContent>
          <ul className="space-y-3 text-muted-foreground">
            {[
              'Generate node registration tokens from the panel and treat them as short-lived secrets.',
              'Keep daemon hosts patched and restrict filesystem access to server data.',
              'Rotate or re-register nodes when a daemon host is compromised.',
              'Use Snapshots for server file recovery and PostgreSQL tools for database recovery.',
            ].map((item) => (
              <li key={item} className="flex items-start gap-2">
                <CheckCircle2 className="h-4 w-4 text-emerald-600 dark:text-emerald-400 mt-0.5" />
                <span>{item}</span>
              </li>
            ))}
          </ul>
        </CardContent>
      </Card>

      <Card className="bg-muted/60 border-border">
        <CardHeader>
          <CardTitle className="text-foreground">Production checklist</CardTitle>
        </CardHeader>
        <CardContent>
          <ul className="space-y-2 text-sm text-muted-foreground">
            <li>- HTTPS enabled with valid certificates.</li>
            <li>- PostgreSQL backups tested with restore commands.</li>
            <li>- Recovery key stored securely after first admin login.</li>
            <li>- Rate limiting enabled by production mode or <code className="bg-muted text-foreground px-1 rounded">RATE_LIMIT_ENABLED</code>.</li>
            <li>- Database, environment variables, and daemon data protected from untrusted users.</li>
          </ul>
        </CardContent>
      </Card>
    </div>
  )
}
