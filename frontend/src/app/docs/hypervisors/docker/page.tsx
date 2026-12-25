import { Metadata } from 'next'
import Link from 'next/link'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Badge } from '@/components/ui/badge'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { AlertCircle, Box, Package, Server } from 'lucide-react'

export const metadata: Metadata = {
  title: 'Docker Hypervisor Status - Aelion Cloud',
  description: 'Docker deployment guidance and hypervisor status',
}

export default function DockerPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="flex items-center gap-3 mb-2">
          <Box className="h-8 w-8 text-amber-600 dark:text-amber-400" />
          <h1 className="text-3xl font-bold text-foreground">Docker</h1>
          <Badge className="bg-muted text-amber-600 dark:text-amber-400 border-border">No hypervisor plugin</Badge>
        </div>
        <p className="text-muted-foreground">
          Docker is documented for running Aelion services, not as a shipped hypervisor integration for game servers.
        </p>
      </div>

      <Alert className="bg-muted/60 border-border">
        <AlertCircle className="h-4 w-4 text-amber-600 dark:text-amber-400" />
        <AlertTitle className="text-amber-600 dark:text-amber-400">Do not configure Docker as a hypervisor</AlertTitle>
        <AlertDescription className="text-muted-foreground">
          The shipped daemon does not use a Docker hypervisor plugin, Docker socket configuration,
          or container lifecycle API to create Minecraft servers.
        </AlertDescription>
      </Alert>

      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-foreground">
            <Package className="h-5 w-5 text-muted-foreground" />
            Docker deployment path
          </CardTitle>
          <CardDescription className="text-muted-foreground">Use the real deployment docs</CardDescription>
        </CardHeader>
        <CardContent className="space-y-3 text-muted-foreground">
          <p>
            Operators who want containers should follow the deployment documentation for running
            the panel, backend, and daemon images.
          </p>
          <ul className="list-disc list-inside space-y-2">
            <li>
              In-app guide: <Link href="/docs/deployment/docker" className="text-muted-foreground hover:text-foreground">Deployment - Docker</Link>
            </li>
            <li>
              Repository guide: <code className="bg-muted text-foreground px-1 rounded">docker/README.md</code>
            </li>
            <li>
              Local development dependencies: <code className="bg-muted text-foreground px-1 rounded">docker/docker-compose.local.yml</code>
            </li>
          </ul>
        </CardContent>
      </Card>

      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-foreground">
            <Server className="h-5 w-5 text-emerald-600 dark:text-emerald-400" />
            Minecraft server management
          </CardTitle>
        </CardHeader>
        <CardContent className="space-y-3 text-muted-foreground">
          <p>
            Aelion creates and manages Minecraft server processes through the daemon node model.
            Templates can provide files, plugin folders, and entry point JARs, but they are not Docker images.
          </p>
          <p>
            A future add-on system may provide deeper infrastructure automation. Until then,
            keep Docker orchestration separate from server creation in the panel.
          </p>
        </CardContent>
      </Card>
    </div>
  )
}
