import {
  DocsAlert,
  DocsAlertDescription,
  DocsAlertTitle,
  DocsCard,
  DocsCardContent,
  DocsCardDescription,
  DocsCardHeader,
  DocsCardTitle,
  DocsTable,
  DocsTableBody,
  DocsTableCell,
  DocsTableHead,
  DocsTableHeader,
  DocsTableRow,
} from '@/components/docs'
import { Metadata } from 'next'
import Link from 'next/link'
import {
  AlertCircle,
  Copy,
  FileCode,
  FileText,
  FolderOpen,
  FolderPlus,
  HardDrive,
  KeyRound,
  Move,
  Pencil,
  Trash2,
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'File Manager - Aelion Cloud',
  description: 'Browse, edit, upload, and transfer Minecraft server files via the panel and SFTP',
}

const COMMON_FILES = [
  ['server.properties', 'Core Minecraft server settings (also editable in the Config tab).'],
  ['eula.txt', 'Minecraft EULA acceptance file.'],
  ['ops.json', 'Server operator list (also editable in the Config tab).'],
  ['whitelist.json', 'Allowed player list (also editable in the Config tab).'],
  ['banned-players.json', 'Banned player records (also editable in the Config tab).'],
  ['plugins/', 'Paper, Spigot, Velocity, or BungeeCord plugin JARs and config folders.'],
  ['mods/', 'Mod JARs when running modded server software.'],
  ['logs/latest.log', 'Current Minecraft session log output.'],
] as const

const TRANSFER_LIMITS = [
  ['File upload & ZIP import', '512 MiB per request (archives over 16 MiB stream in 512 KiB chunks).'],
  ['Text editor save', '16 MiB per file edit.'],
  ['ZIP extraction safety caps', 'Up to 10,000 files, 512 MiB total uncompressed size, 100:1 max compression ratio, 5-minute timeout. Symlinks are rejected.'],
  ['ZIP download', 'Up to 100 MiB compressed output or 10,000 files. Use Snapshots for large worlds.'],
] as const

export default function FileManagerPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="mb-2 flex items-center gap-3">
          <FolderOpen strokeWidth={1.5} aria-hidden="true" className="h-8 w-8 text-[var(--ae-text-secondary)]" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">File Manager</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Browse server directories, edit configs with inline validation and diff review, upload archives, or connect over SFTP.
        </p>
      </div>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>Supported operations</DocsCardTitle>
          <DocsCardDescription>Daemon-backed actions inside the server Files tab</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <div className="grid gap-4 md:grid-cols-2 lg:grid-cols-3">
            {[
              { icon: FolderOpen, title: 'Browse', desc: 'Navigate directories and inspect sizes and timestamps.' },
              { icon: FileText, title: 'Edit text', desc: 'Open config files in the built-in code editor drawer.' },
              { icon: Pencil, title: 'Rename', desc: 'Rename files and directories in place.' },
              { icon: FolderPlus, title: 'Create', desc: 'Create new files or folders directly inside any directory.' },
              { icon: Move, title: 'Move & upload', desc: 'Move paths or drag-and-drop files and folders from your computer.' },
              { icon: Copy, title: 'Copy & ZIP', desc: 'Duplicate files, download single files, or import and download ZIP archives.' },
              { icon: Trash2, title: 'Delete', desc: 'Permanently remove files or folders from the daemon.' },
            ].map((item) => (
              <div
                key={item.title}
                className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-4"
              >
                <div className="mb-1.5 flex items-center gap-2">
                  <item.icon
                    strokeWidth={1.5}
                    aria-hidden="true"
                    className="h-4 w-4 text-[var(--ae-text-secondary)]"
                  />
                  <span className="font-medium text-[var(--ae-text-primary)]">{item.title}</span>
                </div>
                <p className="text-sm text-[var(--ae-text-secondary)]">{item.desc}</p>
              </div>
            ))}
          </div>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2">
            <FileCode strokeWidth={1.5} aria-hidden="true" className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            Built-in Monaco code editor
          </DocsCardTitle>
          <DocsCardDescription>Offline syntax highlighting, validation, and diff review</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3">
          <p>
            Clicking a text file opens the slide-over editor drawer powered by a locally bundled Monaco
            editor (no external CDN requests required).
          </p>
          <ul className="list-disc space-y-1.5 pl-5">
            <li><strong className="font-medium text-[var(--ae-text-primary)]">Language modes:</strong> YAML, JSON, Properties, XML, TOML, INI/Config, Shell, Batch, Markdown, and Plain Text.</li>
            <li><strong className="font-medium text-[var(--ae-text-primary)]">Live validation:</strong> flags syntax errors and warnings inline before you save.</li>
            <li><strong className="font-medium text-[var(--ae-text-primary)]">Diff review:</strong> click <strong className="font-medium text-[var(--ae-text-primary)]">Review</strong> in the drawer footer to inspect line-by-line changes before saving, or press <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">Ctrl+S</code> / <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">Cmd+S</code> to save.</li>
            <li><strong className="font-medium text-[var(--ae-text-primary)]">Safe binary handling:</strong> binary files such as JARs or region files display a download action instead of raw text.</li>
            <li><strong className="font-medium text-[var(--ae-text-primary)]">Read-only enforcement:</strong> viewers and group-managed servers open files in read-only mode.</li>
          </ul>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2">
            <HardDrive strokeWidth={1.5} aria-hidden="true" className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            Upload and archive limits
          </DocsCardTitle>
          <DocsCardDescription>Built-in guardrails for browser transfers</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead className="w-52">Operation</DocsTableHead>
                <DocsTableHead>Limit</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              {TRANSFER_LIMITS.map(([op, limit]) => (
                <DocsTableRow key={op}>
                  <DocsTableCell className="font-medium text-[var(--ae-text-primary)]">{op}</DocsTableCell>
                  <DocsTableCell>{limit}</DocsTableCell>
                </DocsTableRow>
              ))}
            </DocsTableBody>
          </DocsTable>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle className="flex items-center gap-2">
            <KeyRound strokeWidth={1.5} aria-hidden="true" className="h-5 w-5 text-[var(--ae-text-secondary)]" />
            SFTP access
          </DocsCardTitle>
          <DocsCardDescription>Use FileZilla, WinSCP, or any standard SFTP client</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3">
          <p>
            Each daemon exposes a single SFTP port (default{' '}
            <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">2222</code>,
            configured via{' '}
            <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">AELION_SFTP_PORT</code>).
            Set{' '}
            <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">AELION_SFTP_ENABLED=true</code>{' '}
            on the daemon and restart it to start the SFTP listener.
          </p>
          <ul className="list-disc space-y-1.5 pl-5">
            <li>Generate, rotate, or revoke your SFTP password under <strong className="font-medium text-[var(--ae-text-primary)]">Account → SFTP</strong>. Passwords are shown once when created or rotated.</li>
            <li>Each connected node displays its host (prefers <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">AELION_PUBLIC_IP</code> when set), port, username, and SHA-256 host key fingerprint.</li>
            <li>Connecting to a node mounts every server you can access on that node as a top-level folder.</li>
            <li>Permissions match your server ACL: <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">viewer</code> is read-only; <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">operator</code> and <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">owner</code> have read/write access.</li>
          </ul>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>Config tab vs Files tab</DocsCardTitle>
          <DocsCardDescription>Pick the right editor for the job</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3">
          <p>
            Use the server <strong className="font-medium text-[var(--ae-text-primary)]">Config</strong> tab for
            structured form editing of{' '}
            <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">server.properties</code>,
            ops, whitelist, bans, and Velocity/BungeeCord configs. Use the{' '}
            <strong className="font-medium text-[var(--ae-text-primary)]">Files</strong> tab for plugin configs,
            worlds, and custom files.
          </p>
          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead className="w-48">Path</DocsTableHead>
                <DocsTableHead>Description</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              {COMMON_FILES.map(([file, desc]) => (
                <DocsTableRow key={file}>
                  <DocsTableCell className="font-mono text-[var(--ae-text-primary)]">{file}</DocsTableCell>
                  <DocsTableCell>{desc}</DocsTableCell>
                </DocsTableRow>
              ))}
            </DocsTableBody>
          </DocsTable>
        </DocsCardContent>
      </DocsCard>

      <DocsAlert tone="warn">
        <AlertCircle strokeWidth={1.5} aria-hidden="true" className="h-4 w-4" />
        <DocsAlertTitle>Before making risky edits</DocsAlertTitle>
        <DocsAlertDescription>
          <ul className="list-disc space-y-1 pl-5">
            <li>Folders load when you open them. The filter only covers folders you have opened.</li>
            <li>Deleted files are removed immediately and do not go to a recycle bin.</li>
            <li>
              Take a{' '}
              <Link
                href="/docs/backups"
                className="text-[var(--ae-text-primary)] underline underline-offset-2"
              >
                server snapshot
              </Link>{' '}
              or stop the server before modifying worlds or core configuration files.
            </li>
            <li>Invalid YAML, JSON, or TOML syntax can stop Minecraft or a plugin from booting.</li>
          </ul>
        </DocsAlertDescription>
      </DocsAlert>
    </div>
  )
}
