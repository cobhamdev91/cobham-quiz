<script setup lang="ts">
import { RouterLink } from 'vue-router'
import { Badge } from '@cobham/ui-vue'
import { t } from '@/shared/i18n/vi'
</script>

<template>
  <section class="cb-panel mx-auto max-w-lg space-y-4 p-8 text-center">
    <Badge variant="danger">{{ t('notFound.code') }}</Badge>
    <h1 class="text-2xl font-extrabold text-[var(--cb-text)]">{{ t('notFound.title') }}</h1>
    <p class="text-sm text-[var(--cb-muted)]">{{ t('notFound.subtitle') }}</p>
    <RouterLink to="/" class="cb-btn cb-btn-info">
      {{ t('common.backHome') }}
    </RouterLink>
  </section>
</template>

