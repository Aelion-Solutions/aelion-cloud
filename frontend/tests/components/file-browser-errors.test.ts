import { describe, expect, it } from 'vitest'
import axios from 'axios'
import { getFileBrowserErrorMessage } from '@/components/file-browser/errors'

function axiosErrorWithCode(code: string, message = 'fallback-msg') {
  return new axios.AxiosError(
    'Request failed',
    'ERR_BAD_RESPONSE',
    undefined,
    undefined,
    {
      status: 500,
      statusText: 'Error',
      headers: {},
      config: {} as never,
      data: { success: false, error: { code, message } },
    },
  )
}

describe('getFileBrowserErrorMessage', () => {
  it('maps FILE_NODE_UNAVAILABLE', () => {
    expect(getFileBrowserErrorMessage(axiosErrorWithCode('FILE_NODE_UNAVAILABLE'), 'fail')).toContain(
      'Node is offline',
    )
  })

  it('maps GROUP_MANAGED_SERVER', () => {
    expect(getFileBrowserErrorMessage(axiosErrorWithCode('GROUP_MANAGED_SERVER'), 'fail')).toContain(
      'group-managed',
    )
  })

  it('falls back for unknown codes', () => {
    expect(getFileBrowserErrorMessage(axiosErrorWithCode('OTHER', 'Other problem'), 'fail')).toBeTruthy()
  })
})
