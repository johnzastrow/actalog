import { createRouter, createWebHistory } from 'vue-router'
import { useAuthStore } from '@/stores/auth'

const router = createRouter({
  history: createWebHistory(import.meta.env.BASE_URL),
  routes: [
    {
      path: '/',
      redirect: '/dashboard'
    },
    {
      path: '/login',
      name: 'login',
      component: () => import('@/views/LoginView.vue'),
      meta: { requiresAuth: false }
    },
    {
      path: '/register',
      name: 'register',
      component: () => import('@/views/RegisterView.vue'),
      meta: { requiresAuth: false }
    },
    {
      path: '/forgot-password',
      name: 'forgot-password',
      component: () => import('@/views/ForgotPasswordView.vue'),
      meta: { requiresAuth: false }
    },
    {
      path: '/reset-password',
      name: 'reset-password',
      component: () => import('@/views/ResetPasswordView.vue'),
      meta: { requiresAuth: false }
    },
    {
      path: '/verify-email',
      name: 'verify-email',
      component: () => import('@/views/VerifyEmailView.vue'),
      meta: { requiresAuth: false }
    },
    {
      path: '/resend-verification',
      name: 'resend-verification',
      component: () => import('@/views/ResendVerificationView.vue'),
      meta: { requiresAuth: false }
    },
    {
      path: '/dashboard',
      name: 'dashboard',
      component: () => import('@/views/DashboardView.vue'),
      meta: { requiresAuth: true }
    },
    {
      path: '/workouts',
      name: 'workouts',
      component: () => import('@/views/WorkoutsView.vue'),
      meta: { requiresAuth: true }
    },
    {
      path: '/workouts/log',
      name: 'log-workout',
      component: () => import('@/views/LogWorkoutView.vue'),
      meta: { requiresAuth: true }
    },
    {
      path: '/workouts/templates/create',
      name: 'create-template',
      component: () => import('@/views/WorkoutTemplateEditView.vue'),
      meta: { requiresAuth: true }
    },
    {
      path: '/workouts/templates/:id/edit',
      name: 'edit-template',
      component: () => import('@/views/WorkoutTemplateEditView.vue'),
      meta: { requiresAuth: true }
    },
    {
      path: '/workouts/:id',
      name: 'workout-detail',
      component: () => import('@/views/WorkoutDetailView.vue'),
      meta: { requiresAuth: true }
    },
    {
      path: '/workouts/calendar',
      name: 'workout-calendar',
      component: () => import('@/views/WorkoutCalendarView.vue'),
      meta: { requiresAuth: true }
    },
    {
      path: '/movements',
      name: 'movements-library',
      component: () => import('@/views/MovementsLibraryView.vue'),
      meta: { requiresAuth: true }
    },
    {
      path: '/movements/create',
      name: 'create-movement',
      component: () => import('@/views/MovementCreateView.vue'),
      meta: { requiresAuth: true }
    },
    {
      path: '/movements/:id/edit',
      name: 'edit-movement',
      component: () => import('@/views/MovementCreateView.vue'),
      meta: { requiresAuth: true }
    },
    {
      path: '/movements/:id',
      name: 'movement-detail',
      component: () => import('@/views/MovementDetailView.vue'),
      meta: { requiresAuth: true }
    },
    {
      path: '/wods',
      name: 'wods-library',
      component: () => import('@/views/WODLibraryView.vue'),
      meta: { requiresAuth: true }
    },
    {
      path: '/wods/create',
      name: 'create-wod',
      component: () => import('@/views/WODCreateView.vue'),
      meta: { requiresAuth: true }
    },
    {
      path: '/wods/:id/edit',
      name: 'edit-wod',
      component: () => import('@/views/WODCreateView.vue'),
      meta: { requiresAuth: true }
    },
    {
      path: '/wods/:id',
      name: 'wod-detail',
      component: () => import('@/views/WODDetailView.vue'),
      meta: { requiresAuth: true }
    },
    {
      path: '/performance',
      name: 'performance',
      component: () => import('@/views/PerformanceView.vue'),
      meta: { requiresAuth: true }
    },
    {
      path: '/prs',
      name: 'pr-history',
      component: () => import('@/views/PRHistoryView.vue'),
      meta: { requiresAuth: true }
    },
    {
      path: '/leaderboard',
      name: 'leaderboard',
      component: () => import('@/views/LeaderboardView.vue'),
      meta: { requiresAuth: true }
    },
    {
      path: '/profile',
      name: 'profile',
      component: () => import('@/views/ProfileView.vue'),
      meta: { requiresAuth: true }
    },
    {
      path: '/settings',
      name: 'settings',
      component: () => import('@/views/SettingsView.vue'),
      meta: { requiresAuth: true }
    },
    {
      path: '/notifications',
      name: 'notifications',
      component: () => import('@/views/NotificationsView.vue'),
      meta: { requiresAuth: true }
    },
    {
      path: '/schedule/:gym_id?',
      name: 'schedule',
      component: () => import('@/views/ScheduleView.vue'),
      meta: { requiresAuth: true }
    },
    {
      path: '/reservations',
      name: 'my-reservations',
      component: () => import('@/views/MyReservationsView.vue'),
      meta: { requiresAuth: true }
    },
    {
      path: '/my-credits',
      name: 'my-credits',
      component: () => import('@/views/MyCreditsView.vue'),
      meta: { requiresAuth: true }
    },
    {
      path: '/coach',
      name: 'coach-dashboard',
      component: () => import('@/views/CoachDashboardView.vue'),
      meta: { requiresAuth: true, requiresCoach: true }
    },
    {
      path: '/settings/export',
      name: 'export-data',
      component: () => import('@/views/ExportView.vue'),
      meta: { requiresAuth: true }
    },
    {
      path: '/settings/import',
      name: 'import-data',
      component: () => import('@/views/ImportView.vue'),
      meta: { requiresAuth: true }
    },
    {
      path: '/admin',
      name: 'admin',
      component: () => import('@/views/AdminView.vue'),
      meta: { requiresAuth: true, requiresAdmin: true }
    },
    {
      path: '/admin/data-cleanup',
      name: 'admin-data-cleanup',
      component: () => import('@/views/AdminDataCleanupView.vue'),
      meta: { requiresAuth: true, requiresAdmin: true }
    },
    {
      path: '/admin/data-quality',
      name: 'admin-data-quality',
      component: () => import('@/views/AdminDataQualityView.vue'),
      meta: { requiresAuth: true, requiresAdmin: true }
    },
    {
      path: '/admin/users',
      name: 'admin-users',
      component: () => import('@/views/AdminUsersView.vue'),
      meta: { requiresAuth: true, requiresAdmin: true }
    },
    {
      path: '/admin/user-content',
      name: 'admin-user-content',
      component: () => import('@/views/AdminUserContentView.vue'),
      meta: { requiresAuth: true, requiresAdmin: true }
    },
    {
      path: '/admin/audit-logs',
      name: 'admin-audit-logs',
      component: () => import('@/views/AdminAuditLogsView.vue'),
      meta: { requiresAuth: true, requiresAdmin: true }
    },
    {
      path: '/admin/backups',
      name: 'admin-backups',
      component: () => import('@/views/AdminBackupsView.vue'),
      meta: { requiresAuth: true, requiresAdmin: true }
    },
    {
      path: '/admin/data-change-logs',
      name: 'admin-data-change-logs',
      component: () => import('@/views/AdminDataChangeLogsView.vue'),
      meta: { requiresAuth: true, requiresAdmin: true }
    },
    {
      path: '/admin/organizations',
      name: 'admin-organizations',
      component: () => import('@/views/AdminOrganizationsView.vue'),
      meta: { requiresAuth: true, requiresAdmin: true }
    },
    {
      path: '/admin/organizations/:id',
      name: 'admin-organization-detail',
      component: () => import('@/views/AdminOrganizationDetailView.vue'),
      meta: { requiresAuth: true, requiresAdmin: true }
    },
    {
      path: '/admin/subscriptions',
      name: 'admin-subscriptions',
      component: () => import('@/views/AdminSubscriptionsView.vue'),
      meta: { requiresAuth: true, requiresAdmin: true }
    },
    {
      path: '/admin/announcements',
      name: 'admin-announcements',
      component: () => import('@/views/AdminAnnouncementsView.vue'),
      meta: { requiresAuth: true, requiresAdmin: true }
    },
    {
      path: '/admin/email-settings',
      name: 'admin-email-settings',
      component: () => import('@/views/AdminEmailSettingsView.vue'),
      meta: { requiresAuth: true, requiresAdmin: true }
    },
    {
      path: '/admin/email-logs',
      name: 'admin-email-logs',
      component: () => import('@/views/AdminEmailLogsView.vue'),
      meta: { requiresAuth: true, requiresAdmin: true }
    },
    {
      path: '/admin/metrics',
      name: 'admin-metrics',
      component: () => import('@/views/AdminMetricsDashboardView.vue'),
      meta: { requiresAuth: true, requiresAdmin: true }
    },
    {
      path: '/admin/users/import-export',
      name: 'admin-user-import-export',
      component: () => import('@/views/AdminUserImportExportView.vue'),
      meta: { requiresAuth: true, requiresAdmin: true }
    },
    {
      path: '/admin/scheduling',
      name: 'admin-scheduling',
      component: () => import('@/views/AdminSchedulingView.vue'),
      meta: { requiresAuth: true, requiresAdmin: true }
    },
    {
      path: '/admin/packages',
      name: 'admin-packages',
      component: () => import('@/views/AdminPackagesView.vue'),
      meta: { requiresAuth: true, requiresAdmin: true }
    },
    {
      path: '/admin/users/:id/edit',
      name: 'admin-user-edit',
      component: () => import('@/views/AdminUserEditView.vue'),
      meta: { requiresAuth: true, requiresAdmin: true }
    },
    {
      path: '/:pathMatch(.*)*',
      name: 'not-found',
      component: () => import('@/views/NotFoundView.vue')
    }
  ]
})

// Navigation guard for authentication
router.beforeEach((to, from, next) => {
  const authStore = useAuthStore()
  const requiresAuth = to.matched.some(record => record.meta.requiresAuth)
  const requiresAdmin = to.matched.some(record => record.meta.requiresAdmin)
  const requiresCoach = to.matched.some(record => record.meta.requiresCoach)

  if (requiresAuth && !authStore.isAuthenticated) {
    next('/login')
  } else if (requiresAdmin && authStore.user?.role !== 'admin') {
    // Redirect non-admins trying to access admin routes
    next('/dashboard')
  } else if (requiresCoach && authStore.user?.role !== 'coach' && authStore.user?.role !== 'admin') {
    // Redirect non-coaches trying to access coach routes
    next('/dashboard')
  } else if ((to.name === 'login' || to.name === 'register' || to.name === 'forgot-password') && authStore.isAuthenticated) {
    // Already signed in. Emailed links (reset-password, verify-email) still open,
    // because people follow them in a browser where they are signed in.
    next('/dashboard')
  } else {
    next()
  }
})

export default router
