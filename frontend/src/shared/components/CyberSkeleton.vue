<script setup lang="ts">
withDefaults(
  defineProps<{
    rows?: number
  }>(),
  {
    rows: 3,
  },
)
</script>

<template>
  <div class="cb-panel space-y-3 p-4" aria-hidden="true">
    <div class="h-4 w-1/3 animate-pulse bg-[var(--cb-px-bg-header)]" />
    <div
      v-for="idx in rows"
      :key="idx"
      class="h-3 animate-pulse bg-[var(--cb-px-bg-hover)]"
      :class="idx === rows ? 'w-2/3' : 'w-full'"
    />
  </div>
</template>

