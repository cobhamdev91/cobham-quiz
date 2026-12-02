<script setup lang="ts">
import { RouterLink } from 'vue-router'
import { t } from '@/shared/i18n/vi'
</script>

<template>
  <section class="cb-panel mx-auto max-w-lg space-y-4 p-8 text-center">
    <span class="cb-badge cb-badge-crimson">{{ t('notFound.code') }}</span>
    <h1 class="text-2xl font-extrabold text-[var(--cb-px-text)]">{{ t('notFound.title') }}</h1>
    <p class="text-sm text-[var(--cb-px-muted)]">{{ t('notFound.subtitle') }}</p>
    <RouterLink to="/" class="cb-btn cb-btn-cyan">
      {{ t('common.backHome') }}
    </RouterLink>
  </section>
</template>

