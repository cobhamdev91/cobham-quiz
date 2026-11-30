<script setup lang="ts">
import { computed } from 'vue'
import { useRoute, RouterLink } from 'vue-router'
import {
  BookOpen,
  Compass,
  Layers,
  Lock,
  Play,
  Shield,
  Sparkles,
  Users,
  Wifi,
  AlertTriangle,
} from 'lucide-vue-next'
import { useAuthStore } from '@/shared/stores/authStore'
import { useSystemStore } from '@/shared/stores/systemStore'
import { t } from '@/shared/i18n/vi'

const authStore = useAuthStore()
const systemStore = useSystemStore()
const route = useRoute()

const showForbiddenBanner = computed(() => route.query.error === 'forbidden')
const canPlaySolo = computed(
  () => systemStore.capabilities.allowAnonymousSolo || authStore.hasCapability('can_play_public_solo'),
)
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
        <article
          v-for="cat in systemStore.categories"
          :key="cat.id"
          class="rounded-xl border border-slate-200 bg-white p-4 transition-colors hover:border-teal-400"
        >
          <div class="mb-2 flex items-center justify-between gap-2">
            <span class="rounded-md bg-teal-50 px-2 py-0.5 font-mono text-xs font-medium text-teal-800">
              {{ cat.slug }}
            </span>
          </div>
          <h3 class="font-semibold text-slate-900">{{ cat.name }}</h3>
          <p class="mt-1 text-xs leading-relaxed text-slate-600">{{ cat.description }}</p>
        </article>
      </div>
    </section>

    <section class="space-y-4">
      <div class="flex items-center gap-2">
        <BookOpen class="h-5 w-5 text-teal-700" aria-hidden="true" />
        <h2 class="text-lg font-bold text-slate-900">{{ t('home.starterTitle') }}</h2>
      </div>

      <div class="rounded-2xl border border-slate-200 bg-white p-6">
        <div class="flex flex-col gap-5 lg:flex-row lg:items-center lg:justify-between">
          <div class="space-y-2">
            <span class="inline-flex items-center rounded-md bg-amber-50 px-2.5 py-1 text-xs font-semibold text-amber-800">
              {{ t('home.starterBadge') }}
            </span>
            <h3 class="text-lg font-bold text-slate-900">{{ t('home.starterCourseTitle') }}</h3>
            <p class="max-w-2xl text-sm text-slate-600">{{ t('home.starterCourseDesc') }}</p>
            <p class="text-xs font-medium text-teal-800">{{ t('home.starterTopicsLabel') }}</p>
          </div>

          <div class="flex flex-wrap gap-3">
            <span
              v-if="!canPlaySolo"
              class="inline-flex min-h-11 items-center gap-2 rounded-xl border border-amber-200 bg-amber-50 px-4 py-2 text-xs font-medium text-amber-900"
            >
              <Lock class="h-4 w-4" aria-hidden="true" />
              <span>{{ t('home.anonymousSoloDisabled') }}</span>
            </span>
            <span
              v-else
              class="inline-flex min-h-11 items-center gap-2 rounded-xl border border-teal-200 bg-teal-50 px-4 py-2 text-xs font-semibold text-teal-900"
            >
              <Play class="h-4 w-4 text-teal-700" aria-hidden="true" />
              <span>{{ t('home.starterSoloLabel') }}</span>
            </span>

            <span
              v-if="authStore.hasCapability('can_create_quiz')"
              class="inline-flex min-h-11 items-center gap-2 rounded-xl border border-slate-200 bg-slate-50 px-4 py-2 text-xs font-semibold text-slate-800"
            >
              <Layers class="h-4 w-4 text-slate-700" aria-hidden="true" />
              <span>{{ t('home.starterBuilderLabel') }}</span>
            </span>
          </div>
        </div>
      </div>
    </section>
  </div>
</template>

