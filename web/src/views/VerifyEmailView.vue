<template>
  <div class="mobile-view-wrapper">
    <v-container style="max-width: 600px;" class="py-8">
      <v-card elevation="0" rounded="lg" class="pa-6">
        <!-- Loading State -->
        <div v-if="loading" class="text-center py-8">
          <v-progress-circular
            indeterminate
            color="primary"
            size="64"
          ></v-progress-circular>
          <p class="mt-4 text-h6">Verifying your email...</p>
        </div>

        <!-- Success State -->
        <div v-else-if="success" class="text-center py-8">
          <v-icon size="80" color="success" class="mb-4">mdi-check-circle</v-icon>
          <h2 class="text-h4 mb-3" style="color: rgb(var(--v-theme-on-surface));">Email Verified!</h2>
          <p class="text-body-1 mb-6" style="color: rgb(var(--v-theme-on-surface), 0.6);">
            Your email has been successfully verified. You can now access all features of ActaLog.
          </p>
          <v-btn
            color="primary"
            size="large"
            rounded
            class="text-none font-weight-bold"
            @click="goToLogin"
          >
            {{ authStore.isAuthenticated ? 'Go to Dashboard' : 'Go to Login' }}
          </v-btn>
        </div>

        <!-- Error State -->
        <div v-else-if="error" class="text-center py-8">
          <v-icon size="80" color="error" class="mb-4">mdi-alert-circle</v-icon>
          <h2 class="text-h4 mb-3" style="color: rgb(var(--v-theme-on-surface));">Verification Failed</h2>
          <p class="text-body-1 mb-6" style="color: rgb(var(--v-theme-on-surface), 0.6);">
            {{ errorMessage }}
          </p>

          <!-- Offer a new link when this one no longer works -->
          <div v-if="showResend">
            <v-text-field
              v-model="email"
              label="Email Address"
              type="email"
              
              prepend-inner-icon="mdi-email"
              class="mb-4"
              :disabled="resending"
            ></v-text-field>
            <v-btn
              color="primary"
              size="large"
              rounded
              :loading="resending"
              :disabled="!email || resending"
              class="text-none font-weight-bold mb-3"
              block
              @click="resendVerification"
            >
              Resend Verification Email
            </v-btn>
            <p v-if="resendMessage" class="text-body-2 mb-3" role="status">{{ resendMessage }}</p>
          </div>

          <v-btn
            color="primary"
            size="large"
            rounded
            class="text-none font-weight-bold"
            @click="goToLogin"
          >
            Back to Login
          </v-btn>
        </div>
      </v-card>
    </v-container>
  </div>
</template>

<script setup>
import { ref, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import axios from '@/utils/axios'
import { useAuthStore } from '@/stores/auth'
import { takeLinkToken } from '@/utils/linkToken'

const authStore = useAuthStore()
const router = useRouter()

const loading = ref(true)
const success = ref(false)
const error = ref(false)
const errorMessage = ref('')
const showResend = ref(false)
const email = ref('')
const resending = ref(false)
const resendMessage = ref('')

onMounted(async () => {
  const token = takeLinkToken()

  if (!token) {
    error.value = true
    errorMessage.value = 'Invalid verification link. Please check your email and try again.'
    loading.value = false
    return
  }

  try {
    const response = await axios.post('/api/auth/verify-email', { token })

    if (response.status === 200) {
      success.value = true
      // Clear the "verify your email" reminder if the user is signed in here
      if (authStore.isAuthenticated) {
        await authStore.fetchProfile()
      }
    }
  } catch (err) {
    error.value = true

    if (err.response?.data?.message) {
      errorMessage.value = err.response.data.message

      if (errorMessage.value.includes('request a new one')) {
        showResend.value = true
      }
    } else {
      errorMessage.value = 'An error occurred while verifying your email. Please try again later.'
    }
  } finally {
    loading.value = false
  }
})

const resendVerification = async () => {
  if (!email.value) return

  resending.value = true
  try {
    await axios.post('/api/auth/resend-verification', {
      email: email.value
    })

    resendMessage.value = 'If that address has an unverified account, a new link is on its way. Please check your inbox.'
  } catch (err) {
    resendMessage.value = err.response?.data?.message || 'Failed to resend verification email. Please try again.'
  } finally {
    resending.value = false
  }
}

const goToLogin = () => {
  router.push('/login')
}
</script>

<style scoped>
.v-card {
  background-color: rgb(var(--v-theme-surface));
}
</style>
