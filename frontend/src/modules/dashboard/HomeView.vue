<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter, RouterLink } from 'vue-router'
import {
  AlertTriangle,
  Copy,
  FileJson,
  Lock,
  Pencil,
  Play,
  Plus,
  Search,
  Shield,
  Users,
  Wifi,
} from 'lucide-vue-next'
import PixelIcon from '@/shared/components/PixelIcon.vue'
import HostRoomModal from '@/modules/room/components/HostRoomModal.vue'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
import { useAuthStore } from '@/shared/stores/authStore'
import { useQuizStore } from '@/shared/stores/quizStore'
import { useSystemStore } from '@/shared/stores/systemStore'
import { t } from '@/shared/i18n/vi'
import type { QuizSummary } from '@/shared/types/api'

const authStore = useAuthStore()
const systemStore = useSystemStore()
const quizStore = useQuizStore()
const route = useRoute()
const router = useRouter()
const { playSelect, playSuccess, playError, playNav } = useRetroSfx()

const activeTab = ref<'discover' | 'mine'>('discover')
const selectedCategory = ref('')
const searchInput = ref('')
const cloningId = ref<string | null>(null)
const noticeMessage = ref<string | null>(null)
const quickRoomCode = ref('')
const hostModalQuiz = ref<QuizSummary | null>(null)

const showForbiddenBanner = computed(() => route.query.error === 'forbidden')
const isRegisteredUser = computed(() => authStore.isAuthenticated && !authStore.isGuest)
const canCreateQuiz = computed(() => authStore.isAdmin || authStore.hasCapability('can_create_quiz'))
const canHostRoom = computed(() => isRegisteredUser.value && (authStore.isAdmin || authStore.hasCapability('can_host_room')))
const canPlaySolo = computed(() => {
  if (isRegisteredUser.value) {
    return authStore.isAdmin || authStore.hasCapability('can_play_public_solo')
  }
  return systemStore.capabilities.allowAnonymousSolo
})
const soloDisabledText = computed(() =>
  isRegisteredUser.value ? t('game.setup.soloDisabledNotice') : t('home.anonymousSoloDisabled'),
)

function isPlayableQuiz(quiz: QuizSummary): boolean {
  if (quiz.questionCount <= 0 || quiz.status === 'archived') {
    return false
  }
  if (isOwnerOrAdmin(quiz)) {
    return true
  }
  return quiz.status === 'published' && (quiz.visibility === 'public' || quiz.visibility === 'unlisted')
}

async function loadCatalog(): Promise<void> {
  try {
    await quizStore.fetchQuizzes({
      category: selectedCategory.value || undefined,
      search: searchInput.value.trim() || undefined,
      mine: activeTab.value === 'mine' && authStore.isAuthenticated ? true : undefined,
    })
  } catch {
    // Error is already captured cleanly into quizStore.errorMessage
  }
}

function selectCategory(slug: string): void {
  playSelect()
  selectedCategory.value = selectedCategory.value === slug ? '' : slug
  void loadCatalog()
}

function switchTab(tab: 'discover' | 'mine'): void {
  if (tab === 'mine' && !authStore.isAuthenticated) {
    return
  }
  playSelect()
  activeTab.value = tab
  void loadCatalog()
}

function isOwnerOrAdmin(quiz: QuizSummary): boolean {
  if (authStore.isAdmin) {
    return true
  }
  return Boolean(authStore.user && quiz.ownerId && quiz.ownerId === authStore.user.id)
}

function canDuplicate(quiz: QuizSummary): boolean {
  if (!canCreateQuiz.value) {
    return false
  }
  if (isOwnerOrAdmin(quiz)) {
    return true
  }
  return quiz.allowClone && quiz.visibility === 'public' && quiz.status === 'published'
}

async function handleDuplicate(quiz: QuizSummary): Promise<void> {
  cloningId.value = quiz.id
  noticeMessage.value = null
  try {
    const cloned = await quizStore.duplicateQuiz(quiz.id)
    noticeMessage.value = t('home.cloneSuccess')
    playSuccess()
    await router.push(`/quizzes/${cloned.id}/edit`)
  } catch {
    playError()
    // Formatted error displays via quizStore.errorMessage
  } finally {
    cloningId.value = null
  }
}

async function submitQuickRoomCode(): Promise<void> {
  const code = quickRoomCode.value.trim().toUpperCase()
  if (!code) return
  playNav()
  await router.push(`/rooms/${encodeURIComponent(code)}`)
}

async function handleRoomCreated(code: string): Promise<void> {
  hostModalQuiz.value = null
  await router.push(`/rooms/${encodeURIComponent(code)}`)
}

watch(
  () => authStore.isAuthenticated,
  (signedIn) => {
    if (!signedIn && activeTab.value === 'mine') {
      activeTab.value = 'discover'
      void loadCatalog()
    }
  },
)

onMounted(() => {
  void loadCatalog()
})
</script>

<template>
  <div class="mx-auto max-w-6xl space-y-8 px-4 py-8 sm:px-6">
    <div
      v-if="showForbiddenBanner"
      role="alert"
      class="gba-alert-warn flex items-center gap-2.5 px-4 py-3 text-sm font-medium"
    >
      <Lock class="h-4 w-4 shrink-0 text-[#78350F]" :stroke-width="2.25" aria-hidden="true" />
      <span>{{ t('home.forbiddenBanner') }}</span>
    </div>

    <section class="gba-dialog p-6 sm:p-10">
      <div class="flex flex-col gap-6 lg:flex-row lg:items-center lg:justify-between">
        <div class="max-w-2xl space-y-4">
          <span class="gba-badge bg-[#FEF3C7] text-[#78350F]">
            <PixelIcon name="star" size="sm" />
            <span>{{ t('home.heroBadge') }}</span>
          </span>
          <h1 class="font-pixel text-3xl font-bold tracking-[0.02em] text-[#1E293B] sm:text-4xl">
            {{ t('home.heroTitle') }}
          </h1>
          <p class="text-base leading-relaxed text-[#475569]">
            {{ t('home.heroDesc') }}
          </p>
          <div class="flex flex-wrap items-center gap-3 pt-1">
            <RouterLink
              v-if="canCreateQuiz"
              to="/quizzes/new"
              class="gba-btn gba-btn-primary text-lg"
              @click="playNav"
            >
              <Plus class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
              <span>{{ t('home.createQuizBtn') }}</span>
            </RouterLink>
            <RouterLink
              v-if="canCreateQuiz"
              to="/quizzes/new?import=1"
              class="gba-btn gba-btn-secondary"
              @click="playNav"
            >
              <FileJson class="h-4 w-4 text-[#2563EB]" :stroke-width="2.25" aria-hidden="true" />
              <span>{{ t('builder.importExportBtn') }}</span>
            </RouterLink>
            <RouterLink
              v-if="systemStore.capabilities.allowGuestJoin && !authStore.isAuthenticated"
              to="/guest"
              class="gba-btn gba-btn-gold text-lg"
              @click="playNav"
            >
              <Users class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
              <span>{{ t('home.joinRoomBtn') }}</span>
            </RouterLink>
            <RouterLink
              to="/rooms"
              class="gba-btn gba-btn-secondary"
              @click="playNav"
            >
              <Users class="h-4 w-4 text-[#2563EB]" :stroke-width="2.25" aria-hidden="true" />
              <span>{{ t('home.openRoomsBtn') }}</span>
            </RouterLink>
            <RouterLink
              v-if="authStore.isAdmin"
              to="/admin"
              class="gba-btn gba-btn-secondary"
              @click="playNav"
            >
              <Shield class="h-4 w-4 text-[#2563EB]" :stroke-width="2.25" aria-hidden="true" />
              <span>{{ t('home.adminPanelBtn') }}</span>
            </RouterLink>
          </div>

          <form class="mt-3 flex flex-wrap items-center gap-2 pt-1" @submit.prevent="submitQuickRoomCode">
            <input
              v-model="quickRoomCode"
              type="text"
              maxlength="10"
              :placeholder="t('home.quickJoinCodePlaceholder')"
              class="gba-input w-full font-pixel text-base uppercase tracking-[0.08em] sm:w-64 placeholder:font-sans placeholder:text-xs placeholder:normal-case placeholder:tracking-normal"
            />
            <button type="submit" :disabled="!quickRoomCode.trim()" class="gba-btn gba-btn-gold">
              {{ t('home.quickJoinSubmit') }}
            </button>
          </form>
        </div>

        <div
          v-if="systemStore.networkInfo"
          class="gba-panel-muted w-full max-w-sm p-4 text-sm shadow-[3px_3px_0_#1E293B]"
        >
          <div class="flex items-center gap-2 font-pixel text-lg font-bold text-[#1E293B]">
            <Wifi class="h-4 w-4 text-[#2563EB]" :stroke-width="2.25" aria-hidden="true" />
            <span>
              {{
                systemStore.networkInfo.networkMode === 'public'
                  ? t('home.networkBadgePublic')
                  : systemStore.networkInfo.networkMode === 'hybrid'
                    ? t('home.networkBadgeHybrid')
                    : t('home.networkBadgeLan')
              }}
            </span>
          </div>
          <p
            v-if="systemStore.networkInfo.joinBaseUrl"
            class="mt-2 truncate border-2 border-[#1E293B] bg-[#FFFDF5] px-3 py-1.5 font-mono text-xs font-semibold text-[#1E293B]"
          >
            {{ systemStore.networkInfo.joinBaseUrl }}
          </p>
          <p
            v-if="systemStore.networkInfo.needsHostIpConfirmation"
            class="gba-alert-warn mt-2 flex items-start gap-2 p-2.5 text-xs font-medium"
          >
            <AlertTriangle class="mt-0.5 h-3.5 w-3.5 shrink-0 text-[#78350F]" :stroke-width="2.25" aria-hidden="true" />
            <span>{{ t('home.networkHostWarning') }}</span>
          </p>
        </div>
      </div>
    </section>

    <section class="space-y-4">
      <div class="flex items-center gap-2.5">
        <PixelIcon name="book" size="md" />
        <h2 class="font-pixel text-2xl font-bold tracking-[0.02em] text-[#1E293B]">
          {{ t('home.categoriesTitle') }}
        </h2>
      </div>

      <div
        v-if="systemStore.categories.length === 0"
        class="border-[3px] border-dashed border-[#1E293B] bg-[#FFFDF5] p-6 text-sm text-[#475569]"
      >
        {{ t('home.categoriesEmpty') }}
      </div>

      <div v-else class="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <button
          v-for="cat in systemStore.categories"
          :key="cat.id"
          type="button"
          class="gba-panel min-h-11 p-4 text-left transition-transform duration-75 hover:-translate-x-px hover:-translate-y-px"
          :class="selectedCategory === cat.slug ? 'border-[#2563EB] bg-[#DBEAFE]' : 'hover:bg-[#FEF9E7]'"
          @click="selectCategory(cat.slug)"
        >
          <div class="mb-2 flex items-center justify-between gap-2">
            <span class="gba-badge gba-badge-neutral font-mono text-xs">
              {{ cat.slug }}
            </span>
          </div>
          <h3 class="font-sans text-base font-bold text-[#1E293B]">{{ cat.name }}</h3>
          <p class="mt-1 text-xs leading-relaxed text-[#475569]">{{ cat.description }}</p>
        </button>
      </div>
    </section>

    <section class="space-y-4">
      <div class="flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <div class="flex items-center gap-2.5">
            <PixelIcon name="scroll" size="md" />
            <h2 class="font-pixel text-2xl font-bold tracking-[0.02em] text-[#1E293B]">
              {{ t('home.catalogTitle') }}
            </h2>
          </div>
          <p class="mt-0.5 text-sm text-[#475569]">{{ t('home.catalogSubtitle') }}</p>
        </div>

        <div role="tablist" class="flex flex-wrap items-center gap-2">
          <button
            type="button"
            role="tab"
            :aria-selected="activeTab === 'discover'"
            class="gba-tab"
            :class="activeTab === 'discover' ? 'gba-tab-active' : 'gba-tab-inactive'"
            @click="switchTab('discover')"
          >
            {{ t('home.tabDiscover') }}
          </button>
          <button
            v-if="authStore.isAuthenticated"
            type="button"
            role="tab"
            :aria-selected="activeTab === 'mine'"
            class="gba-tab"
            :class="activeTab === 'mine' ? 'gba-tab-active' : 'gba-tab-inactive'"
            @click="switchTab('mine')"
          >
            {{ t('home.tabMine') }}
          </button>
        </div>
      </div>

      <div class="gba-panel flex flex-col gap-3 p-4 sm:flex-row sm:items-center sm:justify-between">
        <div class="flex flex-wrap items-center gap-2">
          <button
            type="button"
            class="inline-flex min-h-11 items-center border-2 border-[#1E293B] px-3 py-1.5 font-pixel text-lg font-bold transition-colors"
            :class="selectedCategory === '' ? 'bg-[#2563EB] text-white' : 'bg-[#E7DEC0] text-[#1E293B] hover:bg-[#FFFDF5]'"
            @click="selectCategory('')"
          >
            {{ t('home.allCategories') }}
          </button>
          <button
            v-for="cat in systemStore.categories"
            :key="cat.slug"
            type="button"
            class="inline-flex min-h-11 items-center border-2 border-[#1E293B] px-3 py-1.5 font-pixel text-lg font-bold transition-colors"
            :class="selectedCategory === cat.slug ? 'bg-[#2563EB] text-white' : 'bg-[#E7DEC0] text-[#1E293B] hover:bg-[#FFFDF5]'"
            @click="selectCategory(cat.slug)"
          >
            {{ cat.name }}
          </button>
        </div>

        <form class="flex w-full gap-2 sm:w-80" @submit.prevent="loadCatalog">
          <div class="relative flex-1">
            <Search class="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-[#475569]" :stroke-width="2.25" aria-hidden="true" />
            <input
              v-model="searchInput"
              type="search"
              :placeholder="t('home.searchPlaceholder')"
              class="gba-input pl-9"
            />
          </div>
          <button
            type="submit"
            class="gba-btn gba-btn-secondary shrink-0"
          >
            {{ t('home.searchBtn') }}
          </button>
        </form>
      </div>

      <div
        v-if="noticeMessage"
        role="status"
        class="gba-alert-success px-4 py-3 text-sm font-medium"
      >
        {{ noticeMessage }}
      </div>
      <div
        v-if="quizStore.errorMessage"
        role="alert"
        class="gba-alert-error px-4 py-3 text-sm font-medium"
      >
        {{ quizStore.errorMessage }}
      </div>

      <div
        v-if="!quizStore.loading && quizStore.quizzes.length === 0"
        class="border-[3px] border-dashed border-[#1E293B] bg-[#FFFDF5] p-8 text-center text-sm text-[#475569]"
      >
        {{ activeTab === 'mine' ? t('home.emptyMine') : t('home.emptyCatalog') }}
      </div>

      <div v-else class="grid gap-4 md:grid-cols-2 lg:grid-cols-3">
        <article
          v-for="quiz in quizStore.quizzes"
          :key="quiz.id"
          class="gba-panel flex flex-col justify-between"
        >
          <div
            class="h-2 border-b-[3px] border-[#1E293B]"
            :class="quiz.status === 'published' ? 'bg-[#2563EB]' : 'bg-[#F59E0B]'"
          />

          <div class="flex flex-1 flex-col justify-between p-5">
            <div class="space-y-3">
              <div class="flex flex-wrap items-center justify-between gap-2">
                <span class="gba-badge bg-[#DBEAFE] text-[#1E3A8A]">
                  {{ quiz.categoryName }}
                </span>
                <div class="flex items-center gap-1.5">
                  <span
                    class="gba-badge"
                    :class="quiz.status === 'published' ? 'gba-badge-emerald' : 'gba-badge-gold'"
                  >
                    {{ t(`home.status.${quiz.status}`) }}
                  </span>
                  <span class="gba-badge gba-badge-neutral">
                    {{ t(`home.visibility.${quiz.visibility}`) }}
                  </span>
                </div>
              </div>

              <div>
                <h3 class="font-sans text-base font-bold text-[#1E293B]">{{ quiz.title }}</h3>
                <p class="mt-1 line-clamp-2 text-sm text-[#475569]">
                  {{ quiz.description || t('home.emptyDescription') }}
                </p>
              </div>

              <div class="flex flex-wrap items-center gap-2">
                <span class="gba-badge gba-badge-neutral">
                  <PixelIcon name="scroll" size="sm" />
                  <span>{{ t('home.questionsCountLabel', { count: quiz.questionCount }) }}</span>
                </span>
                <span class="gba-badge gba-badge-neutral">
                  {{ t('home.topicsCountLabel', { count: quiz.topicCount }) }}
                </span>
              </div>

              <div v-if="quiz.tags.length > 0" class="flex flex-wrap gap-1.5">
                <span
                  v-for="tag in quiz.tags"
                  :key="tag"
                  class="border border-[#1E293B] bg-[#FFFDF5] px-2 py-0.5 font-mono text-[11px] font-medium text-[#475569]"
                >
                  {{ tag }}
                </span>
              </div>
            </div>

            <div class="mt-5 flex flex-wrap items-center justify-between gap-2 border-t-2 border-[#E7DEC0] pt-3">
              <span v-if="!canPlaySolo" class="inline-flex items-center gap-1 text-xs font-medium text-[#78350F]">
                <Lock class="h-3.5 w-3.5 shrink-0" :stroke-width="2.25" aria-hidden="true" />
                <span>{{ soloDisabledText }}</span>
              </span>
              <div class="ml-auto flex flex-wrap items-center gap-2">
                <RouterLink
                  v-if="canPlaySolo && isPlayableQuiz(quiz)"
                  :to="`/play/${quiz.id}`"
                  class="gba-btn gba-btn-gold gba-btn-compact px-3 py-2"
                  @click="playNav"
                >
                  <Play class="h-3.5 w-3.5" :stroke-width="2.25" aria-hidden="true" />
                  <span>{{ t('home.playSoloBtn') }}</span>
                </RouterLink>
                <button
                  v-if="canHostRoom && isPlayableQuiz(quiz)"
                  type="button"
                  class="gba-btn gba-btn-primary gba-btn-compact px-3 py-2"
                  @click="playSelect(); hostModalQuiz = quiz"
                >
                  <Users class="h-3.5 w-3.5" :stroke-width="2.25" aria-hidden="true" />
                  <span>{{ t('home.hostRoomBtn') }}</span>
                </button>
                <button
                  v-if="canDuplicate(quiz)"
                  type="button"
                  :disabled="cloningId === quiz.id"
                  class="gba-btn gba-btn-secondary gba-btn-compact px-3 py-2"
                  @click="handleDuplicate(quiz)"
                >
                  <Copy class="h-3.5 w-3.5" :stroke-width="2.25" aria-hidden="true" />
                  <span>{{ cloningId === quiz.id ? t('home.duplicatingBtn') : t('home.duplicateQuizBtn') }}</span>
                </button>
                <RouterLink
                  v-if="canCreateQuiz && isOwnerOrAdmin(quiz)"
                  :to="`/quizzes/${quiz.id}/edit`"
                  class="gba-btn gba-btn-primary gba-btn-compact px-3 py-2"
                  @click="playNav"
                >
                  <Pencil class="h-3.5 w-3.5" :stroke-width="2.25" aria-hidden="true" />
                  <span>{{ t('home.editQuizBtn') }}</span>
                </RouterLink>
              </div>
            </div>
          </div>
        </article>
      </div>
    </section>

    <HostRoomModal
      :open="Boolean(hostModalQuiz)"
      :quiz="hostModalQuiz"
      @close="hostModalQuiz = null"
      @created="handleRoomCreated"
    />
  </div>
</template>
