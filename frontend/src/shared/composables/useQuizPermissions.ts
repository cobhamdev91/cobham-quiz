import { computed } from 'vue'
import { useAuthStore } from '@/shared/stores/authStore'
import { useSystemStore } from '@/shared/stores/systemStore'
import { t } from '@/shared/i18n/vi'
import type { QuizSummary } from '@/shared/types/quiz'

/**
 * Centralizes quiz ownership, cloning, creation, room hosting, and solo eligibility checks.
 */
export function useQuizPermissions() {
  const authStore = useAuthStore()
  const systemStore = useSystemStore()

  const isRegisteredUser = computed(() => authStore.isAuthenticated && !authStore.isGuest)
  const canCreateQuiz = computed(() => authStore.isAdmin || authStore.hasCapability('can_create_quiz'))
  const canHostRoom = computed(
    () => isRegisteredUser.value && (authStore.isAdmin || authStore.hasCapability('can_host_room')),
  )
  const canPlaySolo = computed(() => {
    if (authStore.isGuest && authStore.user?.roomCode) {
      return false
    }
    if (isRegisteredUser.value) {
      return authStore.isAdmin || authStore.hasCapability('can_play_public_solo')
    }
    return systemStore.capabilities.allowAnonymousSolo
  })
  const soloDisabledNotice = computed(() => {
    if (authStore.isGuest && authStore.user?.roomCode) {
      return t('quizDetail.guestSoloBlocked')
    }
    return isRegisteredUser.value ? t('game.setup.soloDisabledNotice') : t('home.anonymousSoloDisabled')
  })

  function isOwnerOrAdmin(quiz: Pick<QuizSummary, 'ownerId'>): boolean {
    if (authStore.isAdmin) {
      return true
    }
    return Boolean(authStore.user && quiz.ownerId && quiz.ownerId === authStore.user.id)
  }

  function canEditQuiz(quiz: Pick<QuizSummary, 'ownerId'>): boolean {
    return isOwnerOrAdmin(quiz)
  }

  function canDuplicateQuiz(quiz: Pick<QuizSummary, 'ownerId' | 'allowClone' | 'status'>): boolean {
    if (!canCreateQuiz.value) {
      return false
    }
    if (isOwnerOrAdmin(quiz)) {
      return true
    }
    return quiz.allowClone && quiz.status === 'published'
  }

  function isPlayableQuiz(
    quiz: Pick<QuizSummary, 'ownerId' | 'questionCount' | 'status' | 'visibility'>,
  ): boolean {
    if (quiz.questionCount <= 0 || quiz.status === 'archived') {
      return false
    }
    if (isOwnerOrAdmin(quiz)) {
      return true
    }
    return quiz.status === 'published' && (quiz.visibility === 'public' || quiz.visibility === 'unlisted')
  }

  return {
    isRegisteredUser,
    canCreateQuiz,
    canHostRoom,
    canPlaySolo,
    soloDisabledNotice,
    isOwnerOrAdmin,
    canEditQuiz,
    canDuplicateQuiz,
    isPlayableQuiz,
  }
}

