<script setup lang="ts">
import PixelIcon from '@/shared/components/PixelIcon.vue'
import type { PixelIconName } from '@/shared/components/pixelIcons'

withDefaults(
  defineProps<{
    title: string
    subtitle?: string
    icon?: PixelIconName
  }>(),
  {
    subtitle: undefined,
    icon: 'scroll',
  },
)
</script>

<template>
  <div class="cb-panel flex flex-col items-center justify-center gap-3 px-6 py-10 text-center">
    <PixelIcon :name="icon" size="lg" />
    <div class="space-y-1">
      <p class="text-base font-bold text-[var(--cb-px-text)]">{{ title }}</p>
      <p v-if="subtitle" class="max-w-md text-xs leading-relaxed text-[var(--cb-px-muted)]">
        {{ subtitle }}
      </p>
    </div>
    <div v-if="$slots.actions" class="mt-2 flex flex-wrap justify-center gap-2.5">
      <slot name="actions" />
    </div>
  </div>
</template>

