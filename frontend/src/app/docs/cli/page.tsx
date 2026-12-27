import {
  DocsAlert,
  DocsAlertDescription,
  DocsAlertTitle,
  DocsCard,
  DocsCardContent,
  DocsCardDescription,
  DocsCardHeader,
  DocsCardTitle,
  DocsCode,
  DocsTable,
  DocsTableBody,
  DocsTableCell,
  DocsTableHead,
  DocsTableHeader,
  DocsTableRow,
} from '@/components/docs'
import type { Metadata } from 'next'
import Link from 'next/link'
import {
  Download,
  KeyRound,
  RefreshCw,
  Terminal,
  Wrench,
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'Aelion Cloud CLI (aecli) - Aelion Cloud',
  description:
    'Install, authenticate, update, and script Aelion Cloud operations with aecli, including live fleet monitoring, template deployments, player controls, remote files, and shell completions.',
}

const INSTALL_SNIPPET = `# Linux & macOS (verifies Ed25519 signature + SHA256 before installing to ~/.local/bin)
curl -fsSL https://raw.githubusercontent.com/Aelion-Solutions/aelioncloud-cli/main/scripts/install.sh | sh

# Windows PowerShell (verifies signature + SHA256 and installs to %LOCALAPPDATA%\\Programs\\aecli)
irm https://raw.githubusercontent.com/Aelion-Solutions/aelioncloud-cli/main/scripts/install.ps1 | iex`

const AUTH_CONTEXT_SNIPPET = `# Register named panel profiles
aecli context add staging https://staging.example.com --use
aecli context add prod https://panel.example.com
aecli context list
aecli context use prod

# Authenticate with username/password (JWT) or a scoped API key
aecli login --username admin
aecli login --api-key <your-api-key>
aecli whoami

# Override the active profile for a single command
aecli --profile staging servers list

# Bridge local MCP stdio directly to the active profile's /mcp endpoint
aecli --profile prod mcp --proxy-remote`

const SELF_UPDATE_SNIPPET = `# Check for a newer release without modifying disk
aecli update --check

# Verify Ed25519 signature + SHA256 digest and update atomically
aecli update

# Non-interactive CI update or pinned version install
aecli update --yes
aecli update --version v0.1.59`

const OPERATOR_COMMANDS_SNIPPET = `# Live interactive fleet dashboard (add --once or --json for scripts)
aecli top --interval 1000
aecli top --group <group-id> --once

# Pack, upload, sync, and roll out a local template directory in one command
aecli deploy <group-id> --dir ./lobby-template --mode gradual --watch

# Server lifecycle, console streaming, and broadcasts
aecli servers list --status online
aecli servers restart <server-id> --drain --countdown 30 --message "Maintenance restart"
aecli servers broadcast <server-id> "Restarting in 60s" --type title --subtitle "Please wrap up"
aecli console attach <server-id> --read-only

# Live player inspection and moderation
aecli players list --group <group-id>
aecli players transfer <uuid-or-name> --group <lobby-group-id>
aecli players kick <uuid-or-name> --reason "Scheduled maintenance"

# Template diffing, file transfers, and diagnostics
aecli templates diff <template-id> --dir ./lobby-template
aecli files list --server <server-id> /plugins
aecli files upload --server <server-id> ./plugin.jar plugins
aecli doctor`

const COMPLETIONS_SNIPPET = `# Bash
aecli completions bash > ~/.local/share/bash-completion/completions/aecli

# Zsh
aecli completions zsh > "\${fpath[1]}/_aecli"

# Fish
aecli completions fish > ~/.config/fish/completions/aecli.fish

# PowerShell
aecli completions powershell | Out-String | Invoke-Expression`

const EXIT_CODES = [
  { code: '0', meaning: 'Success' },
  { code: '1', meaning: 'General, API, or runtime error' },
  { code: '2', meaning: 'Usage, validation, or configuration error' },
  { code: '3', meaning: 'Authentication or authorization error (HTTP 401 / 403)' },
  { code: '4', meaning: 'Resource not found (HTTP 404)' },
  { code: '5', meaning: 'Network, timeout, or unreachable host error' },
] as const

export default function CliDocsPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="mb-2 flex items-center gap-3">
          <Terminal
            strokeWidth={1.5}
            aria-hidden="true"
            className="h-8 w-8 text-[var(--ae-text-secondary)]"
          />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">
            Aelion Cloud CLI (<code className="font-mono text-2xl">aecli</code>)
          </h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Manage panels, servers, players, templates, files, and AI agent bridges from your terminal
          or CI pipelines with a single statically compiled Rust binary.
        </p>
      </div>

      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Download
              strokeWidth={1.5}
              aria-hidden="true"
              className="h-5 w-5 text-[var(--ae-status-live)]"
            />
            <DocsCardTitle>Installation</DocsCardTitle>
          </div>
          <DocsCardDescription>
            Signed installers and prebuilt binaries for Linux, macOS, and Windows
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p>
            Prebuilt archives for <code className="font-mono text-xs">linux-x64</code>,{' '}
            <code className="font-mono text-xs">linux-arm64</code>,{' '}
            <code className="font-mono text-xs">macos-arm64</code>,{' '}
            <code className="font-mono text-xs">macos-x64</code>, and{' '}
            <code className="font-mono text-xs">windows-x64</code> are published on GitHub Releases
            with <code className="font-mono text-xs">SHA256SUMS.txt</code> and Ed25519 signatures (
            <code className="font-mono text-xs">SHA256SUMS.txt.sig</code>).
          </p>
          <DocsCode lang="bash" code={INSTALL_SNIPPET} />
          <p className="text-xs text-[var(--ae-text-muted)]">
            Pin a version with <code className="font-mono">AECLI_VERSION=v0.1.59</code> or change
            the destination directory with <code className="font-mono">AECLI_INSTALL_DIR</code>.
          </p>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <KeyRound
              strokeWidth={1.5}
              aria-hidden="true"
              className="h-5 w-5 text-[var(--ae-text-secondary)]"
            />
            <DocsCardTitle>Authentication, profiles &amp; proxy-remote mode</DocsCardTitle>
          </div>
          <DocsCardDescription>
            Keep staging and production credentials isolated in your OS keyring
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <ul className="list-inside list-disc space-y-1.5">
            <li>
              <strong className="text-[var(--ae-text-primary)]">OS keyring storage:</strong> Tokens
              and API keys are stored per profile in macOS Keychain, Linux Secret Service (with an
              automatic <code className="font-mono text-xs">0600</code> file fallback in{' '}
              <code className="font-mono text-xs">~/.aelion/secure-store/</code> on headless hosts),
              or Windows DPAPI. <code className="font-mono text-xs">~/.aelion/config.json</code>{' '}
              stores host URLs and profile names only.
            </li>
            <li>
              <strong className="text-[var(--ae-text-primary)]">Stateless CI credentials:</strong>{' '}
              Set <code className="font-mono text-xs">AELION_HOST</code> and{' '}
              <code className="font-mono text-xs">AELION_API_KEY</code> (or{' '}
              <code className="font-mono text-xs">AELION_TOKEN</code>) to skip interactive login.
            </li>
            <li>
              <strong className="text-[var(--ae-text-primary)]">MCP proxy-remote mode:</strong> Run{' '}
              <code className="font-mono text-xs">aecli mcp --proxy-remote</code> to forward local
              stdio MCP traffic directly to the active profile&apos;s panel{' '}
              <code className="font-mono text-xs">/mcp</code> endpoint without tool schema drift. See
              the{' '}
              <Link
                href="/docs/mcp"
                className="text-[var(--ae-text-primary)] underline-offset-2 hover:underline"
              >
                MCP Integration guide
              </Link>
              .
            </li>
          </ul>
          <DocsCode lang="bash" code={AUTH_CONTEXT_SNIPPET} />
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <RefreshCw
              strokeWidth={1.5}
              aria-hidden="true"
              className="h-5 w-5 text-[var(--ae-text-secondary)]"
            />
            <DocsCardTitle>Ed25519-signed self-updates</DocsCardTitle>
          </div>
          <DocsCardDescription>
            Fail-closed cryptographic verification before replacing the binary
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p>
            By default, <code className="font-mono text-xs">aecli update</code> refuses to install
            an update unless <code className="font-mono text-xs">SHA256SUMS.txt.sig</code> verifies
            against the embedded Ed25519 release public key and the downloaded archive matches its
            SHA-256 digest. A forged or invalid signature is always rejected, even if{' '}
            <code className="font-mono text-xs">--allow-unsigned</code> is passed.
          </p>
          <DocsCode lang="bash" code={SELF_UPDATE_SNIPPET} />
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Wrench
              strokeWidth={1.5}
              aria-hidden="true"
              className="h-5 w-5 text-[var(--ae-text-secondary)]"
            />
            <DocsCardTitle>Key operator commands</DocsCardTitle>
          </div>
          <DocsCardDescription>
            Day-to-day workflows for monitoring, deployments, players, and diagnostics
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <DocsCode lang="bash" code={OPERATOR_COMMANDS_SNIPPET} />
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Terminal
              strokeWidth={1.5}
              aria-hidden="true"
              className="h-5 w-5 text-[var(--ae-text-secondary)]"
            />
            <DocsCardTitle>Scripting, exit codes &amp; shell completions</DocsCardTitle>
          </div>
          <DocsCardDescription>
            Predictable automation flags and tab completion for every major shell
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <ul className="list-inside list-disc space-y-1.5">
            <li>
              <code className="font-mono text-xs text-[var(--ae-text-primary)]">--json</code> emits
              machine-readable JSON on stdout and structured JSON error envelopes on stderr.
            </li>
            <li>
              <code className="font-mono text-xs text-[var(--ae-text-primary)]">--quiet</code> (
              <code className="font-mono text-xs">-q</code>) suppresses non-error output;{' '}
              <code className="font-mono text-xs text-[var(--ae-text-primary)]">--dry-run</code>{' '}
              previews mutations;{' '}
              <code className="font-mono text-xs text-[var(--ae-text-primary)]">--yes</code> (
              <code className="font-mono text-xs">-y</code>) skips interactive prompts.
            </li>
          </ul>

          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead>Exit code</DocsTableHead>
                <DocsTableHead>Meaning</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              {EXIT_CODES.map((row) => (
                <DocsTableRow key={row.code}>
                  <DocsTableCell className="font-mono text-xs text-[var(--ae-text-primary)]">
                    {row.code}
                  </DocsTableCell>
                  <DocsTableCell>{row.meaning}</DocsTableCell>
                </DocsTableRow>
              ))}
            </DocsTableBody>
          </DocsTable>

          <DocsCode lang="bash" code={COMPLETIONS_SNIPPET} />
        </DocsCardContent>
      </DocsCard>

      <DocsAlert tone="neutral">
        <Terminal strokeWidth={1.5} aria-hidden="true" />
        <DocsAlertTitle>Troubleshoot connectivity with aecli doctor</DocsAlertTitle>
        <DocsAlertDescription>
          Run <code className="font-mono text-xs">aecli doctor</code> to verify active profile host
          resolution, TLS reachability, stored credential validity, and API health in one check.
        </DocsAlertDescription>
      </DocsAlert>
    </div>
  )
}
