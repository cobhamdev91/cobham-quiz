<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { Home, Volume2, VolumeX } from 'lucide-vue-next'
import { Badge, Button, PixelIcon } from '@cobham/ui-vue'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
import { useAuthStore } from '@/shared/stores/authStore'
import { t } from '@/shared/i18n/vi'

const authStore = useAuthStore()
const { isMuted, toggleMute } = useRetroSfx()

const identityLabel = computed(() => authStore.user?.username || authStore.user?.guestName || '')
</script>

<template>
  <div
    data-testid="gameplay-shell"
    class="cb-stage flex min-h-screen flex-col text-[var(--cb-text)] md:h-screen md:overflow-hidden"
  >
    <a
      href="#main-content"
      class="sr-only focus:not-sr-only focus:fixed focus:left-3 focus:top-3 focus:z-50 cb-btn cb-btn-info"
    >
      {{ t('nav.skipToMain') }}
    </a>

    <header class="flex h-12 shrink-0 items-center justify-between gap-3 border-b-2 border-[var(--cb-border-steel)] bg-[var(--cb-bg-panel)] px-4">
      <div class="flex items-center gap-3">
        <RouterLink
          to="/"
          class="cb-btn cb-btn-ghost min-h-9 px-2.5 text-xs"
          :aria-label="t('common.backHome')"
        >
          <Home class="h-4 w-4" aria-hidden="true" />
          <span class="hidden sm:inline">{{ t('common.backHome') }}</span>
        </RouterLink>
        <div class="flex items-center gap-1.5 font-extrabold text-[var(--cb-text)]">
          <PixelIcon name="bolt" :size="16" />
          <span class="text-xs sm:text-sm">{{ t('app.name') }}</span>
        </div>
      </div>

      <div class="flex items-center gap-2">
        <Badge v-if="identityLabel" variant="info">{{ identityLabel }}</Badge>
        <Button
          data-testid="sfx-toggle"
          :variant="isMuted ? 'ghost' : 'warn'"
          size="sm"
          :aria-pressed="!isMuted"
          :aria-label="isMuted ? t('nav.soundOff') : t('nav.soundOn')"
          :data-sfx-state="isMuted ? 'muted' : 'active'"
          class="h-9 min-h-9 px-2.5 text-xs"
          @click="toggleMute"
        >
          <VolumeX v-if="isMuted" class="h-4 w-4" aria-hidden="true" />
          <Volume2 v-else class="h-4 w-4" aria-hidden="true" />
          <span class="cb-mono hidden sm:inline">{{ t('nav.soundShort') }}</span>
        </Button>
      </div>
    </header>

    <main id="main-content" class="cb-scroll min-h-0 w-full flex-1 md:overflow-y-auto">
      <div class="mx-auto w-full max-w-5xl px-4 py-5 sm:px-6">
        <slot />
      </div>
    </main>
  </div>
</template>
