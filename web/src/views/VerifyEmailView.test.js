import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { shallowMount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import VerifyEmailView from './VerifyEmailView.vue'

// Mock axios
vi.mock('@/utils/axios', () => ({
  default: {
    get: vi.fn(),
    post: vi.fn(),
  }
}))

// Mock vue-router
const mockPush = vi.fn()
vi.mock('vue-router', async () => {
  const actual = await vi.importActual('vue-router')
  return {
    ...actual,
    useRouter: vi.fn(() => ({
      push: mockPush,
    }))
  }
})

import axios from '@/utils/axios'

describe('VerifyEmailView', () => {
  let wrapper

  const createWrapper = (linkToken = 'valid-token') => {
    const pinia = createPinia()
    setActivePinia(pinia)

    window.history.replaceState(null, '', `/verify-email${linkToken ? `#token=${linkToken}` : ''}`)

    wrapper = shallowMount(VerifyEmailView, {
      global: {
        plugins: [pinia],
        stubs: {
          'v-container': { template: '<div><slot /></div>' },
          'v-card': { template: '<div><slot /></div>' },
          'v-progress-circular': { template: '<div class="loading"></div>' },
          'v-icon': { template: '<i></i>' },
          'v-btn': { template: '<button><slot /></button>' },
          'v-text-field': { template: '<input />' }
        }
      }
    })

    return wrapper
  }

  beforeEach(() => {
    vi.clearAllMocks()
    mockPush.mockClear()
  })

  afterEach(() => {
    if (wrapper) {
      wrapper.unmount()
      wrapper = null
    }
  })

  // ==========================================================================
  // INITIALIZATION TESTS
  // ==========================================================================

  describe('Initialization', () => {
    it('shows loading state initially', () => {
      axios.post.mockReturnValue(new Promise(() => {})) // Never resolves
      createWrapper()

      const vm = wrapper.vm

      expect(vm.loading).toBe(true)
    })

    it('calls verify API with token on mount', async () => {
      axios.post.mockResolvedValueOnce({ status: 200 })
      createWrapper('test-token')
      await flushPromises()

      expect(axios.post).toHaveBeenCalledWith('/api/auth/verify-email', { token: 'test-token' })
      expect(window.location.href).not.toContain('test-token')
    })
  })

  // ==========================================================================
  // SUCCESS STATE TESTS
  // ==========================================================================

  describe('Success State', () => {
    it('shows success state when verification succeeds', async () => {
      axios.post.mockResolvedValueOnce({ status: 200 })
      createWrapper()
      await flushPromises()

      const vm = wrapper.vm

      expect(vm.success).toBe(true)
      expect(vm.loading).toBe(false)
      expect(vm.error).toBe(false)
    })

    it('displays success message', async () => {
      axios.post.mockResolvedValueOnce({ status: 200 })
      createWrapper()
      await flushPromises()

      expect(wrapper.text()).toContain('Email Verified')
    })
  })

  // ==========================================================================
  // ERROR STATE TESTS
  // ==========================================================================

  describe('Error State', () => {
    it('shows error when no token provided', async () => {
      createWrapper(null)
      await flushPromises()

      const vm = wrapper.vm

      expect(vm.error).toBe(true)
      expect(vm.errorMessage).toContain('Invalid verification link')
    })

    it('shows error when verification fails', async () => {
      axios.post.mockRejectedValueOnce({
        response: { data: { message: 'Token expired' } }
      })
      createWrapper()
      await flushPromises()

      const vm = wrapper.vm

      expect(vm.error).toBe(true)
      expect(vm.errorMessage).toBe('Token expired')
    })

    it('shows resend option when token expired', async () => {
      axios.post.mockRejectedValueOnce({
        response: { data: { message: 'This verification link has expired. Please request a new one' } }
      })
      createWrapper()
      await flushPromises()

      const vm = wrapper.vm

      expect(vm.showResend).toBe(true)
    })

    it('shows generic error for unknown errors', async () => {
      axios.post.mockRejectedValueOnce(new Error('Network error'))
      createWrapper()
      await flushPromises()

      const vm = wrapper.vm

      expect(vm.error).toBe(true)
      expect(vm.errorMessage).toContain('error occurred')
    })
  })

  // ==========================================================================
  // RESEND VERIFICATION TESTS
  // ==========================================================================

  describe('Resend Verification', () => {
    it('does not resend without email', async () => {
      axios.post.mockRejectedValueOnce({
        response: { data: { message: 'This verification link has expired. Please request a new one' } }
      })
      createWrapper()
      await flushPromises()

      const vm = wrapper.vm
      vm.email = ''

      await vm.resendVerification()

      expect(axios.post).toHaveBeenCalledTimes(1) // only the verification itself
    })

    it('calls resend API with email', async () => {
      axios.post.mockRejectedValueOnce({
        response: { data: { message: 'This verification link has expired. Please request a new one' } }
      })
      axios.post.mockResolvedValue({})

      createWrapper()
      await flushPromises()

      const vm = wrapper.vm
      vm.email = 'test@example.com'

      await vm.resendVerification()
      await flushPromises()

      expect(axios.post).toHaveBeenCalledWith('/api/auth/resend-verification', {
        email: 'test@example.com'
      })
    })

    it('shows a message on resend', async () => {
      axios.post.mockRejectedValueOnce({
        response: { data: { message: 'This verification link has expired. Please request a new one' } }
      })
      axios.post.mockResolvedValue({})

      createWrapper()
      await flushPromises()

      const vm = wrapper.vm
      vm.email = 'test@example.com'

      await vm.resendVerification()
      await flushPromises()

      expect(wrapper.text()).toContain('a new link is on its way')
    })

    it('handles resend error', async () => {
      axios.post.mockRejectedValueOnce({
        response: { data: { message: 'This verification link has expired. Please request a new one' } }
      })
      axios.post.mockRejectedValue({
        response: { data: { message: 'Email not found' } }
      })

      createWrapper()
      await flushPromises()

      const vm = wrapper.vm
      vm.email = 'test@example.com'

      await vm.resendVerification()
      await flushPromises()

      expect(wrapper.text()).toContain('Email not found')
    })

    it('sets resending state during API call', async () => {
      let resolvePost
      axios.post.mockRejectedValueOnce({
        response: { data: { message: 'This verification link has expired. Please request a new one' } }
      })
      axios.post.mockReturnValue(new Promise(resolve => { resolvePost = resolve }))

      createWrapper()
      await flushPromises()

      const vm = wrapper.vm
      vm.email = 'test@example.com'

      const resendPromise = vm.resendVerification()

      expect(vm.resending).toBe(true)

      resolvePost({})
      await resendPromise
      await flushPromises()

      expect(vm.resending).toBe(false)
    })
  })

  // ==========================================================================
  // NAVIGATION TESTS
  // ==========================================================================

  describe('Navigation', () => {
    it('navigates to login on goToLogin', async () => {
      axios.post.mockResolvedValueOnce({ status: 200 })
      createWrapper()
      await flushPromises()

      const vm = wrapper.vm
      vm.goToLogin()

      expect(mockPush).toHaveBeenCalledWith('/login')
    })
  })
})
