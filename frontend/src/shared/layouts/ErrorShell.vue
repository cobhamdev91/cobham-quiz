<script setup lang="ts">
import { RouterLink } from 'vue-router'
import { ArrowLeft, Volume2, VolumeX } from 'lucide-vue-next'
import PixelIcon from '@/shared/components/PixelIcon.vue'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
import { ROUTE_PATHS } from '@/shared/constants/routes'
import { t } from '@/shared/i18n/vi'

const { isMuted, toggleMute } = useRetroSfx()
</script>

<template>
  <div data-testid="error-shell" class="cb-bg-grid flex min-h-screen flex-col justify-between p-4 text-[var(--cb-px-text)]">
    <a
      href="#main-content"
      class="sr-only focus:not-sr-only focus:fixed focus:left-3 focus:top-3 focus:z-50 cb-btn cb-btn-cyan"
    >
      {{ t('nav.skipToMain') }}
    </a>

    <header class="mx-auto flex h-12 w-full max-w-3xl items-center justify-between">
      <RouterLink :to="ROUTE_PATHS.HOME" class="cb-btn cb-btn-ghost min-h-9 px-3 text-xs">
        <ArrowLeft class="h-4 w-4" aria-hidden="true" />
        <span>{{ t('common.backHome') }}</span>
      </RouterLink>

      <button
        type="button"
        data-testid="sfx-toggle"
        :aria-pressed="!isMuted"
        :aria-label="isMuted ? t('nav.soundOff') : t('nav.soundOn')"
        :data-sfx-state="isMuted ? 'muted' : 'active'"
        class="cb-btn h-9 min-h-9 px-2.5 text-xs"
        :class="isMuted ? 'cb-btn-ghost' : 'cb-btn-amber'"
        @click="toggleMute"
      >
        <VolumeX v-if="isMuted" class="h-4 w-4" aria-hidden="true" />
        <Volume2 v-else class="h-4 w-4" aria-hidden="true" />
        <span class="cb-hud">{{ t('nav.soundShort') }}</span>
      </button>
    </header>

    <main id="main-content" class="mx-auto my-auto w-full max-w-2xl py-8">
      <slot />
    </main>

    <footer class="flex items-center justify-center gap-2 py-2 text-center text-xs text-[var(--cb-px-dim)]">
      <PixelIcon name="shield" size="sm" />
      <span>{{ t('app.name') }}</span>
    </footer>
  </div>
</template>

