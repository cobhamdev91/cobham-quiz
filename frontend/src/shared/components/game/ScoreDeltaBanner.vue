<script setup lang="ts">
import { computed } from 'vue'
import { Badge, PixelIcon } from '@cobham/ui-vue'
import { t } from '@/shared/i18n/vi'
import type { ScoreDelta } from '@/shared/types/index'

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
    class="flex flex-wrap items-center justify-between gap-3 px-4 py-2.5"
    :class="
      pointsAwarded > 0
        ? 'cb-alert cb-alert-success'
        : pointsAwarded < 0
          ? 'cb-alert cb-alert-danger'
          : 'cb-panel-recessed text-[var(--cb-muted)]'
    "
  >
    <div class="cb-mono flex items-center gap-2 text-lg font-extrabold tracking-wide">
      <PixelIcon :name="pointsAwarded > 0 ? 'coin' : 'star'" :size="16" />
      <span>{{ headline }}</span>
    </div>

    <div v-if="breakdown && breakdown.length > 0" class="flex flex-wrap items-center gap-1.5">
      <Badge
        v-for="(item, idx) in breakdown"
        :key="`${item.component}-${idx}`"
        variant="neutral"
        class="text-[11px]"
      >
        {{ t(`game.score.component.${item.component}`) }} {{ item.delta >= 0 ? `+${item.delta}` : item.delta }}
      </Badge>
    </div>
  </div>
</template>

