<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter, RouterLink } from 'vue-router'
import {
  AlertTriangle,
  BookOpen,
  Compass,
  Copy,
  FileJson,
  Layers,
  Lock,
  Pencil,
  Plus,
  Search,
  Shield,
  Sparkles,
  Users,
  Wifi,
} from 'lucide-vue-next'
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

const activeTab = ref<'discover' | 'mine'>('discover')
const selectedCategory = ref('')
const searchInput = ref('')
const cloningId = ref<string | null>(null)
const noticeMessage = ref<string | null>(null)

const showForbiddenBanner = computed(() => route.query.error === 'forbidden')
const canCreateQuiz = computed(() => authStore.isAdmin || authStore.hasCapability('can_create_quiz'))
const canPlaySolo = computed(
  () => systemStore.capabilities.allowAnonymousSolo || authStore.hasCapability('can_play_public_solo'),
)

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
  selectedCategory.value = selectedCategory.value === slug ? '' : slug
  void loadCatalog()
}

function switchTab(tab: 'discover' | 'mine'): void {
  if (tab === 'mine' && !authStore.isAuthenticated) {
    return
  }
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
    await router.push(`/quizzes/${cloned.id}/edit`)
  } catch {
    // Formatted error displays via quizStore.errorMessage
  } finally {
    cloningId.value = null
  }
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
      class="flex items-center gap-2.5 rounded-xl border border-amber-300 bg-amber-50 px-4 py-3 text-sm text-amber-900"
    >
      <Lock class="h-4 w-4 shrink-0 text-amber-700" aria-hidden="true" />
      <span>{{ t('home.forbiddenBanner') }}</span>
    </div>

    <section class="rounded-2xl border border-teal-200 bg-gradient-to-br from-teal-50 via-white to-amber-50/40 p-6 sm:p-10">
      <div class="flex flex-col gap-6 lg:flex-row lg:items-center lg:justify-between">
        <div class="max-w-2xl space-y-4">
          <span class="inline-flex items-center gap-1.5 rounded-full border border-teal-200 bg-white px-3 py-1 text-xs font-semibold text-teal-800">
            <Sparkles class="h-3.5 w-3.5 text-teal-600" aria-hidden="true" />
            <span>{{ t('home.heroBadge') }}</span>
          </span>
          <h1 class="text-2xl font-bold tracking-tight text-slate-900 sm:text-3xl">
            {{ t('home.heroTitle') }}
          </h1>
          <p class="text-base leading-relaxed text-slate-700">
            {{ t('home.heroDesc') }}
          </p>
          <div class="flex flex-wrap items-center gap-3 pt-1">
            <RouterLink
              v-if="canCreateQuiz"
              to="/quizzes/new"
              class="inline-flex min-h-11 items-center gap-2 rounded-xl bg-teal-700 px-5 py-2.5 text-sm font-semibold text-white transition-colors hover:bg-teal-800"
            >
              <Plus class="h-4 w-4" aria-hidden="true" />
              <span>{{ t('home.createQuizBtn') }}</span>
            </RouterLink>
            <RouterLink
              v-if="canCreateQuiz"
              to="/quizzes/new?import=1"
              class="inline-flex min-h-11 items-center gap-2 rounded-xl border border-slate-300 bg-white px-4 py-2.5 text-sm font-semibold text-slate-800 transition-colors hover:bg-slate-50"
            >
              <FileJson class="h-4 w-4 text-teal-700" aria-hidden="true" />
              <span>{{ t('builder.importExportBtn') }}</span>
            </RouterLink>
            <RouterLink
              v-if="systemStore.capabilities.allowGuestJoin && !authStore.isAuthenticated"
              to="/guest"
              class="inline-flex min-h-11 items-center gap-2 rounded-xl bg-teal-700 px-5 py-2.5 text-sm font-semibold text-white transition-colors hover:bg-teal-800"
            >
              <Users class="h-4 w-4" aria-hidden="true" />
              <span>{{ t('home.joinRoomBtn') }}</span>
            </RouterLink>
            <RouterLink
              v-if="authStore.isAdmin"
              to="/admin"
              class="inline-flex min-h-11 items-center gap-2 rounded-xl border border-slate-300 bg-white px-5 py-2.5 text-sm font-semibold text-slate-800 transition-colors hover:bg-slate-50"
            >
              <Shield class="h-4 w-4 text-teal-700" aria-hidden="true" />
              <span>{{ t('home.adminPanelBtn') }}</span>
            </RouterLink>
          </div>
        </div>

        <div
          v-if="systemStore.networkInfo"
          class="w-full max-w-sm rounded-xl border border-slate-200 bg-white p-4 text-sm shadow-2xs"
        >
          <div class="flex items-center gap-2 font-semibold text-slate-900">
            <Wifi class="h-4 w-4 text-teal-700" aria-hidden="true" />
            <span>
              {{
                systemStore.networkInfo.networkMode === 'public'
                  ? t('home.networkBadgePublic')
                  : t('home.networkBadgeLan')
              }}
            </span>
          </div>
          <p
            v-if="systemStore.networkInfo.joinBaseUrl"
            class="mt-2 truncate rounded-lg bg-slate-100 px-3 py-1.5 font-mono text-xs text-slate-700"
          >
            {{ systemStore.networkInfo.joinBaseUrl }}
          </p>
          <p
            v-if="systemStore.networkInfo.needsHostIpConfirmation"
            class="mt-2 flex items-start gap-2 rounded-lg bg-amber-50 p-2.5 text-xs text-amber-900"
          >
            <AlertTriangle class="mt-0.5 h-3.5 w-3.5 shrink-0 text-amber-600" aria-hidden="true" />
            <span>{{ t('home.networkHostWarning') }}</span>
          </p>
        </div>
      </div>
    </section>

    <section class="space-y-4">
      <div class="flex items-center gap-2">
        <Compass class="h-5 w-5 text-teal-700" aria-hidden="true" />
        <h2 class="text-lg font-bold text-slate-900">{{ t('home.categoriesTitle') }}</h2>
      </div>

      <div
        v-if="systemStore.categories.length === 0"
        class="rounded-xl border border-dashed border-slate-300 bg-white p-6 text-sm text-slate-600"
      >
        {{ t('home.categoriesEmpty') }}
      </div>

      <div v-else class="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <button
          v-for="cat in systemStore.categories"
          :key="cat.id"
          type="button"
          class="rounded-xl border bg-white p-4 text-left transition-colors"
          :class="selectedCategory === cat.slug ? 'border-teal-600 ring-2 ring-teal-100' : 'border-slate-200 hover:border-teal-400'"
          @click="selectCategory(cat.slug)"
        >
          <div class="mb-2 flex items-center justify-between gap-2">
            <span class="rounded-md bg-teal-50 px-2 py-0.5 font-mono text-xs font-medium text-teal-800">
              {{ cat.slug }}
            </span>
          </div>
          <h3 class="font-semibold text-slate-900">{{ cat.name }}</h3>
          <p class="mt-1 text-xs leading-relaxed text-slate-600">{{ cat.description }}</p>
        </button>
      </div>
    </section>

    <section class="space-y-4">
      <div class="flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <div class="flex items-center gap-2">
            <BookOpen class="h-5 w-5 text-teal-700" aria-hidden="true" />
            <h2 class="text-lg font-bold text-slate-900">{{ t('home.catalogTitle') }}</h2>
          </div>
          <p class="mt-0.5 text-sm text-slate-600">{{ t('home.catalogSubtitle') }}</p>
        </div>

        <div class="flex flex-wrap items-center gap-2">
          <button
            type="button"
            class="min-h-10 rounded-xl px-4 py-2 text-sm font-semibold transition-colors"
            :class="activeTab === 'discover' ? 'bg-teal-700 text-white' : 'border border-slate-300 bg-white text-slate-700 hover:bg-slate-50'"
            @click="switchTab('discover')"
          >
            {{ t('home.tabDiscover') }}
          </button>
          <button
            v-if="authStore.isAuthenticated"
            type="button"
            class="min-h-10 rounded-xl px-4 py-2 text-sm font-semibold transition-colors"
            :class="activeTab === 'mine' ? 'bg-teal-700 text-white' : 'border border-slate-300 bg-white text-slate-700 hover:bg-slate-50'"
            @click="switchTab('mine')"
          >
            {{ t('home.tabMine') }}
          </button>
        </div>
      </div>

      <div class="flex flex-col gap-3 rounded-2xl border border-slate-200 bg-white p-4 sm:flex-row sm:items-center sm:justify-between">
        <div class="flex flex-wrap items-center gap-2">
          <button
            type="button"
            class="min-h-9 rounded-lg px-3 py-1.5 text-xs font-semibold transition-colors"
            :class="selectedCategory === '' ? 'bg-teal-100 text-teal-900' : 'bg-slate-100 text-slate-700 hover:bg-slate-200'"
            @click="selectCategory('')"
          >
            {{ t('home.allCategories') }}
          </button>
          <button
            v-for="cat in systemStore.categories"
            :key="cat.slug"
            type="button"
            class="min-h-9 rounded-lg px-3 py-1.5 text-xs font-semibold transition-colors"
            :class="selectedCategory === cat.slug ? 'bg-teal-100 text-teal-900' : 'bg-slate-100 text-slate-700 hover:bg-slate-200'"
            @click="selectCategory(cat.slug)"
          >
            {{ cat.name }}
          </button>
        </div>

        <form class="flex w-full gap-2 sm:w-80" @submit.prevent="loadCatalog">
          <div class="relative flex-1">
            <Search class="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-slate-400" aria-hidden="true" />
            <input
              v-model="searchInput"
              type="search"
              :placeholder="t('home.searchPlaceholder')"
              class="min-h-10 w-full rounded-xl border border-slate-300 bg-white pl-9 pr-3 text-sm text-slate-900 focus:border-teal-600 focus:outline-none focus:ring-2 focus:ring-teal-100"
            />
          </div>
          <button
            type="submit"
            class="min-h-10 rounded-xl border border-slate-300 bg-slate-50 px-3.5 text-sm font-semibold text-slate-800 hover:bg-slate-100"
          >
            {{ t('home.searchBtn') }}
          </button>
        </form>
      </div>

      <div
        v-if="noticeMessage"
        role="status"
        class="rounded-xl border border-teal-200 bg-teal-50 px-4 py-3 text-sm text-teal-900"
      >
        {{ noticeMessage }}
      </div>
      <div
        v-if="quizStore.errorMessage"
        role="alert"
        class="rounded-xl border border-rose-200 bg-rose-50 px-4 py-3 text-sm text-rose-900"
      >
        {{ quizStore.errorMessage }}
      </div>

      <div
        v-if="!quizStore.loading && quizStore.quizzes.length === 0"
        class="rounded-2xl border border-dashed border-slate-300 bg-white p-8 text-center text-sm text-slate-600"
      >
        {{ activeTab === 'mine' ? t('home.emptyMine') : t('home.emptyCatalog') }}
      </div>

      <div v-else class="grid gap-4 md:grid-cols-2 lg:grid-cols-3">
        <article
          v-for="quiz in quizStore.quizzes"
          :key="quiz.id"
          class="flex flex-col justify-between rounded-2xl border border-slate-200 bg-white p-5 transition-colors hover:border-teal-300"
        >
          <div class="space-y-3">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <span class="rounded-md bg-teal-50 px-2.5 py-0.5 text-xs font-semibold text-teal-800">
                {{ quiz.categoryName }}
              </span>
              <div class="flex items-center gap-1.5">
                <span
                  class="rounded-md px-2 py-0.5 text-xs font-medium"
                  :class="quiz.status === 'published' ? 'bg-emerald-50 text-emerald-800' : 'bg-amber-50 text-amber-800'"
                >
                  {{ t(`home.status.${quiz.status}`) }}
                </span>
                <span class="rounded-md bg-slate-100 px-2 py-0.5 text-xs text-slate-700">
                  {{ t(`home.visibility.${quiz.visibility}`) }}
                </span>
              </div>
            </div>

            <div>
              <h3 class="text-base font-bold text-slate-900">{{ quiz.title }}</h3>
              <p class="mt-1 line-clamp-2 text-sm text-slate-600">
                {{ quiz.description || t('home.emptyDescription') }}
              </p>
            </div>

            <div class="flex flex-wrap items-center gap-2 text-xs text-slate-600">
              <span class="inline-flex items-center gap-1 rounded-md bg-slate-50 px-2 py-1 font-medium">
                <Layers class="h-3.5 w-3.5 text-teal-700" aria-hidden="true" />
                {{ t('home.questionsCountLabel', { count: quiz.questionCount }) }}
              </span>
              <span class="rounded-md bg-slate-50 px-2 py-1 font-medium">
                {{ t('home.topicsCountLabel', { count: quiz.topicCount }) }}
              </span>
            </div>

            <div v-if="quiz.tags.length > 0" class="flex flex-wrap gap-1.5">
              <span
                v-for="tag in quiz.tags"
                :key="tag"
                class="rounded-md border border-slate-200 px-2 py-0.5 font-mono text-[11px] text-slate-600"
              >
                {{ tag }}
              </span>
            </div>
          </div>

          <div class="mt-5 flex flex-wrap items-center justify-between gap-2 border-t border-slate-100 pt-3">
            <span v-if="!canPlaySolo" class="inline-flex items-center gap-1 text-xs text-amber-800">
              <Lock class="h-3.5 w-3.5" aria-hidden="true" />
              <span>{{ t('home.anonymousSoloDisabled') }}</span>
            </span>
            <div class="ml-auto flex flex-wrap items-center gap-2">
              <button
                v-if="canDuplicate(quiz)"
                type="button"
                :disabled="cloningId === quiz.id"
                class="inline-flex min-h-9 items-center gap-1.5 rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs font-semibold text-slate-800 hover:bg-slate-50 disabled:opacity-50"
                @click="handleDuplicate(quiz)"
              >
                <Copy class="h-3.5 w-3.5" aria-hidden="true" />
                <span>{{ cloningId === quiz.id ? t('home.duplicatingBtn') : t('home.duplicateQuizBtn') }}</span>
              </button>
              <RouterLink
                v-if="canCreateQuiz && isOwnerOrAdmin(quiz)"
                :to="`/quizzes/${quiz.id}/edit`"
                class="inline-flex min-h-9 items-center gap-1.5 rounded-lg bg-teal-700 px-3 py-1.5 text-xs font-semibold text-white hover:bg-teal-800"
              >
                <Pencil class="h-3.5 w-3.5" aria-hidden="true" />
                <span>{{ t('home.editQuizBtn') }}</span>
              </RouterLink>
            </div>
          </div>
        </article>
      </div>
    </section>
  </div>
</template>
