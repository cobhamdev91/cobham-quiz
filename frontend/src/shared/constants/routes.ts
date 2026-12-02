/**
 * Layout shell variants matched on route.meta.layout across the application.
 */
export type RouteLayoutKind = 'public' | 'dashboard' | 'builder' | 'gameplay' | 'auth' | 'admin' | 'error'

/**
 * Canonical route names used across vue-router guards, navigation links, and tests.
 */
export const ROUTE_NAMES = {
  HOME: 'home',
  EXPLORE: 'explore',
  QUIZ_DETAIL: 'quiz-detail',
  JOIN: 'join',
  LIBRARY: 'library',
  QUIZ_NEW: 'quiz-new',
  QUIZ_EDIT: 'quiz-edit',
  PLAY_SETUP: 'play-setup',
  GAME_SESSION: 'game-session',
  GAME_RESULT: 'game-result',
  GAME_HISTORY: 'game-history',
  ROOM_DIRECTORY: 'room-directory',
  ROOM: 'room',
  ADMIN: 'admin',
  LOGIN: 'login',
  REGISTER: 'register',
  GUEST: 'guest',
  NOT_FOUND: 'not-found',
} as const

/**
 * Canonical route path templates mapped 1-to-1 with ROUTE_NAMES.
 */
export const ROUTE_PATHS = {
  HOME: '/',
  EXPLORE: '/explore',
  QUIZ_DETAIL: '/quizzes/:id',
  JOIN: '/join',
  LIBRARY: '/library',
  QUIZ_NEW: '/quizzes/new',
  QUIZ_EDIT: '/quizzes/:id/edit',
  PLAY_SETUP: '/play/:quizId',
  GAME_SESSION: '/sessions/:id',
  GAME_RESULT: '/sessions/:id/result',
  GAME_HISTORY: '/history',
  ROOM_DIRECTORY: '/rooms',
  ROOM: '/rooms/:code',
  ADMIN: '/admin',
  LOGIN: '/login',
  REGISTER: '/register',
  GUEST: '/guest',
  NOT_FOUND: '/:pathMatch(.*)*',
} as const

/**
 * Builds a normalized direct room path for uppercase room codes.
 */
export function buildRoomPath(code: string): string {
  return `/rooms/${encodeURIComponent(code.trim().toUpperCase())}`
}

