<script setup lang="ts">
import { ref } from 'vue'
import { useRouter, RouterLink } from 'vue-router'
import { Alert, Button, Input, PixelIcon } from '@cobham/ui-vue'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
import { buildRoomPath } from '@/shared/constants/routes'
import { useAuthStore } from '@/shared/stores/authStore'
import { useRoomStore } from '@/shared/stores/roomStore'
import { useSystemStore } from '@/shared/stores/systemStore'
import { t } from '@/shared/i18n/vi'

const authStore = useAuthStore()
const roomStore = useRoomStore()
const systemStore = useSystemStore()
const router = useRouter()
const { playSuccess, playError, playNav } = useRetroSfx()

const nickname = ref('')
const roomCode = ref('')

async function handleSubmit(): Promise<void> {
  const code = roomCode.value.trim().toUpperCase()
  const nick = nickname.value.trim()
  const ok = await authStore.guestJoin(nick, code)
  if (!ok) {
    playError()
    return
  }
  if (code) {
    try {
      const res = await roomStore.joinRoom({ code, nickname: nick })
      playSuccess()
      await router.push(buildRoomPath(res.room.room.code))
      return
    } catch {
      playError()
      await router.push(buildRoomPath(code))
      return
    }
  }
  playSuccess()
  await router.push('/')
}
</script>

<template>
  <section class="cb-dialog p-6 sm:p-7">
    <div class="mb-6 flex items-center gap-3 border-b-2 border-[var(--cb-border-steel)] pb-4">
      <div class="flex h-12 w-12 shrink-0 items-center justify-center border-2 border-[var(--cb-warn-border)] bg-[var(--cb-warn-bg)]">
        <PixelIcon name="bolt" :size="24" />
      </div>
      <div class="min-w-0">
        <h1 class="text-xl font-extrabold tracking-tight text-[var(--cb-text)]">
          {{ t('auth.guestTitle') }}
        </h1>
        <p class="mt-0.5 text-xs leading-relaxed text-[var(--cb-muted)]">
          {{ t('auth.guestSubtitle') }}
        </p>
      </div>
    </div>

    <Alert v-if="!systemStore.capabilities.allowGuestJoin" tone="warn" :title="t('auth.guestDisabledTitle')">
      <p class="text-xs leading-relaxed">{{ t('auth.guestDisabledBody') }}</p>
      <div class="mt-4">
        <RouterLink to="/login" class="cb-btn cb-btn-primary" @click="playNav">
          {{ t('auth.goLogin') }}
        </RouterLink>
      </div>
    </Alert>

    <template v-else>
      <Alert v-if="authStore.errorMessage" tone="danger" class="mb-5 text-sm font-medium">
        {{ authStore.errorMessage }}
      </Alert>

      <form class="space-y-4" @submit.prevent="handleSubmit">
        <div>
          <label for="guest-nickname" class="mb-1.5 block text-xs font-bold uppercase tracking-wide text-[var(--cb-muted)]">
            {{ t('auth.nicknameLabel') }}
          </label>
          <Input
            id="guest-nickname"
            v-model="nickname"
            name="nickname"
            type="text"
            minlength="2"
            maxlength="32"
            required
            :placeholder="t('auth.nicknamePlaceholder')"
          />
        </div>

        <div>
          <label for="guest-room-code" class="mb-1.5 block text-xs font-bold uppercase tracking-wide text-[var(--cb-muted)]">
            {{ t('auth.roomCodeLabel') }}
          </label>
          <Input
            id="guest-room-code"
            v-model="roomCode"
            name="roomCode"
            type="text"
            maxlength="12"
            mono
            :placeholder="t('auth.roomCodePlaceholder')"
            class="uppercase placeholder:font-sans placeholder:normal-case"
          />
        </div>

        <Button
          type="submit"
          variant="warn"
          block
          :disabled="authStore.loading"
          class="min-h-11 text-sm font-extrabold"
        >
          {{ authStore.loading ? t('auth.guestLoading') : t('auth.guestSubmit') }}
        </Button>
      </form>
    </template>
  </section>
</template>
