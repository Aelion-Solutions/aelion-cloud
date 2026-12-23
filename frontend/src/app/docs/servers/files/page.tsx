import { Metadata } from 'next'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { AlertCircle, Copy, FileText, FolderOpen, FolderPlus, Info, Move, Pencil, Trash2 } from 'lucide-react'

export const metadata: Metadata = {
  title: 'File Manager - Aelion Cloud',
  description: 'Manage Minecraft server files in Aelion Cloud',
}

export default function FileManagerPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="flex items-center gap-3 mb-2">
          <FolderOpen className="h-8 w-8 text-amber-400" />
          <h1 className="text-3xl font-bold text-white">File Manager</h1>
        </div>
        <p className="text-slate-400">
          Browse and edit Minecraft server files from the panel.
        </p>
      </div>

      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <CardTitle className="text-white">Supported operations</CardTitle>
          <CardDescription className="text-slate-400">Current daemon-backed file actions</CardDescription>
        </CardHeader>
        <CardContent>
          <div className="grid gap-4 md:grid-cols-2 lg:grid-cols-3">
            {[
              { icon: FolderOpen, title: 'List', desc: 'Browse directories and file metadata in a shared tree UI.' },
              { icon: FileText, title: 'Read / edit', desc: 'Open text files and save edits from the panel.' },
              { icon: Pencil, title: 'Rename', desc: 'Rename files and folders in place.' },
              { icon: FolderPlus, title: 'Create', desc: 'Create files and folders, including “here” on a folder.' },
              { icon: Move, title: 'Move / upload', desc: 'Move paths, upload files/folders, and drag-and-drop.' },
              { icon: Copy, title: 'Copy / ZIP', desc: 'Copy paths, download files, and download or import ZIP archives.' },
              { icon: Trash2, title: 'Delete', desc: 'Remove files or folders permanently.' },
            ].map((item) => (
              <div key={item.title} className="p-4 rounded-lg bg-slate-900/50 border border-slate-700">
                <div className="flex items-center gap-2 mb-2">
                  <item.icon className="h-4 w-4 text-slate-400" />
                  <span className="font-medium text-white">{item.title}</span>
                </div>
                <p className="text-sm text-slate-400">{item.desc}</p>
              </div>
            ))}
          </div>
        </CardContent>
      </Card>

      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <CardTitle className="text-white">Config tab vs Files</CardTitle>
          <CardDescription className="text-slate-400">When to use each surface</CardDescription>
        </CardHeader>
        <CardContent className="space-y-3 text-slate-400">
          <p>
            The server <strong className="text-white">Config</strong> tab provides form editors for the most common
            runtime files (<code className="bg-slate-900 px-1 rounded">server.properties</code>, ops, whitelist,
            banned players, and Velocity/BungeeCord primary config). Use the Files tab for everything else
            (plugins, worlds, secondary YAML, raw edits).
          </p>
          <p>
            Panel fields such as memory, port, and max players live under <strong className="text-white">Edit Server</strong>.
            JVM args and auto-start / restart-on-crash live under <strong className="text-white">Advanced</strong>.
          </p>
        </CardContent>
      </Card>

      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <CardTitle className="text-white">SFTP access</CardTitle>
          <CardDescription className="text-slate-400">External clients</CardDescription>
        </CardHeader>
        <CardContent className="space-y-3 text-slate-400">
          <p>
            Each daemon exposes <strong className="text-white">one SFTP port</strong> (default{' '}
            <code className="bg-slate-900 px-1 rounded">2222</code>, env{' '}
            <code className="bg-slate-900 px-1 rounded">AELION_SFTP_PORT</code>). Enable a password under{' '}
            <strong className="text-white">Account → SFTP</strong>. Connecting to a node lists your
            servers on that node as folders.
          </p>
          <p>
            Connection host prefers <code className="bg-slate-900 px-1 rounded">AELION_PUBLIC_IP</code> on
            the daemon when set; otherwise the node hostname is used. Viewer access is read-only;
            operator and above can write.
          </p>
          <p>
            Set <code className="bg-slate-900 px-1 rounded">AELION_SFTP_ENABLED=true</code> on the daemon
            and restart it so the listener starts. Connection details live under{' '}
            <strong className="text-white">Account → SFTP</strong>.
          </p>
        </CardContent>
      </Card>

      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <CardTitle className="text-white">Common Minecraft files</CardTitle>
          <CardDescription className="text-slate-400">Files you may edit directly</CardDescription>
        </CardHeader>
        <CardContent>
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <tbody>
                {[
                  ['server.properties', 'Main Minecraft server configuration.'],
                  ['eula.txt', 'Minecraft EULA acceptance.'],
                  ['ops.json', 'Server operators.'],
                  ['whitelist.json', 'Minecraft whitelist file.'],
                  ['banned-players.json', 'Minecraft banned players file.'],
                  ['plugins/', 'Paper/Spigot plugin JARs and plugin data.'],
                  ['mods/', 'Forge/Fabric mods when using modded software.'],
                  ['logs/latest.log', 'Current server log file.'],
                ].map(([file, desc]) => (
                  <tr key={file} className="border-b border-slate-700/50">
                    <td className="py-2 px-4 font-mono text-amber-400">{file}</td>
                    <td className="py-2 px-4 text-slate-400">{desc}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </CardContent>
      </Card>

      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <CardTitle className="text-white">Plugin workflow</CardTitle>
        </CardHeader>
        <CardContent>
          <ol className="list-decimal list-inside space-y-2 text-sm text-slate-400">
            <li>Use Paper or another plugin-capable server software.</li>
            <li>Create or open <code className="bg-slate-900 px-1 rounded">plugins/</code>.</li>
            <li>Write or upload plugin JAR files into that folder.</li>
            <li>Restart the server so Minecraft loads the plugins.</li>
          </ol>
        </CardContent>
      </Card>

      <Card className="bg-slate-800/60 border-slate-600">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-slate-400">
            <Info className="h-5 w-5 text-slate-300" />
            Archives and large trees
          </CardTitle>
        </CardHeader>
        <CardContent className="text-sm text-slate-400">
          Upload/import ZIP and download folders as ZIP are supported with size and entry limits.
          Prefer Snapshots for very large world trees rather than ZIP download.
        </CardContent>
      </Card>

      <Card className="bg-slate-800/60 border-slate-600">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-amber-400">
            <AlertCircle className="h-5 w-5 text-amber-400" />
            Caution
          </CardTitle>
        </CardHeader>
        <CardContent>
          <ul className="space-y-2 text-sm text-slate-400">
            <li>- Deleted files are not moved to a recycle bin.</li>
            <li>- Stop the server or create a Snapshot before risky file changes.</li>
            <li>- Invalid config syntax can prevent Minecraft startup.</li>
          </ul>
        </CardContent>
      </Card>
    </div>
  )
}
