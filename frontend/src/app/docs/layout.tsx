'use client'

import { useState, useEffect, useCallback } from 'react'
import Link from 'next/link'
import { usePathname, useRouter } from 'next/navigation'
import { Button } from '@/components/ui/button'
import { useAuthStore } from '@/stores/auth'
import { useConnectionStore } from '@/stores/connection'
import { api } from '@/lib/api'
import { CREDITS_INFO } from '@/lib/constants'
import { CopyrightFooter } from '@/components/copyright-footer'
import { 
  BookOpen, 
  Server,
  Shield,
  Settings,
  Globe,
  Users,
  Palette,
  Wrench,
  HelpCircle,
  Menu,
  X,
  Cpu,
  Package,
  Puzzle,
  Scale,
  FileText,
  ChevronLeft,
  HardDrive,
  Gauge,
  Network
} from 'lucide-react'
import { cn } from '@/lib/utils'
import { AppLoader } from '@/components/app-loader'

interface NavItem {
  title: string
  href: string
  icon: React.ElementType
  children?: { title: string; href: string }[]
}

const navigation: NavItem[] = [
  {
    title: 'Getting Started',
    href: '/docs',
    icon: BookOpen,
    children: [
      { title: 'Introduction', href: '/docs' },
      { title: 'Architecture', href: '/docs/architecture' },
      { title: 'Requirements', href: '/docs/requirements' },
      { title: 'Quick Start', href: '/docs/quick-start' },
    ]
  },
  {
    title: 'Setup Guide',
    href: '/docs/setup',
    icon: Settings,
    children: [
      { title: 'Overview', href: '/docs/setup' },
      { title: 'Panel not ready', href: '/docs/setup/backend-connection' },
      { title: 'Admin Account', href: '/docs/setup/admin-account' },
      { title: 'Branding', href: '/docs/setup/branding' },
      { title: 'Public Panel URL', href: '/docs/setup/urls' },
      { title: 'Security Settings', href: '/docs/setup/security' },
    ]
  },
  {
    title: 'Server Management',
    href: '/docs/servers',
    icon: Server,
    children: [
      { title: 'Overview', href: '/docs/servers' },
      { title: 'Creating Servers', href: '/docs/servers/creating' },
      { title: 'Server Console', href: '/docs/servers/console' },
      { title: 'File Manager', href: '/docs/servers/files' },
    ]
  },
  {
    title: 'Nodes',
    href: '/docs/nodes',
    icon: Globe,
    children: [
      { title: 'Overview', href: '/docs/nodes' },
      { title: 'Node Setup', href: '/docs/nodes/setup' },
      { title: 'Daemon Installation', href: '/docs/nodes/daemon' },
      { title: 'Remote Configuration', href: '/docs/nodes/remote-config' },
    ]
  },
  {
    title: 'Hypervisors (Planned)',
    href: '/docs/hypervisors',
    icon: Cpu,
    children: [
      { title: 'Overview (Planned)', href: '/docs/hypervisors' },
      { title: 'Planned Hypervisors', href: '/docs/hypervisors/supported' },
      { title: 'Proxmox VE', href: '/docs/hypervisors/proxmox' },
      { title: 'VMware ESXi', href: '/docs/hypervisors/vmware' },
      { title: 'KVM/QEMU', href: '/docs/hypervisors/kvm' },
      { title: 'Docker', href: '/docs/hypervisors/docker' },
    ]
  },
  {
    title: 'Users & Permissions',
    href: '/docs/users',
    icon: Users,
  },
  {
    title: 'Security',
    href: '/docs/security',
    icon: Shield,
  },
  {
    title: 'Customization',
    href: '/docs/customization',
    icon: Palette,
  },
  {
    title: 'Deployment',
    href: '/docs/deployment',
    icon: Package,
    children: [
      { title: 'Overview', href: '/docs/deployment' },
      { title: 'Docker', href: '/docs/deployment/docker' },
      { title: 'Exposing to Internet', href: '/docs/deployment/expose' },
      { title: 'Upgrading', href: '/docs/deployment/upgrading' },
    ],
  },
  {
    title: 'Minecraft Plugins',
    href: '/docs/plugins',
    icon: Puzzle,
  },
  {
    title: 'API Reference',
    href: '/docs/api',
    icon: FileText,
  },
  {
    title: 'Snapshots & Recovery',
    href: '/docs/backups',
    icon: HardDrive,
  },
  {
    title: 'Performance Tuning',
    href: '/docs/performance',
    icon: Gauge,
  },
  {
    title: 'Networking Guide',
    href: '/docs/networking',
    icon: Network,
  },
  {
    title: 'Auto-Scaling',
    href: '/docs/auto-scaling',
    icon: Scale,
  },
  {
    title: 'Troubleshooting',
    href: '/docs/troubleshooting',
    icon: Wrench,
  },
  {
    title: 'FAQ',
    href: '/docs/faq',
    icon: HelpCircle,
  },
  {
    title: 'Legal',
    href: '/docs/legal',
    icon: Scale,
    children: [
      { title: 'Overview', href: '/docs/legal' },
      { title: 'Terms of Service', href: '/docs/legal/terms' },
      { title: 'Privacy Policy', href: '/docs/legal/privacy' },
      { title: 'Licenses', href: '/docs/legal/licenses' },
    ]
  },
]

// Sidebar component - extracted to avoid re-creation during render
interface DocsSidebarProps {
  pathname: string | null
  isAuthenticated: boolean
  onLinkClick: () => void
}

function DocsSidebar({ pathname, isAuthenticated, onLinkClick }: DocsSidebarProps) {
  const isActive = (href: string) => {
    if (href === '/docs') return pathname === '/docs'
    return pathname?.startsWith(href)
  }

  return (
    <div className="flex h-full flex-col">
      <div className="docs-sidebar-header">
        <Link href="/docs" className="docs-sidebar-brand">
          <BookOpen aria-hidden />
          <span className="truncate">Documentation</span>
        </Link>
        <Link
          href={isAuthenticated ? '/dashboard' : '/login'}
          className="docs-sidebar-action"
        >
          <ChevronLeft className="h-3 w-3" aria-hidden />
          {isAuthenticated ? 'Dashboard' : 'Login'}
        </Link>
      </div>

      <div className="docs-sidebar-nav-scroll scrollbar-thin">
        <nav className="docs-sidebar-nav" aria-label="Documentation">
          {navigation.map((item) => (
            <div key={item.href} className="docs-nav-group">
              <Link
                href={item.href}
                data-active={isActive(item.href) && !item.children ? 'true' : undefined}
                className="docs-nav-item"
                onClick={onLinkClick}
              >
                <item.icon aria-hidden />
                <span className="min-w-0 truncate">{item.title}</span>
              </Link>
              {item.children && (
                <div className="docs-nav-children">
                  {item.children.map((child) => (
                    <Link
                      key={child.href}
                      href={child.href}
                      data-active={pathname === child.href ? 'true' : undefined}
                      className="docs-nav-child"
                      onClick={onLinkClick}
                    >
                      {child.title}
                    </Link>
                  ))}
                </div>
              )}
            </div>
          ))}
        </nav>
      </div>

      <div className="docs-sidebar-footer">
        <p>Author: {CREDITS_INFO.developer.name}</p>
        <CopyrightFooter variant="inline" showInfoButton className="text-slate-500 text-xs" />
      </div>
    </div>
  )
}

export default function DocsLayout({ children }: { children: React.ReactNode }) {
  const pathname = usePathname()
  const router = useRouter()
  const [sidebarOpen, setSidebarOpen] = useState(false)
  const [isLoading, setIsLoading] = useState(true)
  const [accessAllowed, setAccessAllowed] = useState(false)
  
  const isAuthenticated = useAuthStore((state) => state.isAuthenticated)
  const isHydrated = useAuthStore((state) => state.isHydrated)
  const connectionStatus = useConnectionStore((state) => state.status)
  
  const isOffline = connectionStatus !== 'connected' && connectionStatus !== 'connecting'

  // Check access permissions
  useEffect(() => {
    const checkAccess = async () => {
      // Wait for hydration
      if (!isHydrated) return
      
      // If offline, allow access (docs should be available when backend is down)
      if (isOffline) {
        setAccessAllowed(true)
        setIsLoading(false)
        return
      }
      
      // Check if setup is required
      try {
        const response = await api.get('/api/setup/status')
        if (response.data.data?.setupRequired) {
          setAccessAllowed(true)
          setIsLoading(false)
          return
        }
      } catch {
        // If setup endpoint fails, assume setup mode
        setAccessAllowed(true)
        setIsLoading(false)
        return
      }
      
      // Not in setup mode - check if user is authenticated
      if (isAuthenticated) {
        setAccessAllowed(true)
        setIsLoading(false)
        return
      }
      
      // Not authenticated and not in setup mode - redirect to login
      router.push('/login?redirect=' + encodeURIComponent(pathname || '/docs') + '&reason=unauthorized')
    }

    void checkAccess()
  }, [isHydrated, isOffline, isAuthenticated, pathname, router])

  // Callback for sidebar link clicks
  const handleSidebarLinkClick = useCallback(() => {
    setSidebarOpen(false)
  }, [])

  // Show loading state
  if (isLoading || !isHydrated) {
    return (
      <div className="min-h-screen bg-slate-900 flex items-center justify-center">
        <div className="flex flex-col items-center gap-4">
          <AppLoader size="lg" />
          <p className="text-sm text-slate-400">Loading documentation...</p>
        </div>
      </div>
    )
  }

  // Not allowed - will redirect
  if (!accessAllowed) {
    return null
  }

  return (
    <div className="docs-shell">
      <div className="docs-mobile-toggle">
        <Button
          variant="outline"
          size="icon"
          onClick={() => setSidebarOpen(!sidebarOpen)}
          className="border-slate-700 bg-slate-900"
          aria-label={sidebarOpen ? 'Close documentation menu' : 'Open documentation menu'}
        >
          {sidebarOpen ? <X className="h-5 w-5" /> : <Menu className="h-5 w-5" />}
        </Button>
      </div>

      {sidebarOpen && (
        <div
          className="fixed inset-0 z-40 bg-black/50 lg:hidden"
          onClick={() => setSidebarOpen(false)}
          aria-hidden
        />
      )}

      <aside
        className={cn(
          'docs-sidebar',
          sidebarOpen ? 'translate-x-0' : '-translate-x-full lg:translate-x-0',
        )}
      >
        <DocsSidebar
          pathname={pathname}
          isAuthenticated={isAuthenticated}
          onLinkClick={handleSidebarLinkClick}
        />
      </aside>

      <main className="docs-main">
        <div className="docs-article">
          {children}
        </div>
      </main>
    </div>
  )
}
