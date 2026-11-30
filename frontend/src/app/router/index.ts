import { createRouter, createWebHistory, type Router, type RouterHistory } from 'vue-router'
import { useAuthStore } from '@/shared/stores/authStore'
import { useSystemStore } from '@/shared/stores/systemStore'

declare module 'vue-router' {
  interface RouteMeta {
    requiresAuth?: boolean
    requiresAdmin?: boolean
    capability?: string
    guestOnly?: boolean
  }
}

/**
 * Creates a configured Vue Router instance with authentication, admin role, and capability guards.
 */
export function createAppRouter(history: RouterHistory = createWebHistory()): Router {
  const router = createRouter({
    history,
    routes: [
      {
        path: '/',
        name: 'home',
        component: () => import('@/modules/dashboard/HomeView.vue'),
      },
      {
        path: '/login',
        name: 'login',
        meta: { guestOnly: true },
        component: () => import('@/modules/auth/LoginView.vue'),
      },
      {
        path: '/register',
        name: 'register',
        meta: { guestOnly: true },
        component: () => import('@/modules/auth/RegisterView.vue'),
      },
      {
        path: '/guest',
        name: 'guest',
        component: () => import('@/modules/auth/GuestJoinView.vue'),
      },
      {
        path: '/admin',
        name: 'admin',
        meta: { requiresAuth: true, requiresAdmin: true },
        component: () => import('@/modules/admin/AdminDashboardView.vue'),
      },
      {
        path: '/quizzes/new',
        name: 'quiz-new',
        meta: { requiresAuth: true, capability: 'can_create_quiz' },
        component: () => import('@/modules/quiz/QuizBuilderView.vue'),
      },
      {
        path: '/quizzes/:id/edit',
        name: 'quiz-edit',
        meta: { requiresAuth: true, capability: 'can_create_quiz' },
        component: () => import('@/modules/quiz/QuizBuilderView.vue'),
      },
    ],
  })

  router.beforeEach(async (to) => {
    const systemStore = useSystemStore()
    const authStore = useAuthStore()

    if (!systemStore.loaded) {
      await systemStore.bootstrap()
    }
    if (!authStore.initialized) {
      await authStore.initSession()
    }

    if (to.meta.guestOnly && authStore.isAuthenticated) {
      return { name: 'home' }
    }

    if (to.meta.requiresAuth && !authStore.isAuthenticated) {
      return { name: 'login', query: { redirect: to.fullPath } }
    }

    if (to.meta.requiresAdmin && !authStore.isAdmin) {
      return { name: 'home', query: { error: 'forbidden' } }
    }

    if (to.meta.capability && !authStore.hasCapability(to.meta.capability)) {
      return { name: 'home', query: { error: 'forbidden' } }
    }

    return true
  })

  return router
}

/**
 * Default browser history router mounted by main.ts.
 */
export const router = createAppRouter()

