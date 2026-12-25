import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor } from '@testing-library/react'
import { OverviewTab } from '@/app/(dashboard)/admin/_components/overview-tab'
import { BrandingTab } from '@/app/(dashboard)/admin/_components/branding-tab'
import { MailTab } from '@/app/(dashboard)/admin/_components/mail-tab'
import { SecurityTab } from '@/app/(dashboard)/admin/_components/security-tab'
import { ServerDefaultsTab } from '@/app/(dashboard)/admin/_components/server-defaults-tab'
import { SettingsSaveBar } from '@/app/(dashboard)/admin/_components/settings-save-bar'
import {
  DEFAULT_BRANDING,
  DEFAULT_MAIL,
  DEFAULT_SECURITY,
  DEFAULT_SERVER_DEFAULTS,
} from '@/app/(dashboard)/admin/_components/types'
import SystemConfigurationPage from '@/app/(dashboard)/admin/page'
import { renderWithProviders } from '../utils/render'
import { seedAuthUser } from '../utils/auth'
import { testAdmin, testUser } from '../utils/fixtures'
import { getTestMocks } from '../vitest.mocks'
import {
  createFastQueryClient,
  makeDatabaseInfoData,
  makeSystemHealthData,
  renderWithSettings,
} from './helpers'

describe('Admin OverviewTab', () => {
  const { apiMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    localStorage.clear()
  })

  afterEach(() => {
    localStorage.clear()
  })

  it('renders healthy strip, host/network/resource/DB metrics, public IP warning, and dismiss actions', async () => {
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/health/detailed') {
        return {
          data: {
            data: makeSystemHealthData({
              networkInterfaces: [
                { name: 'eth0', address: '203.0.113.10', family: 'IPv4', internal: false },
                { name: 'lo', address: '::1', family: 'IPv6', internal: true },
              ],
            }),
          },
        }
      }
      if (url === '/api/settings/database/info') {
        return { data: { data: makeDatabaseInfoData() } }
      }
      return { data: { data: {} } }
    })

    const { unmount } = renderWithProviders(<OverviewTab enabled />, {
      queryClient: createFastQueryClient(),
    })

    expect(await screen.findByText('System healthy')).toBeInTheDocument()
    expect(screen.getByText('panel.example.com')).toBeInTheDocument()
    expect(screen.getByText('Linux (amd64)')).toBeInTheDocument()
    expect(screen.getByText('AMD EPYC 7763')).toBeInTheDocument()
    expect(screen.getByText('Security Notice')).toBeInTheDocument()
    expect(screen.getByText('Public IP Detected')).toBeInTheDocument()
    expect(screen.getByText('4ms')).toBeInTheDocument()

    // Dismiss temporarily
    fireEvent.click(screen.getByRole('button', { name: 'Dismiss' }))
    expect(screen.queryByText('Security Notice')).not.toBeInTheDocument()
    unmount()

    // Re-mount -> checkbox permanently dismisses to localStorage
    renderWithProviders(<OverviewTab enabled />, { queryClient: createFastQueryClient() })
    const checkbox = await screen.findByLabelText(/Don't show again/i)
    fireEvent.click(checkbox)
    expect(localStorage.getItem('aelion-security-notice-dismissed')).toBe('true')
    expect(screen.queryByText('Security Notice')).not.toBeInTheDocument()
  })

  it('renders unhealthy/degraded status issues and backend offline error notice', async () => {
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/health/detailed') {
        return {
          data: {
            data: makeSystemHealthData({
              status: 'unhealthy',
              networkInterfaces: [],
              database: { connected: false, responseTime: 0 },
              statusIssues: [
                { severity: 'critical', message: 'Database disconnected', detail: 'Check PG host' },
                { severity: 'warning', message: 'High latency', detail: 'Over 250ms' },
              ],
            }),
          },
        }
      }
      if (url === '/api/settings/database/info') {
        return { data: { data: makeDatabaseInfoData() } }
      }
      return { data: { data: {} } }
    })

    const { unmount } = renderWithProviders(<OverviewTab enabled />, {
      queryClient: createFastQueryClient(),
    })

    expect(await screen.findByText('System unhealthy')).toBeInTheDocument()
    expect(screen.getByText('Database disconnected')).toBeInTheDocument()
    expect(screen.getByText('High latency')).toBeInTheDocument()
    expect(screen.getByText('No network interfaces detected')).toBeInTheDocument()
    expect(screen.getByText('Disconnected')).toBeInTheDocument()
    unmount()

    // Backend offline (network error)
    apiMocks.get.mockRejectedValue(Object.assign(new Error('network'), { code: 'ERR_NETWORK' }))
    renderWithProviders(<OverviewTab enabled />, { queryClient: createFastQueryClient() })
    expect(await screen.findByText('Backend Unavailable')).toBeInTheDocument()
    expect(screen.getByText(/Cannot connect to the backend/i)).toBeInTheDocument()
  })
})

describe('Admin Settings Tabs (Branding, Mail, Security, ServerDefaults) & SaveBar', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url.endsWith('/branding')) return { data: { data: DEFAULT_BRANDING } }
      if (url.endsWith('/mail')) return { data: { data: { ...DEFAULT_MAIL, enabled: true } } }
      if (url.endsWith('/security')) return { data: { data: DEFAULT_SECURITY } }
      if (url.endsWith('/servers')) return { data: { data: DEFAULT_SERVER_DEFAULTS } }
      return { data: { data: {} } }
    })
    apiMocks.put.mockResolvedValue({ data: { success: true } })
    apiMocks.post.mockResolvedValue({ data: { success: true } })
  })

  it('edits BrandingTab fields and saves via SettingsSaveBar', async () => {
    renderWithSettings(
      <>
        <BrandingTab enabled />
        <SettingsSaveBar />
      </>,
    )

    const siteNameInput = await screen.findByLabelText('Site Name')
    fireEvent.change(siteNameInput, { target: { value: 'Orbit Panel' } })
    fireEvent.change(screen.getByLabelText('Site Description'), { target: { value: 'Custom Cloud' } })
    fireEvent.change(screen.getByLabelText('Logo URL'), { target: { value: 'https://example.com/logo.png' } })
    fireEvent.change(screen.getByLabelText('Favicon URL'), { target: { value: 'https://example.com/fav.ico' } })
    fireEvent.change(screen.getByPlaceholderText('#3b82f6'), { target: { value: '#112233' } })
    fireEvent.change(screen.getByLabelText('Primary Color'), { target: { value: '#112233' } })
    fireEvent.change(screen.getByLabelText('Accent Color'), { target: { value: '#223344' } })
    fireEvent.change(screen.getByPlaceholderText('#8b5cf6'), { target: { value: '#223344' } })
    fireEvent.change(screen.getByLabelText('Success Color'), { target: { value: '#22c55e' } })
    fireEvent.change(screen.getByPlaceholderText('#22c55e'), { target: { value: '#16a34a' } })
    fireEvent.change(screen.getByLabelText('Warning Color'), { target: { value: '#f59e0b' } })
    fireEvent.change(screen.getByPlaceholderText('#f59e0b'), { target: { value: '#d97706' } })
    fireEvent.change(screen.getByLabelText('Danger Color'), { target: { value: '#ef4444' } })
    fireEvent.change(screen.getByPlaceholderText('#ef4444'), { target: { value: '#dc2626' } })
    fireEvent.change(screen.getByPlaceholderText(/Custom CSS styles/i), { target: { value: 'body{}' } })

    expect(await screen.findByText(/Unsaved changes in:/i)).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Save changes/i }))
    await waitFor(() => {
      expect(apiMocks.put).toHaveBeenCalledWith(
        '/api/settings/category/branding',
        expect.objectContaining({
          settings: expect.objectContaining({ siteName: 'Orbit Panel', primaryColor: '#112233' }),
        }),
      )
      expect(toastMocks.success).toHaveBeenCalledWith('All settings saved successfully')
    })
  })

  it('edits MailTab fields, toggles switches, and sends a test email', async () => {
    renderWithSettings(
      <>
        <MailTab enabled />
        <SettingsSaveBar />
      </>,
    )

    const hostInput = await screen.findByLabelText('SMTP Host')
    fireEvent.change(hostInput, { target: { value: 'smtp.example.com' } })
    fireEvent.change(screen.getByLabelText('SMTP Port'), { target: { value: '465' } })
    fireEvent.change(screen.getByLabelText('SMTP Username'), { target: { value: 'mailer@example.com' } })
    fireEvent.change(screen.getByLabelText('SMTP Password'), { target: { value: 'secret-pass' } })
    fireEvent.change(screen.getByLabelText('From Address'), { target: { value: 'noreply@example.com' } })
    fireEvent.click(screen.getByRole('switch', { name: /Use TLS\/SSL/i }))

    fireEvent.change(screen.getByPlaceholderText('test@example.com'), {
      target: { value: 'recipient@example.com' },
    })
    fireEvent.click(screen.getByRole('button', { name: /Send/i }))
    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith('/api/settings/test-email', {
        email: 'recipient@example.com',
      })
      expect(toastMocks.success).toHaveBeenCalledWith('Test email sent successfully')
    })

    // Discard restores clean state
    fireEvent.click(screen.getByRole('button', { name: /Discard/i }))
    expect(screen.queryByText(/Unsaved changes in:/i)).not.toBeInTheDocument()
  })

  it('edits SecurityTab and ServerDefaultsTab inputs including starting resources reset', async () => {
    renderWithSettings(
      <>
        <SecurityTab enabled />
        <ServerDefaultsTab enabled />
        <SettingsSaveBar />
      </>,
    )

    fireEvent.change(await screen.findByLabelText(/Session Timeout/i), { target: { value: '30' } })
    fireEvent.change(screen.getByLabelText(/Refresh Token Validity/i), { target: { value: '14' } })
    fireEvent.change(screen.getByLabelText(/Max Login Attempts/i), { target: { value: '10' } })
    fireEvent.change(screen.getByLabelText(/Lockout Duration/i), { target: { value: '20' } })
    fireEvent.click(screen.getByRole('switch', { name: /Require Email Verification/i }))
    fireEvent.click(screen.getByRole('switch', { name: /Allow Public Registration/i }))
    fireEvent.click(screen.getByRole('switch', { name: /Require 2FA for All Users/i }))
    expect(
      screen.getByText(/Users without 2FA enabled will be required to set it up/i),
    ).toBeInTheDocument()

    fireEvent.change(screen.getByLabelText(/Default Memory/i), { target: { value: '4096' } })
    fireEvent.change(screen.getByLabelText(/Max Memory/i), { target: { value: '16384' } })
    fireEvent.change(screen.getByLabelText(/Default Disk Space/i), { target: { value: '20480' } })
    fireEvent.change(screen.getByLabelText(/Backup Retention/i), { target: { value: '14' } })
    fireEvent.change(screen.getByLabelText(/Default Java Path/i), { target: { value: '/usr/bin/java' } })
    fireEvent.change(screen.getByLabelText(/Default Minecraft Version/i), { target: { value: '1.21.4' } })
    fireEvent.change(screen.getByLabelText(/Default Server Software/i), { target: { value: 'purpur' } })

    const tableInputs = screen.getByRole('table').querySelectorAll('input[type="number"]')
    fireEvent.change(tableInputs[0]!, { target: { value: '3072' } })
    fireEvent.change(tableInputs[1]!, { target: { value: '8192' } })
    fireEvent.change(tableInputs[2]!, { target: { value: '4' } })

    fireEvent.click(screen.getByRole('button', { name: /Reset built-ins/i }))
    expect(screen.getByText(/Unsaved changes in:/i)).toBeInTheDocument()
  })
})

describe('Admin SystemConfigurationPage', () => {
  const { apiMocks, toastMocks, navigationMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    sessionStorage.clear()
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/health/detailed') return { data: { data: makeSystemHealthData() } }
      if (url === '/api/settings/database/info') return { data: { data: makeDatabaseInfoData() } }
      if (url.endsWith('/branding')) return { data: { data: DEFAULT_BRANDING } }
      if (url.endsWith('/mail')) return { data: { data: DEFAULT_MAIL } }
      if (url.endsWith('/security')) return { data: { data: DEFAULT_SECURITY } }
      if (url.endsWith('/servers')) return { data: { data: DEFAULT_SERVER_DEFAULTS } }
      if (url.endsWith('/nodes')) return { data: { data: { registrationTokenExpiry: 3600 } } }
      if (url === '/api/plugins/aelion') return { data: { data: { packages: [], aero: null } } }
      if (url === '/api/settings/category/aero') return { data: { data: {} } }
      if (url === '/api/nodes/connections/status') {
        return { data: { data: { connectedNodeIds: [], connections: [], totalConnected: 0 } } }
      }
      if (url === '/api/jobs/stats') {
        return { data: { data: { total: 0, pending: 0, processing: 0, completed: 0, failed: 0 } } }
      }
      if (url.startsWith('/api/logs/system/stats')) {
        return { data: { data: { totalLogs: 0, recentErrors: 0, recentWarnings: 0, byLevel: {}, bySource: {} } } }
      }
      if (url.startsWith('/api/logs/audit/stats')) {
        return { data: { data: { totalActions: 0, recentActions: 0, byAction: {}, byUser: [] } } }
      }
      if (url.startsWith('/api/logs/system') || url.startsWith('/api/logs/audit')) {
        return { data: { data: { logs: [], total: 0 } } }
      }
      if (url.startsWith('/api/client-health/stats')) {
        return {
          data: {
            success: true,
            data: {
              period: '24h',
              summary: {
                totalEvents: 0,
                errorEvents: 0,
                warningEvents: 0,
                uniqueClients: 0,
                serverErrors: 0,
                clientErrors: 0,
                errorRate: 0,
                serverErrorRate: 0,
              },
              statusCodeBreakdown: [],
              topErrorEndpoints: [],
              recentEvents: [],
              hourlyTrend: [],
            },
          },
        }
      }
      return { data: { data: [] } }
    })
  })

  it('redirects users without admin permissions and allows admins to switch tabs with sessionStorage persistence', async () => {
    seedAuthUser({ ...testUser, permissions: ['servers.read'] })
    const { unmount } = renderWithProviders(<SystemConfigurationPage />, {
      queryClient: createFastQueryClient(),
    })

    await waitFor(() => {
      expect(navigationMocks.push).toHaveBeenCalledWith('/dashboard')
      expect(toastMocks.error).toHaveBeenCalledWith(
        "You don't have permission to access administration settings.",
      )
    })
    unmount()

    // Admin with stored tab restores & navigates across tabs
    seedAuthUser(testAdmin)
    sessionStorage.setItem('settings-tab', 'security')
    renderWithProviders(<SystemConfigurationPage />, {
      queryClient: createFastQueryClient(),
    })

    expect(await screen.findByText('Administration')).toBeInTheDocument()
    expect(await screen.findByText('Session & Authentication')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Branding' }))
    expect(sessionStorage.getItem('settings-tab')).toBe('branding')
    expect(await screen.findByText('Site Identity')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Mail' }))
    expect(await screen.findByText('SMTP Settings')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Roles' }))
    expect(await screen.findByText('Select a role')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Servers' }))
    expect(await screen.findByText('Resource Defaults')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Plugins' }))
    expect(await screen.findByText('Aelion Plugins')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Nodes' }))
    expect(await screen.findByText('Node Authentication')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'API Keys' }))
    expect(await screen.findByText('Create Admin Key')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Jobs' }))
    expect(await screen.findByPlaceholderText('Search job type...')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Logs' }))
    expect(await screen.findByRole('tab', { name: /Audit Trail/i })).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Health' }))
    expect(await screen.findByText('Client Health')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Backup' }))
    expect(await screen.findByText('Create Full Backup')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Overview' }))
    expect(await screen.findByText('System healthy')).toBeInTheDocument()
  })
})
