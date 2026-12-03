<script setup lang="ts">
import { computed, onMounted, type Component } from 'vue'
import { RouterView, useRoute } from 'vue-router'
import { resolveThemeState } from '@cobham/ui-core'
import { CobhamUiProvider } from '@cobham/ui-vue'
import AppShell from '@/shared/layouts/AppShell.vue'
import AuthShell from '@/shared/layouts/AuthShell.vue'
import BuilderShell from '@/shared/layouts/BuilderShell.vue'
import ErrorShell from '@/shared/layouts/ErrorShell.vue'
import GameplayShell from '@/shared/layouts/GameplayShell.vue'
import type { RouteLayoutKind } from '@/shared/constants/routes'
import {
  QUIZ_DEFAULT_KIT,
  QUIZ_DEFAULT_PERF,
  QUIZ_DEFAULT_THEME,
  QUIZ_THEME_STORAGE_KEY,
} from '@/shared/constants/theme'
import { useAuthStore } from '@/shared/stores/authStore'
import { useSystemStore } from '@/shared/stores/systemStore'

const route = useRoute()
const authStore = useAuthStore()
const systemStore = useSystemStore()

// Pre-resolve stored preset before mounting CobhamUiProvider because it prioritizes
// an explicit defaultTheme prop over persisted localStorage state.
const initialThemeState = resolveThemeState(undefined, {
  storageKey: QUIZ_THEME_STORAGE_KEY,
  defaultKit: QUIZ_DEFAULT_KIT,
  defaultTheme: QUIZ_DEFAULT_THEME,
  defaultPerf: QUIZ_DEFAULT_PERF,
})

const LAYOUT_COMPONENTS: Record<RouteLayoutKind, Component> = {
  public: AppShell,
  dashboard: AppShell,
  admin: AppShell,
  builder: BuilderShell,
  gameplay: GameplayShell,
  auth: AuthShell,
  error: ErrorShell,
}

const activeShell = computed<Component>(() => {
  const layout = (route.meta.layout as RouteLayoutKind | undefined) ?? 'public'
  return LAYOUT_COMPONENTS[layout] ?? AppShell
})

onMounted(async () => {
  if (!systemStore.loaded) {
    await systemStore.bootstrap()
  }
  if (!authStore.initialized) {
    await authStore.initSession()
  }
})
</script>

<template>
  <CobhamUiProvider
    :default-kit="initialThemeState.kit"
    :default-theme="initialThemeState.theme"
    :default-perf="initialThemeState.perf"
    :persist="true"
    :storage-key="QUIZ_THEME_STORAGE_KEY"
    locale="vi"
  >
    <component :is="activeShell">
      <RouterView />
    </component>
  </CobhamUiProvider>
</template>
