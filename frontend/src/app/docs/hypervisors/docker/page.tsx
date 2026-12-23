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
          <Box className="h-8 w-8 text-amber-400" />
          <h1 className="text-3xl font-bold text-white">Docker</h1>
          <Badge className="bg-slate-700/50 text-amber-400 border-slate-600">No hypervisor plugin</Badge>
        </div>
        <p className="text-slate-400">
          Docker is documented for running Aelion services, not as a shipped hypervisor integration for game servers.
        </p>
      </div>

      <Alert className="bg-slate-800/60 border-slate-600">
        <AlertCircle className="h-4 w-4 text-amber-400" />
        <AlertTitle className="text-amber-400">Do not configure Docker as a hypervisor</AlertTitle>
        <AlertDescription className="text-slate-400">
          The shipped daemon does not use a Docker hypervisor plugin, Docker socket configuration,
          or container lifecycle API to create Minecraft servers.
        </AlertDescription>
      </Alert>

      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-white">
            <Package className="h-5 w-5 text-slate-400" />
            Docker deployment path
          </CardTitle>
          <CardDescription className="text-slate-400">Use the real deployment docs</CardDescription>
        </CardHeader>
        <CardContent className="space-y-3 text-slate-400">
          <p>
            Operators who want containers should follow the deployment documentation for running
            the panel, backend, and daemon images.
          </p>
          <ul className="list-disc list-inside space-y-2">
            <li>
              In-app guide: <Link href="/docs/deployment/docker" className="text-slate-400 hover:text-slate-200">Deployment - Docker</Link>
            </li>
            <li>
              Repository guide: <code className="bg-slate-900 px-1 rounded">docker/README.md</code>
            </li>
            <li>
              Local development dependencies: <code className="bg-slate-900 px-1 rounded">docker/docker-compose.local.yml</code>
            </li>
          </ul>
        </CardContent>
      </Card>

      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-white">
            <Server className="h-5 w-5 text-emerald-400" />
            Minecraft server management
          </CardTitle>
        </CardHeader>
        <CardContent className="space-y-3 text-slate-400">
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
