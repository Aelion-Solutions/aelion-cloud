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
import { Metadata } from 'next'
import Link from 'next/link'
import { Network, Shield } from 'lucide-react'

export const metadata: Metadata = {
  title: 'Your First Network - Aelion Cloud',
  description: 'Create a Velocity proxy, a lobby and a game server, and join them',
}

const SERVERS = [
  { name: 'proxy', software: 'Velocity (Proxy)', proxy: '-', role: '-', port: '25565' },
  { name: 'lobby', software: 'Paper', proxy: 'proxy', role: 'Lobby', port: 'automatic' },
  { name: 'survival', software: 'Paper', proxy: 'proxy', role: 'Backend', port: 'automatic' },
] as const

const NEXT_STEPS = [
  {
    href: '/docs/groups',
    title: 'Server Groups',
    text: 'let the panel start more lobbies or game servers when players arrive.',
  },
  {
    href: '/docs/plugins',
    title: 'Minecraft Plugins',
    text: 'add join signs, parties, a tab list and maintenance mode.',
  },
  {
    href: '/docs/backups',
    title: 'Snapshots',
    text: 'save your worlds on a schedule.',
  },
] as const

const linkClass = 'text-[var(--ae-accent)] underline-offset-2 hover:underline'
const strongClass = 'font-medium text-[var(--ae-text-primary)]'
const textClass = 'text-sm leading-relaxed text-[var(--ae-text-secondary)]'

export default function FirstNetworkPage() {
  return (
    <div className="space-y-8">
      <div>
        <div className="mb-2 flex items-center gap-3">
          <Network strokeWidth={1.5} className="h-8 w-8 text-[var(--ae-text-secondary)]" aria-hidden="true" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Your First Network</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Players join a proxy, land in the lobby and switch to a game server from there. You need a running panel (
          <Link href="/docs/quick-start" className={linkClass}>Quick Start</Link>) and one node that is online (
          <Link href="/docs/nodes/setup" className={linkClass}>Node Setup</Link>).
        </p>
      </div>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>What you will create</DocsCardTitle>
          <DocsCardDescription>Three servers, all on the same node. With the default memory they need about 5 GB of free RAM. On a smaller node, give the lobby and the game server 1 GB each.</DocsCardDescription>
        </DocsCardHeader>
        <DocsCardContent>
          <DocsTable>
            <DocsTableHeader>
              <DocsTableRow>
                <DocsTableHead>Name</DocsTableHead>
                <DocsTableHead>Software</DocsTableHead>
                <DocsTableHead>Proxy server</DocsTableHead>
                <DocsTableHead>Proxy role</DocsTableHead>
                <DocsTableHead>Port</DocsTableHead>
              </DocsTableRow>
            </DocsTableHeader>
            <DocsTableBody>
              {SERVERS.map((row) => (
                <DocsTableRow key={row.name}>
                  <DocsTableCell>{row.name}</DocsTableCell>
                  <DocsTableCell>{row.software}</DocsTableCell>
                  <DocsTableCell>{row.proxy}</DocsTableCell>
                  <DocsTableCell>{row.role}</DocsTableCell>
                  <DocsTableCell>{row.port}</DocsTableCell>
                </DocsTableRow>
              ))}
            </DocsTableBody>
          </DocsTable>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>1. Create the proxy</DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3">
          <p className={textClass}>
            Open <strong className={strongClass}>Servers</strong> and click{' '}
            <strong className={strongClass}>Create Server</strong>. Enter the name <code>proxy</code>, choose{' '}
            <strong className={strongClass}>Velocity (Proxy)</strong>, select your node, turn on{' '}
            <strong className={strongClass}>Set custom port</strong> and enter <code>25565</code>. That is the default
            Minecraft port, so players don&apos;t have to type it.
          </p>
          <p className={textClass}>
            Turn on <strong className={strongClass}>Auto-start on daemon boot</strong> for all three servers, so they
            come back after the machine restarts.
          </p>
          <p className={textClass}>Wait until the proxy shows Running before you go on.</p>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>2. Create the lobby and the game server</DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3">
          <p className={textClass}>
            Create two <strong className={strongClass}>Paper</strong> servers with the Minecraft version you want. For
            both, choose your proxy under <strong className={strongClass}>Register under proxy</strong>. Give the lobby
            the role <strong className={strongClass}>Lobby</strong> and the game server the role{' '}
            <strong className={strongClass}>Backend</strong>. Leave the port automatic.
          </p>
          <p className={textClass}>
            The panel sets up player forwarding between the proxy and these servers. You don&apos;t have to edit{' '}
            <code>velocity.toml</code> or copy a secret. Running a server means accepting the{' '}
            <a href="https://aka.ms/MinecraftEULA" className={linkClass} target="_blank" rel="noopener noreferrer">
              Minecraft EULA
            </a>
            , which the node confirms for you in <code>eula.txt</code>.
          </p>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>3. Open the port and join</DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent className="space-y-3">
          <p className={textClass}>
            Allow only the port of the proxy in the firewall of the node. Behind a router at home, also forward it to the
            node.
          </p>
          <DocsCode lang="bash" code={`sudo ufw allow 25565/tcp`} />
          <p className={textClass}>
            In Minecraft, add a server with the address of the node, not the address of the panel. You should land in the
            lobby. Type <code>/server survival</code> to switch.
          </p>
          <DocsAlert tone="warn">
            <Shield strokeWidth={1.5} aria-hidden="true" />
            <DocsAlertTitle>Keep the other ports closed</DocsAlertTitle>
            <DocsAlertDescription>
              Servers behind a proxy no longer check Minecraft accounts themselves, the proxy does. Docker opens its
              published ports past ufw, so on a Docker node block 25566 to 25575 in the firewall of your hosting provider.
              See <Link href="/docs/networking" className={linkClass}>Networking</Link>.
            </DocsAlertDescription>
          </DocsAlert>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>If something does not work</DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent>
          <ul className={`list-disc space-y-2 pl-5 ${textClass}`}>
            <li>
              <strong className={strongClass}>A server shows Fault:</strong> open it to see the reason. The node downloads
              Paper and Velocity itself, so it needs internet access.
            </li>
            <li>
              <strong className={strongClass}>It starts and stops again:</strong> read its console. Often the installed
              Java is too old for the Minecraft version, see{' '}
              <Link href="/docs/requirements" className={linkClass}>Requirements</Link>.
            </li>
            <li>
              <strong className={strongClass}>You reach the proxy but no lobby:</strong> check that the lobby is running
              and has the role Lobby in the Proxy tab of the proxy. The proxy connects to the Hostname / IP of the node, so
              that address must work from the node itself.
            </li>
            <li>
              <strong className={strongClass}>You can&apos;t connect at all:</strong> check the firewall and the port
              forwarding. With Docker, the port must be between 25565 and 25575.
            </li>
          </ul>
        </DocsCardContent>
      </DocsCard>

      <DocsCard>
        <DocsCardHeader>
          <DocsCardTitle>Next steps</DocsCardTitle>
        </DocsCardHeader>
        <DocsCardContent>
          <ul className={`list-disc space-y-2 pl-5 ${textClass}`}>
            {NEXT_STEPS.map((item) => (
              <li key={item.href}>
                <Link href={item.href} className={linkClass}>{item.title}</Link>: {item.text}
              </li>
            ))}
          </ul>
        </DocsCardContent>
      </DocsCard>
    </div>
  )
}
