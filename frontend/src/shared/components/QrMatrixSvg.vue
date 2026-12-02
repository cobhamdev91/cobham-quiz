<script setup lang="ts">
import { computed } from 'vue'
import { encodeQrMatrix } from '@/shared/qr/qrEncoder'

const props = withDefaults(
  defineProps<{
    value: string
    quietZone?: number
    ariaLabel?: string
  }>(),
  {
    quietZone: 2,
    ariaLabel: undefined,
  },
)

const geometry = computed(() => {
  const clean = props.value.trim()
  if (!clean) {
    return null
  }
  const { size, modules } = encodeQrMatrix(clean)
  const qz = Math.max(0, Math.floor(props.quietZone))
  const total = size + qz * 2
  const parts: string[] = []
  for (let y = 0; y < size; y++) {
    for (let x = 0; x < size; x++) {
      if (modules[y * size + x]) {
        parts.push(`M${x + qz},${y + qz}h1v1h-1z`)
      }
    }
  }
  return {
    total,
    pathData: parts.join(''),
  }
})
</script>

<template>
  <svg
    v-if="geometry"
    xmlns="http://www.w3.org/2000/svg"
    :viewBox="`0 0 ${geometry.total} ${geometry.total}`"
    shape-rendering="crispEdges"
    role="img"
    :aria-label="ariaLabel || value"
    class="h-full w-full block border-2 border-[var(--cb-px-border-steel)]"
  >
    <rect width="100%" height="100%" class="cb-qr-bg" />
    <path :d="geometry.pathData" class="cb-qr-fg" />
  </svg>
</template>

