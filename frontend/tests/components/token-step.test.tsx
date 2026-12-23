import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor } from '@testing-library/react'
import { renderWithProviders } from '../utils/render'
import { getTestMocks } from '../vitest.mocks'
import { TokenStep } from '@/app/setup/_components/token-step'

describe('TokenStep', () => {
  const { apiMocks } = getTestMocks()
  const updateFormData = vi.fn()
  const onVerifyStatusChange = vi.fn()

  beforeEach(() => {
    vi.clearAllMocks()
    vi.useFakeTimers({ shouldAdvanceTime: true })
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  function renderStep(token = '') {
    return renderWithProviders(
      <TokenStep
        formData={{ setupToken: token }}
        updateFormData={updateFormData}
        onVerifyStatusChange={onVerifyStatusChange}
      />,
    )
  }

  it('stays idle when the token is empty', () => {
    renderStep('')
    expect(screen.queryByText('Checking…')).not.toBeInTheDocument()
    expect(apiMocks.get).not.toHaveBeenCalled()
    expect(onVerifyStatusChange).toHaveBeenCalledWith('idle')
  })

  it('shows accepted after a valid verify response', async () => {
    apiMocks.get.mockResolvedValue({
      data: { success: true, data: { valid: true } },
    })

    const { rerender } = renderStep('')
    fireEvent.change(screen.getByLabelText('Setup token'), {
      target: { value: 'good-token' },
    })
    expect(updateFormData).toHaveBeenCalledWith({ setupToken: 'good-token' })

    rerender(
      <TokenStep
        formData={{ setupToken: 'good-token' }}
        updateFormData={updateFormData}
        onVerifyStatusChange={onVerifyStatusChange}
      />,
    )

    await vi.advanceTimersByTimeAsync(400)

    await waitFor(() => {
      expect(apiMocks.get).toHaveBeenCalledWith(
        '/api/setup/verify-token',
        expect.objectContaining({
          headers: { 'X-Setup-Token': 'good-token' },
        }),
      )
    })

    expect(await screen.findByText('Token accepted')).toBeInTheDocument()
    expect(onVerifyStatusChange).toHaveBeenCalledWith('valid')
  })

  it('shows invalid feedback when valid is false', async () => {
    apiMocks.get.mockResolvedValue({
      data: { success: true, data: { valid: false } },
    })

    renderStep('bad-token')
    await vi.advanceTimersByTimeAsync(400)

    expect(await screen.findByText('Token does not match this panel')).toBeInTheDocument()
    expect(onVerifyStatusChange).toHaveBeenCalledWith('invalid')
  })

  it('shows muted error when the request fails', async () => {
    apiMocks.get.mockRejectedValue(new Error('network'))

    renderStep('any-token')
    await vi.advanceTimersByTimeAsync(400)

    expect(await screen.findByText('Could not verify; try again')).toBeInTheDocument()
    expect(onVerifyStatusChange).toHaveBeenCalledWith('error')
  })
})
