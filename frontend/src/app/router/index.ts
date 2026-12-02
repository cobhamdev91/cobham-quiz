import {
  createRouter,
  createWebHistory,
  type NavigationGuardReturn,
  type RouteLocationNormalized,
  type RouteRecordRaw,
  type Router,
  type RouterHistory,
} from 'vue-router'
import { ROUTE_NAMES, ROUTE_PATHS, type RouteLayoutKind } from '@/shared/constants/routes'
import { useAuthStore } from '@/shared/stores/authStore'
import { useSystemStore } from '@/shared/stores/systemStore'

export interface AppRouteMeta {
  layout?: RouteLayoutKind
  requiresAuth?: boolean
  requiresRegisteredUser?: boolean
  requiresAdmin?: boolean
  requiredCapability?: string
  guestOnly?: boolean
}

export interface AuthGuardContext {
  isAuthenticated: boolean
  isAdmin: boolean
  isGuest: boolean
  hasCapability: (cap: string) => boolean
}

/**
 * Evaluates navigation permissions cleanly against authenticated role and capability flags.
 */
export function resolveNavigationGuard(
  meta: AppRouteMeta,
  fullPath: string,
  auth: AuthGuardContext,
): NavigationGuardReturn {
  // Signed-in non-guest users do not need guestOnly auth forms; ephemeral guests CAN upgrade accounts.
  if (meta.guestOnly && auth.isAuthenticated && !auth.isGuest) {
    return { name: ROUTE_NAMES.HOME }
  }
  if (meta.requiresAuth && !auth.isAuthenticated) {
    return { name: ROUTE_NAMES.LOGIN, query: { redirect: fullPath } }
  }
  if (meta.requiresRegisteredUser && auth.isGuest) {
    return { name: ROUTE_NAMES.HOME, query: { error: 'forbidden' } }
  }
  if (meta.requiresAdmin && !auth.isAdmin) {
    return { name: ROUTE_NAMES.HOME, query: { error: 'forbidden' } }
  }
  if (meta.requiredCapability && !auth.hasCapability(meta.requiredCapability)) {
    return { name: ROUTE_NAMES.HOME, query: { error: 'forbidden' } }
  }
  return true
}

const routes: RouteRecordRaw[] = [
  {
    path: ROUTE_PATHS.HOME,
    name: ROUTE_NAMES.HOME,
    component: () => import('@/modules/dashboard/HomeView.vue'),
    meta: { layout: 'public' } satisfies AppRouteMeta,
  },
  {
    path: ROUTE_PATHS.EXPLORE,
    name: ROUTE_NAMES.EXPLORE,
    component: () => import('@/modules/dashboard/ExploreView.vue'),
    meta: { layout: 'public' } satisfies AppRouteMeta,
  },
  {
    path: ROUTE_PATHS.QUIZ_DETAIL,
    name: ROUTE_NAMES.QUIZ_DETAIL,
    component: () => import('@/modules/dashboard/QuizDetailView.vue'),
    meta: { layout: 'public' } satisfies AppRouteMeta,
  },
  {
    path: ROUTE_PATHS.JOIN,
    name: ROUTE_NAMES.JOIN,
    component: () => import('@/modules/dashboard/JoinGameView.vue'),
    meta: { layout: 'public' } satisfies AppRouteMeta,
  },
  {
    path: ROUTE_PATHS.LIBRARY,
    name: ROUTE_NAMES.LIBRARY,
    component: () => import('@/modules/dashboard/LibraryView.vue'),
    meta: {
      layout: 'dashboard',
      requiresAuth: true,
      requiresRegisteredUser: true,
      requiredCapability: 'can_create_quiz',
    } satisfies AppRouteMeta,
  },
  {
    path: ROUTE_PATHS.PLAY_SETUP,
    name: ROUTE_NAMES.PLAY_SETUP,
    component: () => import('@/modules/game/PlaySetupView.vue'),
    meta: { layout: 'gameplay' } satisfies AppRouteMeta,
  },
  {
    path: ROUTE_PATHS.GAME_SESSION,
    name: ROUTE_NAMES.GAME_SESSION,
    component: () => import('@/modules/game/GameSessionView.vue'),
    meta: { layout: 'gameplay' } satisfies AppRouteMeta,
  },
  {
    path: ROUTE_PATHS.GAME_RESULT,
    name: ROUTE_NAMES.GAME_RESULT,
    component: () => import('@/modules/game/GameResultView.vue'),
    meta: { layout: 'gameplay' } satisfies AppRouteMeta,
  },
  {
    path: ROUTE_PATHS.GAME_HISTORY,
    name: ROUTE_NAMES.GAME_HISTORY,
    component: () => import('@/modules/game/GameHistoryView.vue'),
    meta: {
      layout: 'dashboard',
      requiresAuth: true,
      requiresRegisteredUser: true,
    } satisfies AppRouteMeta,
  },
  {
    path: ROUTE_PATHS.ROOM_DIRECTORY,
    name: ROUTE_NAMES.ROOM_DIRECTORY,
    component: () => import('@/modules/room/RoomDirectoryView.vue'),
    meta: { layout: 'public' } satisfies AppRouteMeta,
  },
  {
    path: ROUTE_PATHS.ROOM,
    name: ROUTE_NAMES.ROOM,
    component: () => import('@/modules/room/RoomLobbyPlayView.vue'),
    meta: { layout: 'gameplay' } satisfies AppRouteMeta,
  },
  {
    path: ROUTE_PATHS.QUIZ_NEW,
    name: ROUTE_NAMES.QUIZ_NEW,
    component: () => import('@/modules/quiz/QuizBuilderView.vue'),
    meta: {
      layout: 'builder',
      requiresAuth: true,
      requiresRegisteredUser: true,
      requiredCapability: 'can_create_quiz',
    } satisfies AppRouteMeta,
  },
  {
    path: ROUTE_PATHS.QUIZ_EDIT,
    name: ROUTE_NAMES.QUIZ_EDIT,
    component: () => import('@/modules/quiz/QuizBuilderView.vue'),
    meta: {
      layout: 'builder',
      requiresAuth: true,
      requiresRegisteredUser: true,
      requiredCapability: 'can_create_quiz',
    } satisfies AppRouteMeta,
  },
  {
    path: ROUTE_PATHS.LOGIN,
    name: ROUTE_NAMES.LOGIN,
    component: () => import('@/modules/auth/LoginView.vue'),
    meta: { layout: 'auth', guestOnly: true } satisfies AppRouteMeta,
  },
  {
    path: ROUTE_PATHS.REGISTER,
    name: ROUTE_NAMES.REGISTER,
    component: () => import('@/modules/auth/RegisterView.vue'),
    meta: { layout: 'auth', guestOnly: true } satisfies AppRouteMeta,
  },
  {
    path: ROUTE_PATHS.GUEST,
    name: ROUTE_NAMES.GUEST,
    component: () => import('@/modules/auth/GuestJoinView.vue'),
    meta: { layout: 'auth' } satisfies AppRouteMeta,
  },
  {
    path: ROUTE_PATHS.ADMIN,
    name: ROUTE_NAMES.ADMIN,
    component: () => import('@/modules/admin/AdminDashboardView.vue'),
    meta: {
      layout: 'admin',
      requiresAuth: true,
      requiresAdmin: true,
    } satisfies AppRouteMeta,
  },
  {
    path: ROUTE_PATHS.NOT_FOUND,
    name: ROUTE_NAMES.NOT_FOUND,
    component: () => import('@/modules/dashboard/NotFoundView.vue'),
    meta: { layout: 'public' } satisfies AppRouteMeta,
  },
]

/**
 * Instantiates the application vue-router with single-flight system bootstrap and RBAC route guards.
 */
export function createAppRouter(history?: RouterHistory): Router {
  const router = createRouter({
    history: history ?? createWebHistory(),
    routes,
  })

  router.beforeEach(async (to: RouteLocationNormalized) => {
    const authStore = useAuthStore()
    const systemStore = useSystemStore()

    if (!systemStore.loaded) {
      await systemStore.bootstrap()
    }
    if (!authStore.initialized) {
      await authStore.initSession()
    }

    return resolveNavigationGuard((to.meta ?? {}) as AppRouteMeta, to.fullPath, authStore)
  })

  return router
}

export const router = createAppRouter()
