<script setup lang="ts">
import { t } from '@/shared/i18n/vi'
</script>

<template>
  <div
    data-testid="builder-shell"
    class="cb-bg-grid flex min-h-screen flex-col text-[var(--cb-px-text)] lg:h-screen lg:overflow-hidden"
  >
    <a
      href="#main-content"
      class="sr-only focus:not-sr-only focus:fixed focus:left-3 focus:top-3 focus:z-50 cb-btn cb-btn-cyan"
    >
      {{ t('nav.skipToMain') }}
    </a>

    <main id="main-content" class="flex min-h-0 flex-1 flex-col lg:overflow-hidden">
      <slot />
    </main>
  </div>
</template>

