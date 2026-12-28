import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor } from '@testing-library/react'
import { CreateUserDialog } from '@/components/dialogs/create-user-dialog'
import { renderWithProviders } from '../utils/render'
import { getTestMocks } from '../vitest.mocks'

describe('CreateUserDialog', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    apiMocks.get.mockResolvedValue({
      data: {
        data: [
          { id: 'role-viewer', slug: 'viewer', name: 'Viewer', color: '#64748b', isDefault: true },
          { id: 'role-admin', slug: 'admin', name: 'Admin', color: '#ef4444', isDefault: false },
        ],
      },
    })
  })

  it('validates fields in real time, shows password strength, and submits valid user creation', async () => {
    apiMocks.post.mockResolvedValueOnce({ data: { success: true } })
    const onOpenChange = vi.fn()

    renderWithProviders(<CreateUserDialog open onOpenChange={onOpenChange} />)

    await waitFor(() => {
      expect(apiMocks.get).toHaveBeenCalledWith('/api/roles')
    })

    const usernameInput = screen.getByLabelText(/Username/i)
    const emailInput = screen.getByLabelText(/Email/i)
    const passwordInput = screen.getByLabelText(/^Password$/i)
    const confirmInput = screen.getByLabelText(/Confirm Password/i)

    // Invalid inputs trigger inline validation on blur
    fireEvent.change(usernameInput, { target: { value: 'a!' } })
    fireEvent.blur(usernameInput)
    expect(screen.getByText(/at least 3 characters/i)).toBeInTheDocument()

    fireEvent.change(usernameInput, { target: { value: 'bad name!' } })
    expect(screen.getByText(/must contain only letters, numbers, and underscores/i)).toBeInTheDocument()

    // Hyphens are rejected to match backend ValidateUsername (^[a-zA-Z0-9_]+$)
    fireEvent.change(usernameInput, { target: { value: 'qa-e2e-user' } })
    expect(screen.getByText(/must contain only letters, numbers, and underscores/i)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /Create User/i })).toBeDisabled()

    fireEvent.change(emailInput, { target: { value: 'invalid-email' } })
    fireEvent.blur(emailInput)
    expect(screen.getByText(/Invalid email address/i)).toBeInTheDocument()

    // Weak -> Medium -> Strong password feedback
    fireEvent.change(passwordInput, { target: { value: 'abc' } })
    fireEvent.blur(passwordInput)
    expect(screen.getByText(/Password strength: Weak/i)).toBeInTheDocument()
    expect(screen.getByText(/at least 8 characters/i)).toBeInTheDocument()

    fireEvent.change(passwordInput, { target: { value: 'Abcdefgh' } })
    expect(screen.getByText(/Password strength: Medium/i)).toBeInTheDocument()
    expect(screen.getByText(/at least one number/i)).toBeInTheDocument()

    fireEvent.change(passwordInput, { target: { value: 'StrongPass123!' } })
    expect(screen.getByText(/Password strength: Strong/i)).toBeInTheDocument()

    fireEvent.change(confirmInput, { target: { value: 'Different123!' } })
    fireEvent.blur(confirmInput)
    expect(screen.getByText(/Passwords do not match/i)).toBeInTheDocument()

    // Fill valid values and submit
    fireEvent.change(usernameInput, { target: { value: 'alice_01' } })
    fireEvent.change(emailInput, { target: { value: 'alice@example.com' } })
    fireEvent.change(screen.getByLabelText(/First Name/i), { target: { value: 'Alice' } })
    fireEvent.change(screen.getByLabelText(/Last Name/i), { target: { value: 'Smith' } })
    fireEvent.change(confirmInput, { target: { value: 'StrongPass123!' } })

    const submitBtn = screen.getByRole('button', { name: /Create User/i })
    expect(submitBtn).not.toBeDisabled()
    fireEvent.click(submitBtn)

    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith('/api/users', {
        username: 'alice_01',
        email: 'alice@example.com',
        firstName: 'Alice',
        lastName: 'Smith',
        password: 'StrongPass123!',
        roleId: 'role-viewer',
      })
    })
    expect(toastMocks.success).toHaveBeenCalledWith('User created successfully')
    expect(onOpenChange).toHaveBeenCalledWith(false)
  })

  it('toasts an error when user creation fails', async () => {
    apiMocks.post.mockRejectedValueOnce(new Error('duplicate'))
    renderWithProviders(<CreateUserDialog open onOpenChange={vi.fn()} />)

    fireEvent.change(screen.getByLabelText(/Username/i), { target: { value: 'bob_dev' } })
    fireEvent.change(screen.getByLabelText(/Email/i), { target: { value: 'bob@example.com' } })
    fireEvent.change(screen.getByLabelText(/^Password$/i), { target: { value: 'ValidPass1!' } })
    fireEvent.change(screen.getByLabelText(/Confirm Password/i), { target: { value: 'ValidPass1!' } })

    fireEvent.click(screen.getByRole('button', { name: /Create User/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to create user')
    })
  })
})
