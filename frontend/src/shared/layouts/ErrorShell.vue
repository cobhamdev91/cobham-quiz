<script setup lang="ts">
import { RouterLink } from 'vue-router'
import { ArrowLeft, Volume2, VolumeX } from 'lucide-vue-next'
import { Button, PixelIcon } from '@cobham/ui-vue'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
import { ROUTE_PATHS } from '@/shared/constants/routes'
import { t } from '@/shared/i18n/vi'

const { isMuted, toggleMute } = useRetroSfx()
</script>

<template>
  <div data-testid="error-shell" class="cb-stage flex min-h-screen flex-col justify-between p-4 text-[var(--cb-text)]">
    <a
      href="#main-content"
      class="sr-only focus:not-sr-only focus:fixed focus:left-3 focus:top-3 focus:z-50 cb-btn cb-btn-info"
    >
      {{ t('nav.skipToMain') }}
    </a>

    <header class="mx-auto flex h-12 w-full max-w-3xl items-center justify-between">
      <RouterLink :to="ROUTE_PATHS.HOME" class="cb-btn cb-btn-ghost min-h-9 px-3 text-xs">
        <ArrowLeft class="h-4 w-4" aria-hidden="true" />
        <span>{{ t('common.backHome') }}</span>
      </RouterLink>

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
        <span class="cb-mono">{{ t('nav.soundShort') }}</span>
      </Button>
    </header>

    <main id="main-content" class="mx-auto my-auto w-full max-w-2xl py-8">
      <slot />
    </main>

    <footer class="flex items-center justify-center gap-2 py-2 text-center text-xs text-[var(--cb-dim)]">
      <PixelIcon name="shield" :size="16" />
      <span>{{ t('app.name') }}</span>
    </footer>
  </div>
</template>
