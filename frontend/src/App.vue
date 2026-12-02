<script setup lang="ts">
import { computed, onMounted, type Component } from 'vue'
import { RouterView, useRoute } from 'vue-router'
import AppShell from '@/shared/layouts/AppShell.vue'
import AuthShell from '@/shared/layouts/AuthShell.vue'
import BuilderShell from '@/shared/layouts/BuilderShell.vue'
import ErrorShell from '@/shared/layouts/ErrorShell.vue'
import GameplayShell from '@/shared/layouts/GameplayShell.vue'
import type { RouteLayoutKind } from '@/shared/constants/routes'
import { useAuthStore } from '@/shared/stores/authStore'
import { useSystemStore } from '@/shared/stores/systemStore'

const route = useRoute()
const authStore = useAuthStore()
const systemStore = useSystemStore()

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
  <component :is="activeShell">
    <RouterView />
  </component>
</template>
