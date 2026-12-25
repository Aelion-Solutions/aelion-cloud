import { fireEvent, screen } from '@testing-library/react'
import { vi } from 'vitest'
import type { FileBrowserAdapter, FileBrowserEntry } from '@/components/file-browser/types'
import type { NodeApiResponse } from '@/types/api-responses'

let domMocksInstalled = false

export function installRadixDomMocks(): void {
  if (domMocksInstalled || typeof Element === 'undefined') return
  domMocksInstalled = true

  if (!Element.prototype.hasPointerCapture) {
    Element.prototype.hasPointerCapture = () => false
  }
  if (!Element.prototype.setPointerCapture) {
    Element.prototype.setPointerCapture = () => {}
  }
  if (!Element.prototype.releasePointerCapture) {
    Element.prototype.releasePointerCapture = () => {}
  }
  if (!Element.prototype.scrollIntoView) {
    Element.prototype.scrollIntoView = () => {}
  }
}

export function clickTab(label: string | RegExp): void {
  const tab = screen.getByRole('tab', { name: label })
  fireEvent.mouseDown(tab)
  fireEvent.click(tab)
}

export async function chooseSelectOption(
  trigger: HTMLElement,
  optionName: string | RegExp,
): Promise<void> {
  fireEvent.keyDown(trigger, { key: 'ArrowDown', code: 'ArrowDown' })
  const option = await screen.findByRole('option', { name: optionName })
  fireEvent.click(option)
}

export function makeFileAdapter(files: FileBrowserEntry[]): FileBrowserAdapter {
  return {
    list: vi.fn().mockResolvedValue({
      files,
      fileCount: files.filter((f) => !f.isDirectory).length,
      totalSize: files.reduce((sum, f) => sum + (f.isDirectory ? 0 : f.size), 0),
    }),
    readContent: vi.fn().mockResolvedValue({
      path: 'server.properties',
      content: 'motd=Hello',
      encoding: 'utf-8',
    }),
    writeContent: vi.fn().mockResolvedValue(undefined),
    mkdir: vi.fn().mockResolvedValue(undefined),
    move: vi.fn().mockResolvedValue(undefined),
    copy: vi.fn().mockResolvedValue(undefined),
    delete: vi.fn().mockResolvedValue(undefined),
    upload: vi.fn().mockResolvedValue({ uploadedCount: 1 }),
    download: vi.fn().mockResolvedValue(undefined),
    downloadZip: vi.fn().mockResolvedValue(undefined),
    extractZip: vi.fn().mockResolvedValue(undefined),
  }
}

export function makeDialogNode(overrides: Partial<NodeApiResponse> = {}): NodeApiResponse {
  return {
    id: 'node-1',
    name: 'Edge-01',
    hostname: 'node-01.example.com',
    location: 'EU-Central',
    status: null,
    liveStatus: 'online',
    resources: { cpu: 8, memory: 16384, disk: 500_000 },
    allocatedResources: { cpu: 2, memory: 4096, disk: 50_000 },
    tags: ['eu', 'ssd'],
    reservedPorts: [25565],
    portRangeStart: 25565,
    portRangeEnd: 25665,
    reservedRam: 1024,
    reservedDisk: 10240,
    reservedCores: 1,
    isRegistered: true,
    isConnected: true,
    createdAt: '2026-01-01T00:00:00.000Z',
    updatedAt: '2026-06-24T00:00:00.000Z',
    ...overrides,
  }
}
