<script setup lang="ts">
import { computed } from 'vue'
import { PIXEL_ICON_SPRITES, type PixelIconName } from './pixelIcons'

export type PixelIconSize = 'sm' | 'md' | 'lg'

const SIZE_MAP: Record<PixelIconSize, number> = {
  sm: 16,
  md: 24,
  lg: 32,
}

const props = withDefaults(
  defineProps<{
    /** Sprite identifier within the 16x16 GBA pixel icon catalog. */
    name: PixelIconName
    /** Integer size preset mapped strictly to 16, 24, or 32px for crisp edges. */
    size?: PixelIconSize
    /** Hides purely decorative icons from assistive technologies when true. */
    decorative?: boolean
  }>(),
  {
    size: 'md',
    decorative: true,
  },
)

const pxSize = computed(() => SIZE_MAP[props.size])
const rects = computed(() => PIXEL_ICON_SPRITES[props.name])
</script>

<template>
  <svg
    viewBox="0 0 16 16"
    :width="pxSize"
    :height="pxSize"
    shape-rendering="crispEdges"
    fill="none"
    xmlns="http://www.w3.org/2000/svg"
    :aria-hidden="decorative ? 'true' : undefined"
    class="inline-block shrink-0 select-none"
  >
    <rect
      v-for="(pixel, idx) in rects"
      :key="idx"
      :x="pixel.x"
      :y="pixel.y"
      :width="pixel.w"
      :height="pixel.h"
      :fill="pixel.fill ?? 'currentColor'"
      :opacity="pixel.opacity"
    />
  </svg>
</template>
