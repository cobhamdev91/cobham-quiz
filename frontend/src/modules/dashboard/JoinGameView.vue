<script setup lang="ts">
import { ref } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import { Alert, Button, Input, PixelIcon } from '@cobham/ui-vue'
import { ArrowRight, KeyRound, Radio } from 'lucide-vue-next'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
import { buildRoomPath, ROUTE_PATHS } from '@/shared/constants/routes'
import { t } from '@/shared/i18n/vi'

const router = useRouter()
const { playNav, playError } = useRetroSfx()

const roomCode = ref('')
const validationError = ref<string | null>(null)

async function handleJoinSubmit(): Promise<void> {
  validationError.value = null
  const normalized = roomCode.value.trim().toUpperCase()
  if (normalized.length < 4) {
    playError()
    validationError.value = t('join.codeRequired')
    return
  }
  playNav()
  await router.push(buildRoomPath(normalized))
}
</script>

<template>
  <section class="cb-dialog mx-auto max-w-md space-y-5 p-6 sm:p-7">
    <div class="flex items-center gap-3 border-b-2 border-[var(--cb-border-steel)] pb-4">
      <div class="flex h-12 w-12 shrink-0 items-center justify-center border-2 border-[var(--cb-warn-border)] bg-[var(--cb-warn-bg)]">
        <PixelIcon name="bolt" :size="24" />
      </div>
      <div>
        <h1 class="text-xl font-extrabold text-[var(--cb-text)]">{{ t('join.title') }}</h1>
        <p class="mt-0.5 text-xs leading-relaxed text-[var(--cb-muted)]">{{ t('join.subtitle') }}</p>
      </div>
    </div>

    <Alert v-if="validationError" tone="danger" class="text-xs font-semibold">
      {{ validationError }}
    </Alert>

    <form class="space-y-4" @submit.prevent="handleJoinSubmit">
      <div>
        <label for="join-room-code" class="mb-1.5 block text-xs font-bold uppercase tracking-wide text-[var(--cb-muted)]">
          {{ t('join.codeLabel') }}
        </label>
        <Input
          id="join-room-code"
          v-model="roomCode"
          data-testid="join-code-input"
          type="text"
          maxlength="12"
          mono
          :placeholder="t('join.codePlaceholder')"
          class="text-center text-lg font-extrabold uppercase tracking-[0.16em]"
        />
      </div>

      <Button type="submit" variant="warn" block class="min-h-11 text-sm font-extrabold">
        <KeyRound class="h-4 w-4" aria-hidden="true" />
        <span>{{ t('join.submitBtn') }}</span>
        <ArrowRight class="h-4 w-4" aria-hidden="true" />
      </Button>
    </form>

    <div class="border-t-2 border-[var(--cb-border-steel)] pt-4">
      <RouterLink :to="ROUTE_PATHS.ROOM_DIRECTORY" class="cb-btn cb-btn-ghost min-h-10 w-full text-xs">
        <Radio class="h-4 w-4 text-[var(--cb-info-solid)]" aria-hidden="true" />
        <span>{{ t('join.openDirectoryBtn') }}</span>
      </RouterLink>
    </div>
  </section>
</template>
