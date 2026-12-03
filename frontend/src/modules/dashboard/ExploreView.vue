<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Alert, Button, EmptyState, Input, PixelIcon, Skeleton } from '@cobham/ui-vue'
import { LayoutGrid, List, Search } from 'lucide-vue-next'
import QuizCard from '@/shared/components/QuizCard.vue'
import HostRoomModal from '@/shared/components/room/HostRoomModal.vue'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
import { useQuizPermissions } from '@/shared/composables/useQuizPermissions'
import { useQuizStore } from '@/shared/stores/quizStore'
import { useSystemStore } from '@/shared/stores/systemStore'
import { t } from '@/shared/i18n/vi'
import type { QuizSummary } from '@/shared/types/index'

type SortKey = 'newest' | 'questions' | 'alpha'

const route = useRoute()
const router = useRouter()
const systemStore = useSystemStore()
const quizStore = useQuizStore()
const { playSelect, playSuccess, playError } = useRetroSfx()
const {
  canCreateQuiz,
  canHostRoom,
  canPlaySolo,
  soloDisabledNotice,
  canEditQuiz,
  canDuplicateQuiz,
  isPlayableQuiz,
} = useQuizPermissions()

const selectedCategory = ref(typeof route.query.category === 'string' ? route.query.category : '')
const searchInput = ref(typeof route.query.search === 'string' ? route.query.search : '')
const sortBy = ref<SortKey>('newest')
const layoutMode = ref<'grid' | 'list'>('grid')
const cloningId = ref<string | null>(null)
const hostModalQuiz = ref<QuizSummary | null>(null)

const sortedQuizzes = computed(() => {
  const list = [...quizStore.quizzes]
  if (sortBy.value === 'questions') {
    return list.sort((a, b) => b.questionCount - a.questionCount)
  }
  if (sortBy.value === 'alpha') {
    return list.sort((a, b) => a.title.localeCompare(b.title, 'vi'))
  }
  return list.sort((a, b) => Date.parse(b.updatedAt) - Date.parse(a.updatedAt))
})

async function loadCatalog(): Promise<void> {
  try {
    await quizStore.fetchQuizzes({
      category: selectedCategory.value || undefined,
      search: searchInput.value.trim() || undefined,
    })
  } catch {
    // Error handled inside quizStore.errorMessage
  }
}

function selectCategory(slug: string): void {
  playSelect()
  selectedCategory.value = selectedCategory.value === slug ? '' : slug
  void router.replace({
    query: {
      ...(selectedCategory.value ? { category: selectedCategory.value } : {}),
      ...(searchInput.value.trim() ? { search: searchInput.value.trim() } : {}),
    },
  })
  void loadCatalog()
}

function submitSearch(): void {
  playSelect()
  void router.replace({
    query: {
      ...(selectedCategory.value ? { category: selectedCategory.value } : {}),
      ...(searchInput.value.trim() ? { search: searchInput.value.trim() } : {}),
    },
  })
  void loadCatalog()
}

async function handleDuplicate(quiz: QuizSummary): Promise<void> {
  cloningId.value = quiz.id
  try {
    const cloned = await quizStore.duplicateQuiz(quiz.id)
    playSuccess()
    await router.push(`/quizzes/${cloned.id}/edit`)
  } catch {
    playError()
  } finally {
    cloningId.value = null
  }
}

async function handleRoomCreated(code: string): Promise<void> {
  hostModalQuiz.value = null
  await router.push(`/rooms/${encodeURIComponent(code)}`)
}

watch(
  () => route.query.category,
  (cat) => {
    const normalized = typeof cat === 'string' ? cat : ''
    if (normalized !== selectedCategory.value) {
      selectedCategory.value = normalized
      void loadCatalog()
    }
  },
)

onMounted(() => {
  void loadCatalog()
})
</script>

<template>
  <div class="space-y-6">
    <section class="cb-dialog flex flex-wrap items-center justify-between gap-4 p-5">
      <div class="space-y-1">
        <div class="flex items-center gap-2.5">
          <PixelIcon name="book" :size="24" />
          <h1 class="text-xl font-extrabold tracking-tight text-[var(--cb-text)] sm:text-2xl">
            {{ t('explore.title') }}
          </h1>
        </div>
        <p class="text-xs leading-relaxed text-[var(--cb-muted)]">{{ t('explore.subtitle') }}</p>
      </div>

      <div class="flex items-center gap-2">
        <label for="explore-sort" class="sr-only">{{ t('explore.sortLabel') }}</label>
        <select id="explore-sort" v-model="sortBy" data-testid="sort-select" class="cb-select w-auto min-w-44 text-xs font-bold">
          <option value="newest">{{ t('explore.sortNewest') }}</option>
          <option value="questions">{{ t('explore.sortQuestions') }}</option>
          <option value="alpha">{{ t('explore.sortAlpha') }}</option>
        </select>

        <Button
          data-testid="view-grid-btn"
          :aria-label="t('explore.viewGrid')"
          :aria-pressed="layoutMode === 'grid'"
          :variant="layoutMode === 'grid' ? 'info' : 'ghost'"
          class="min-h-10 min-w-10 px-2.5"
          @click="layoutMode = 'grid'"
        >
          <LayoutGrid class="h-4 w-4" aria-hidden="true" />
        </Button>
        <Button
          data-testid="view-list-btn"
          :aria-label="t('explore.viewList')"
          :aria-pressed="layoutMode === 'list'"
          :variant="layoutMode === 'list' ? 'info' : 'ghost'"
          class="min-h-10 min-w-10 px-2.5"
          @click="layoutMode = 'list'"
        >
          <List class="h-4 w-4" aria-hidden="true" />
        </Button>
      </div>
    </section>

    <section class="cb-panel space-y-4 p-4">
      <form class="flex flex-wrap gap-2" @submit.prevent="submitSearch">
        <div class="relative min-w-0 flex-1">
          <Search class="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--cb-muted)]" aria-hidden="true" />
          <Input
            v-model="searchInput"
            type="search"
            :placeholder="t('explore.searchPlaceholder')"
            class="pl-9"
          />
        </div>
        <Button type="submit" variant="info" class="shrink-0">
          {{ t('home.searchBtn') }}
        </Button>
      </form>

      <div class="flex flex-wrap gap-2">
        <button
          type="button"
          class="cb-tab text-xs"
          :class="selectedCategory === '' ? 'cb-tab-active' : ''"
          @click="selectCategory('')"
        >
          {{ t('explore.allCategories') }}
        </button>
        <button
          v-for="cat in systemStore.categories"
          :key="cat.slug"
          type="button"
          class="cb-tab text-xs"
          :class="selectedCategory === cat.slug ? 'cb-tab-active' : ''"
          @click="selectCategory(cat.slug)"
        >
          {{ cat.name }}
        </button>
      </div>
    </section>

    <Alert v-if="!canPlaySolo" tone="warn" class="text-xs font-semibold">
      {{ soloDisabledNotice }}
    </Alert>

    <Alert v-if="quizStore.errorMessage" tone="danger" class="text-sm font-medium">
      {{ quizStore.errorMessage }}
    </Alert>

    <div v-if="quizStore.loading" class="grid gap-4 md:grid-cols-2 lg:grid-cols-3">
      <div v-for="idx in 6" :key="idx" class="cb-panel space-y-3 p-4">
        <Skeleton width="35%" height="1rem" />
        <Skeleton width="88%" height="0.75rem" />
        <Skeleton width="72%" height="0.75rem" />
      </div>
    </div>

    <EmptyState
      v-else-if="sortedQuizzes.length === 0"
      :title="t('explore.emptyTitle')"
      :description="t('explore.emptyDesc')"
      icon="scroll"
    />

    <div
      v-else
      :class="layoutMode === 'list' ? 'space-y-3' : 'grid gap-4 md:grid-cols-2 lg:grid-cols-3'"
    >
      <QuizCard
        v-for="quiz in sortedQuizzes"
        :key="quiz.id"
        :quiz="quiz"
        :layout="layoutMode"
        :can-play="canPlaySolo && isPlayableQuiz(quiz)"
        :can-host="canHostRoom && isPlayableQuiz(quiz)"
        :can-edit="canCreateQuiz && canEditQuiz(quiz)"
        :can-duplicate="canDuplicateQuiz(quiz)"
        :cloning="cloningId === quiz.id"
        @host="playSelect(); hostModalQuiz = $event"
        @duplicate="handleDuplicate"
      />
    </div>

    <HostRoomModal
      :open="Boolean(hostModalQuiz)"
      :quiz="hostModalQuiz"
      @close="hostModalQuiz = null"
      @created="handleRoomCreated"
    />
  </div>
</template>
