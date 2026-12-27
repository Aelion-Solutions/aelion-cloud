import { DocsCard, DocsCardContent, DocsCardDescription, DocsCardHeader, DocsCardTitle } from '@/components/docs'
import { Metadata } from 'next'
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
          <FolderOpen strokeWidth={1.5} className="h-8 w-8 text-[var(--ae-status-warn)]" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">File Manager</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Browse and edit Minecraft server files from the panel.
        </p>
      </div>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">Supported operations</DocsCardTitle>
          <DocsCardDescription className="text-[var(--ae-text-secondary)]">Current daemon-backed file actions</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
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
              <div key={item.title} className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)]">
                <div className="flex items-center gap-2 mb-2">
                  <item.icon className="h-4 w-4 text-[var(--ae-text-secondary)]" />
                  <span className="font-medium text-[var(--ae-text-primary)]">{item.title}</span>
                </div>
                <p className="text-sm text-[var(--ae-text-secondary)]">{item.desc}</p>
              </div>
            ))}
          </div>
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">Config tab vs Files</DocsCardTitle>
          <DocsCardDescription className="text-[var(--ae-text-secondary)]">When to use each surface</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3 text-[var(--ae-text-secondary)]">
          <p>
            The server <strong className="text-[var(--ae-text-primary)]">Config</strong> tab provides form editors for the most common
            runtime files (<code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">server.properties</code>, ops, whitelist,
            banned players, and Velocity/BungeeCord primary config). Use the Files tab for everything else
            (plugins, worlds, secondary YAML, raw edits).
          </p>
          <p>
            Panel fields such as memory, port, and max players live under <strong className="text-[var(--ae-text-primary)]">Edit Server</strong>.
            JVM args and auto-start / restart-on-crash live under <strong className="text-[var(--ae-text-primary)]">Advanced</strong>.
          </p>
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">SFTP access</DocsCardTitle>
          <DocsCardDescription className="text-[var(--ae-text-secondary)]">External clients</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3 text-[var(--ae-text-secondary)]">
          <p>
            Each daemon exposes <strong className="text-[var(--ae-text-primary)]">one SFTP port</strong> (default{' '}
            <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">2222</code>, env{' '}
            <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">AELION_SFTP_PORT</code>). Enable a password under{' '}
            <strong className="text-[var(--ae-text-primary)]">Account → SFTP</strong>. Connecting to a node lists your
            servers on that node as folders.
          </p>
          <p>
            Connection host prefers <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">AELION_PUBLIC_IP</code> on
            the daemon when set; otherwise the node hostname is used. Viewer access is read-only;
            operator and above can write.
          </p>
          <p>
            Set <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">AELION_SFTP_ENABLED=true</code> on the daemon
            and restart it so the listener starts. Connection details live under{' '}
            <strong className="text-[var(--ae-text-primary)]">Account → SFTP</strong>.
          </p>
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">Common Minecraft files</DocsCardTitle>
          <DocsCardDescription className="text-[var(--ae-text-secondary)]">Files you may edit directly</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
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
                  <tr key={file} className="border-b border-[var(--ae-border-subtle)]">
                    <td className="py-2 px-4 font-mono text-[var(--ae-status-warn)]">{file}</td>
                    <td className="py-2 px-4 text-[var(--ae-text-secondary)]">{desc}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardHeader>
          <DocsCardTitle className="text-[var(--ae-text-primary)]">Plugin workflow</DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent>
          <ol className="list-decimal list-inside space-y-2 text-sm text-[var(--ae-text-secondary)]">
            <li>Use Paper or another plugin-capable server software.</li>
            <li>Create or open <code className="bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] px-1 rounded">plugins/</code>.</li>
            <li>Write or upload plugin JAR files into that folder.</li>
            <li>Restart the server so Minecraft loads the plugins.</li>
          </ol>
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2 text-[var(--ae-text-secondary)]">
            <Info strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-text-primary)]" />
            Archives and large trees
          </DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent className="text-sm text-[var(--ae-text-secondary)]">
          Upload/import ZIP and download folders as ZIP are supported with size and entry limits.
          Prefer Snapshots for very large world trees rather than ZIP download.
        </DocsCardContent>
      </DocsCard>

      <DocsCard className="bg-[var(--ae-bg-elevated)] border-[var(--ae-border-subtle)]">
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2 text-[var(--ae-status-warn)]">
            <AlertCircle strokeWidth={1.5} className="h-5 w-5 text-[var(--ae-status-warn)]" />
            Caution
          </DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent>
          <ul className="space-y-2 text-sm text-[var(--ae-text-secondary)]">
            <li>- Deleted files are not moved to a recycle bin.</li>
            <li>- Stop the server or create a Snapshot before risky file changes.</li>
            <li>- Invalid config syntax can prevent Minecraft startup.</li>
          </ul>
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
