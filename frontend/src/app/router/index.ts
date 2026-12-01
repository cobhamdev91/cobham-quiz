import { createRouter, createWebHistory, type RouteMeta, type Router, type RouterHistory } from 'vue-router'
import { useAuthStore } from '@/shared/stores/authStore'
import { useSystemStore } from '@/shared/stores/systemStore'

declare module 'vue-router' {
  interface RouteMeta {
    requiresAuth?: boolean
    requiresRegisteredUser?: boolean
    requiresAdmin?: boolean
    capability?: string
    guestOnly?: boolean
  }
}

/**
 * Evaluates route authentication, registered-account, admin, and capability guards cleanly.
 */
export function resolveNavigationGuard(
  meta: RouteMeta,
  fullPath: string,
  auth: {
    isAuthenticated: boolean
    isGuest: boolean
    isAdmin: boolean
    hasCapability: (cap: string) => boolean
  },
) {
  if (meta.guestOnly && auth.isAuthenticated) {
    return { name: 'home' }
  }
  if (meta.requiresAuth && !auth.isAuthenticated) {
    return { name: 'login', query: { redirect: fullPath } }
  }
  if (meta.requiresRegisteredUser && auth.isGuest) {
    return { name: 'home', query: { error: 'forbidden' } }
  }
  if (meta.requiresAdmin && !auth.isAdmin) {
    return { name: 'home', query: { error: 'forbidden' } }
  }
  if (meta.capability && !auth.hasCapability(meta.capability)) {
    return { name: 'home', query: { error: 'forbidden' } }
  }
  return true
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
      {
        path: '/play/:quizId',
        name: 'play-setup',
        component: () => import('@/modules/game/PlaySetupView.vue'),
      },
      {
        path: '/sessions/:id',
        name: 'game-session',
        component: () => import('@/modules/game/GameSessionView.vue'),
      },
      {
        path: '/sessions/:id/result',
        name: 'game-result',
        component: () => import('@/modules/game/GameResultView.vue'),
      },
      {
        path: '/history',
        name: 'game-history',
        meta: { requiresAuth: true, requiresRegisteredUser: true },
        component: () => import('@/modules/game/GameHistoryView.vue'),
      },
      {
        path: '/rooms',
        name: 'room-directory',
        component: () => import('@/modules/room/RoomDirectoryView.vue'),
      },
      {
        path: '/rooms/:code',
        name: 'room-play',
        component: () => import('@/modules/room/RoomLobbyPlayView.vue'),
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

    return resolveNavigationGuard(to.meta, to.fullPath, authStore)
  })

  return router
}

/**
 * Default browser history router mounted by main.ts.
 */
export const router = createAppRouter()

