<script setup lang="ts">
import { Shield } from 'lucide-vue-next'
import { t } from '@/shared/i18n/vi'
</script>

<template>
  <section class="mx-auto max-w-6xl px-4 py-8 sm:px-6">
    <div class="rounded-2xl border border-slate-200 bg-white p-6">
      <div class="flex items-center gap-3">
        <Shield class="h-6 w-6 text-teal-700" aria-hidden="true" />
        <div>
          <h1 class="text-xl font-bold text-slate-900">{{ t('admin.title') }}</h1>
          <p class="text-sm text-slate-600">{{ t('admin.subtitle') }}</p>
        </div>
      </div>
    </div>
  </section>
</template>
