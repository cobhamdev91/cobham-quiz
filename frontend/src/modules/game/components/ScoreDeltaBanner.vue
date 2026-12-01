<script setup lang="ts">
import { computed } from 'vue'
import PixelIcon from '@/shared/components/PixelIcon.vue'
import { t } from '@/shared/i18n/vi'
import type { ScoreDelta } from '@/shared/types/api'

const props = withDefaults(
  defineProps<{
    pointsAwarded: number
    breakdown?: ScoreDelta[]
  }>(),
  {
    breakdown: () => [],
  },
)

const headline = computed(() => {
  if (props.pointsAwarded > 0) {
    return t('game.score.deltaPositive', { points: props.pointsAwarded })
  }
  if (props.pointsAwarded < 0) {
    return t('game.score.deltaNegative', { points: props.pointsAwarded })
  }
  return t('game.score.deltaZero')
})
</script>

<template>
  <div
    data-test="score-delta-banner"
    class="flex flex-wrap items-center justify-between gap-3 border-[2.5px] border-[#1E293B] px-4 py-2.5"
    :class="
      pointsAwarded > 0
        ? 'bg-[#DCFCE7] text-[#14532D]'
        : pointsAwarded < 0
          ? 'bg-[#FEE2E2] text-[#991B1B]'
          : 'bg-[#E7DEC0] text-[#1E293B]'
    "
  >
    <div class="flex items-center gap-2 font-pixel text-xl font-extrabold tracking-[0.02em]">
      <PixelIcon :name="pointsAwarded > 0 ? 'coin' : 'star'" size="sm" />
      <span>{{ headline }}</span>
    </div>

    <div v-if="breakdown && breakdown.length > 0" class="flex flex-wrap items-center gap-1.5">
      <span
        v-for="(item, idx) in breakdown"
        :key="`${item.component}-${idx}`"
        class="border border-[#1E293B] bg-[#FFFDF5] px-2 py-0.5 font-mono text-[11px] font-bold text-[#1E293B]"
      >
        {{ t(`game.score.component.${item.component}`) }} {{ item.delta >= 0 ? `+${item.delta}` : item.delta }}
      </span>
    </div>
  </div>
</template>

