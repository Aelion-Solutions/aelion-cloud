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
import { Tag } from '@/ui'
import type { Metadata } from 'next'
import Link from 'next/link'
import {
  ArrowRightLeft,
  Gamepad2,
  Image as ImageIcon,
  Megaphone,
  Shield,
  Sparkles,
  Users,
} from 'lucide-react'

export const metadata: Metadata = {
  title: 'Live Players & Avatars - Aelion Cloud',
  description:
    'Monitor online Minecraft players across Aero-connected proxies and servers, transfer or kick players, send broadcasts, and understand the same-origin player head proxy.',
}

const AVATAR_ENDPOINTS_EXAMPLE = `# Default 32x32 PNG head (accepts dashed or undashed UUID)
curl -I "https://panel.example.com/api/players/069a79f4-44e9-4726-a5be-fca90e38aaf5/avatar"

# Request a specific clamped size: 8, 16, 24, 32, or 64
curl -I "https://panel.example.com/api/players/069a79f444e94726a5befca90e38aaf5/avatar?size=64"`

const PLAYER_ACTIONS_EXAMPLE = `# Transfer an online player to a specific server or server group
curl -X POST "https://panel.example.com/api/players/<uuid>/transfer" \\
  -H "X-API-Key: <your-api-key>" \\
  -H "Content-Type: application/json" \\
  -d '{"targetGroupId": "<lobby-group-id>"}'

# Kick an online player with a reason shown on disconnect
curl -X POST "https://panel.example.com/api/players/<uuid>/kick" \\
  -H "X-API-Key: <your-api-key>" \\
  -H "Content-Type: application/json" \\
  -d '{"reason": "Scheduled maintenance"}'

# Broadcast a title announcement (Aero first, console fallback if Aero is unavailable)
curl -X POST "https://panel.example.com/api/servers/<server-id>/broadcast" \\
  -H "X-API-Key: <your-api-key>" \\
  -H "Content-Type: application/json" \\
  -d '{"type": "title", "message": "Restarting in 60s", "subtitle": "Move to a safe spot"}'`

export default function PlayersDocsPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="mb-2 flex items-center gap-3">
          <Gamepad2
            strokeWidth={1.5}
            aria-hidden="true"
            className="h-8 w-8 text-[var(--ae-text-secondary)]"
          />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">
            Live Players &amp; Avatars
          </h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          View online players across your Minecraft network, transfer or kick players in real time,
          broadcast announcements, and serve crisp 2D player heads through the built-in avatar proxy.
        </p>
      </div>

      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Users
              strokeWidth={1.5}
              aria-hidden="true"
              className="h-5 w-5 text-[var(--ae-status-live)]"
            />
            <DocsCardTitle>Live player roster powered by AelionAero</DocsCardTitle>
          </div>
          <DocsCardDescription>
            Network-wide presence aggregated from connected proxies and game servers
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p>
            The <strong className="text-[var(--ae-text-primary)]">/players</strong> page polls{' '}
            <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">
              GET /api/players
            </code>{' '}
            every 5 seconds and merges live player data from every running Aero-capable proxy and
            backend server you have permission to view.
          </p>
          <ul className="list-inside list-disc space-y-1.5">
            <li>
              <strong className="text-[var(--ae-text-primary)]">Filter players:</strong> Narrow the
              roster by username or UUID using the search field.
            </li>
            <li>
              <strong className="text-[var(--ae-text-primary)]">All servers &amp; All groups:</strong>{' '}
              Filter to a single server or group while seeing active counts in each dropdown.
            </li>
            <li>
              <strong className="text-[var(--ae-text-primary)]">Average latency:</strong> The
              toolbar shows fleet average ping (for example{' '}
              <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">
                Avg. 34 ms
              </code>
              ) alongside per-player latency, connected duration, proxy badge, and one-click UUID copy.
            </li>
          </ul>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <ArrowRightLeft
              strokeWidth={1.5}
              aria-hidden="true"
              className="h-5 w-5 text-[var(--ae-text-secondary)]"
            />
            <DocsCardTitle>Player actions &amp; broadcasts</DocsCardTitle>
          </div>
          <DocsCardDescription>
            Move players between servers, disconnect them cleanly, or send server-wide notices
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <div className="grid gap-3 md:grid-cols-3">
            <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-3.5">
              <p className="mb-1 text-sm font-medium text-[var(--ae-text-primary)]">Transfer</p>
              <p className="text-xs leading-relaxed text-[var(--ae-text-secondary)]">
                Move a player to another server or server group through Aero without forcing a
                disconnect. Uses{' '}
                <code className="rounded bg-[var(--ae-bg-surface)] px-1 text-[var(--ae-text-primary)]">
                  POST /api/players/{'{uuid}'}/transfer
                </code>
                .
              </p>
            </div>
            <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-3.5">
              <p className="mb-1 text-sm font-medium text-[var(--ae-text-primary)]">Kick</p>
              <p className="text-xs leading-relaxed text-[var(--ae-text-secondary)]">
                Disconnect a player with an optional message displayed on their screen. Uses{' '}
                <code className="rounded bg-[var(--ae-bg-surface)] px-1 text-[var(--ae-text-primary)]">
                  POST /api/players/{'{uuid}'}/kick
                </code>
                .
              </p>
            </div>
            <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] p-3.5">
              <div className="mb-1 flex items-center gap-1.5">
                <Megaphone
                  strokeWidth={1.5}
                  aria-hidden="true"
                  className="h-3.5 w-3.5 text-[var(--ae-text-secondary)]"
                />
                <p className="text-sm font-medium text-[var(--ae-text-primary)]">Broadcast</p>
              </div>
              <p className="text-xs leading-relaxed text-[var(--ae-text-secondary)]">
                Send <code className="rounded bg-[var(--ae-bg-surface)] px-1">chat</code>,{' '}
                <code className="rounded bg-[var(--ae-bg-surface)] px-1">title</code>, or{' '}
                <code className="rounded bg-[var(--ae-bg-surface)] px-1">actionbar</code> messages
                from the console, API, or{' '}
                <Link
                  href="/docs/cli"
                  className="text-[var(--ae-text-primary)] underline-offset-2 hover:underline"
                >
                  aecli
                </Link>
                . Falls back to daemon console commands if Aero is unavailable.
              </p>
            </div>
          </div>

          <DocsCode lang="bash" code={PLAYER_ACTIONS_EXAMPLE} />
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <Shield
              strokeWidth={1.5}
              aria-hidden="true"
              className="h-5 w-5 text-[var(--ae-text-secondary)]"
            />
            <DocsCardTitle>Permissions &amp; audit trail</DocsCardTitle>
          </div>
          <DocsCardDescription>
            Both role permissions and per-server ACLs apply to every player endpoint
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead>Action</DocsTableHead>
                <DocsTableHead>RBAC permission</DocsTableHead>
                <DocsTableHead>Server ACL</DocsTableHead>
                <DocsTableHead>Audit event</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              <DocsTableRow>
                <DocsTableCell className="text-[var(--ae-text-primary)]">
                  View live player roster
                </DocsTableCell>
                <DocsTableCell className="font-mono text-xs">servers.read</DocsTableCell>
                <DocsTableCell>Viewer or higher</DocsTableCell>
                <DocsTableCell>None (read-only)</DocsTableCell>
              </DocsTableRow>
              <DocsTableRow>
                <DocsTableCell className="text-[var(--ae-text-primary)]">
                  Transfer player
                </DocsTableCell>
                <DocsTableCell className="font-mono text-xs">servers.execute</DocsTableCell>
                <DocsTableCell>Operator or higher</DocsTableCell>
                <DocsTableCell className="font-mono text-xs">player.transfer</DocsTableCell>
              </DocsTableRow>
              <DocsTableRow>
                <DocsTableCell className="text-[var(--ae-text-primary)]">
                  Kick player
                </DocsTableCell>
                <DocsTableCell className="font-mono text-xs">servers.execute</DocsTableCell>
                <DocsTableCell>Operator or higher</DocsTableCell>
                <DocsTableCell className="font-mono text-xs">player.kick</DocsTableCell>
              </DocsTableRow>
              <DocsTableRow>
                <DocsTableCell className="text-[var(--ae-text-primary)]">
                  Server broadcast
                </DocsTableCell>
                <DocsTableCell className="font-mono text-xs">servers.execute</DocsTableCell>
                <DocsTableCell>Operator or higher</DocsTableCell>
                <DocsTableCell className="font-mono text-xs">broadcast</DocsTableCell>
              </DocsTableRow>
            </DocsTableBody>
          </DocsTable>
          <p className="text-xs text-[var(--ae-text-muted)]">
            Users only see players connected to servers they can access. See{' '}
            <Link
              href="/docs/users"
              className="text-[var(--ae-text-primary)] underline-offset-2 hover:underline"
            >
              Users &amp; Permissions
            </Link>{' '}
            for role setup.
          </p>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <div className="flex items-center gap-2">
            <ImageIcon
              strokeWidth={1.5}
              aria-hidden="true"
              className="h-5 w-5 text-[var(--ae-text-secondary)]"
            />
            <DocsCardTitle>Same-origin player head proxy</DocsCardTitle>
          </div>
          <DocsCardDescription>
            Zero third-party avatar dependencies with built-in caching, SSRF guards, and offline fallbacks
          </DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent className="space-y-4">
          <p>
            Instead of loading player heads from external skin hosts in the browser, the panel serves
            pixel-crisp PNG avatars directly from{' '}
            <code className="rounded bg-[var(--ae-bg-elevated)] px-1 text-[var(--ae-text-primary)]">
              GET /api/players/{'{uuid}'}/avatar
            </code>
            . The route is mounted even when Aero is disabled so console and whitelist heads work on
            every server type.
          </p>

          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead>Behavior</DocsTableHead>
                <DocsTableHead>Implementation details</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              <DocsTableRow>
                <DocsTableCell className="text-[var(--ae-text-primary)]">
                  Face &amp; hat composite
                </DocsTableCell>
                <DocsTableCell>
                  Fetches the Mojang session profile and skin PNG, crops the 8×8 base face, overlays
                  the 8×8 hat layer when visible, and nearest-neighbor scales to{' '}
                  <code className="font-mono text-xs">8</code>,{' '}
                  <code className="font-mono text-xs">16</code>,{' '}
                  <code className="font-mono text-xs">24</code>,{' '}
                  <code className="font-mono text-xs">32</code> (default), or{' '}
                  <code className="font-mono text-xs">64</code> px.
                </DocsTableCell>
              </DocsTableRow>
              <DocsTableRow>
                <DocsTableCell className="text-[var(--ae-text-primary)]">
                  Bounded LRU cache
                </DocsTableCell>
                <DocsTableCell>
                  Stores up to 2,048 UUID entries in memory with a 6-hour positive TTL for Mojang
                  skins, a 10-minute negative TTL for fallbacks, singleflight request deduplication,
                  and strong SHA-256 <code className="font-mono text-xs">ETag</code> /{' '}
                  <code className="font-mono text-xs">304 Not Modified</code> support.
                </DocsTableCell>
              </DocsTableRow>
              <DocsTableRow>
                <DocsTableCell className="text-[var(--ae-text-primary)]">
                  Per-IP rate limiting
                </DocsTableCell>
                <DocsTableCell>
                  In-memory token bucket capped at 120 requests/minute per client IP (burst 60, up to
                  4,096 tracked clients) returning{' '}
                  <code className="font-mono text-xs">X-RateLimit-Limit</code>,{' '}
                  <code className="font-mono text-xs">X-RateLimit-Remaining</code>, and{' '}
                  <code className="font-mono text-xs">Retry-After</code> on HTTP 429.
                </DocsTableCell>
              </DocsTableRow>
              <DocsTableRow>
                <DocsTableCell className="text-[var(--ae-text-primary)]">
                  SSRF &amp; decode hardening
                </DocsTableCell>
                <DocsTableCell>
                  Strict hex UUID validation, safe outbound dialer, redirects disabled, 256 KiB
                  response cap, 128×128 PNG dimension check before decode, and strict allowlist
                  requiring <code className="font-mono text-xs">textures.minecraft.net/texture/&lt;hex&gt;</code>{' '}
                  over HTTPS.
                </DocsTableCell>
              </DocsTableRow>
              <DocsTableRow>
                <DocsTableCell className="text-[var(--ae-text-primary)]">
                  Steve / Alex fallback
                </DocsTableCell>
                <DocsTableCell>
                  When Mojang is unreachable or an offline-mode UUID has no skin, the proxy returns a
                  deterministic Steve or Alex head based on Mojang UUID parity and sets{' '}
                  <code className="font-mono text-xs">X-Avatar-Source: fallback</code>. The UI also
                  embeds an inline SVG fallback so images never break.
                </DocsTableCell>
              </DocsTableRow>
            </DocsTableBody>
          </DocsTable>

          <DocsCode lang="bash" code={AVATAR_ENDPOINTS_EXAMPLE} />

          <div className="space-y-2">
            <div className="flex items-center gap-2">
              <Sparkles
                strokeWidth={1.5}
                aria-hidden="true"
                className="h-4 w-4 text-[var(--ae-text-secondary)]"
              />
              <h3 className="text-sm font-medium text-[var(--ae-text-primary)]">
                Where player heads appear in the panel
              </h3>
            </div>
            <div className="flex flex-wrap gap-2">
              {[
                '/players roster & mobile cards',
                'Transfer & Kick modals',
                'Command palette (⌘K)',
                'Console online presence strip',
                'Inline console log mentions',
                'Whitelist, ops & ban tables',
              ].map((surface) => (
                <Tag key={surface} tone="neutral">
                  {surface}
                </Tag>
              ))}
            </div>
          </div>
        </DocsCardContent>
      </DocsCard>

      <DocsAlert tone="neutral">
        <Gamepad2 strokeWidth={1.5} aria-hidden="true" />
        <DocsAlertTitle>No players showing up</DocsAlertTitle>
        <DocsAlertDescription>
          Confirm that AelionAero is installed on your proxy or backend server and the server status
          is running. Vanilla servers without Aero still support console log player heads and
          console-fallback broadcasts, but cannot report a live network player roster.
        </DocsAlertDescription>
      </DocsAlert>
    </div>
  )
}
