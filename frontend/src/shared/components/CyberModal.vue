<script setup lang="ts">
import { computed } from 'vue'
import { X } from 'lucide-vue-next'
import {
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogOverlay,
  DialogPortal,
  DialogRoot,
  DialogTitle,
} from 'reka-ui'
import { t } from '@/shared/i18n/vi'

const props = withDefaults(
  defineProps<{
    open: boolean
    title: string
    description?: string
    maxWidth?: 'sm' | 'md' | 'lg' | 'xl'
    closeLabel?: string
  }>(),
  {
    description: undefined,
    maxWidth: 'md',
    closeLabel: undefined,
  },
)

const emit = defineEmits<{
  'update:open': [value: boolean]
}>()

const WIDTH_CLASS_MAP: Record<NonNullable<typeof props.maxWidth>, string> = {
  sm: 'max-w-sm',
  md: 'max-w-lg',
  lg: 'max-w-2xl',
  xl: 'max-w-4xl',
}

const widthClass = computed(() => WIDTH_CLASS_MAP[props.maxWidth])
const resolvedCloseLabel = computed(() => props.closeLabel ?? t('common.close'))
</script>

<template>
  <DialogRoot :open="open" @update:open="(val) => emit('update:open', val)">
    <DialogPortal>
      <DialogOverlay class="cb-modal-overlay fixed inset-0 z-50" />
      <DialogContent
        class="cb-dialog fixed left-1/2 top-1/2 z-50 w-[calc(100vw-2rem)] -translate-x-1/2 -translate-y-1/2 p-5 sm:p-6"
        :class="widthClass"
      >
        <div class="mb-4 flex items-start justify-between gap-3 border-b-2 border-[var(--cb-px-border-steel)] pb-3">
          <div class="min-w-0 flex-1 space-y-1">
            <DialogTitle class="text-base font-extrabold tracking-tight text-[var(--cb-px-text)] sm:text-lg">
              {{ title }}
            </DialogTitle>
            <DialogDescription
              :class="description ? 'text-xs leading-relaxed text-[var(--cb-px-muted)]' : 'sr-only'"
            >
              {{ description || title }}
            </DialogDescription>
          </div>

          <DialogClose as-child>
            <button
              type="button"
              data-testid="modal-close"
              :aria-label="resolvedCloseLabel"
              class="cb-btn cb-btn-ghost min-h-10 min-w-10 shrink-0 px-2"
            >
              <X class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
            </button>
          </DialogClose>
        </div>

        <div class="max-h-[75vh] overflow-y-auto pr-0.5">
          <slot />
        </div>

        <div
          v-if="$slots.footer"
          class="mt-5 flex flex-wrap items-center justify-end gap-2.5 border-t-2 border-[var(--cb-px-border-steel)] pt-3"
        >
          <slot name="footer" />
        </div>
      </DialogContent>
    </DialogPortal>
  </DialogRoot>
</template>

<style scoped>
.cb-modal-overlay {
  background-color: rgba(4, 7, 14, 0.82);
}
</style>

