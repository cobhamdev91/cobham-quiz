<script setup lang="ts">
import { ref } from 'vue'
import { useRouter, RouterLink } from 'vue-router'
import { Lock, ShieldAlert } from 'lucide-vue-next'
import PixelIcon from '@/shared/components/PixelIcon.vue'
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
    <div class="mb-6 flex items-center gap-3 border-b-2 border-[var(--cb-px-border-steel)] pb-4">
      <div class="flex h-12 w-12 shrink-0 items-center justify-center border-2 border-[var(--cb-px-amber-border)] bg-[var(--cb-px-amber-bg)]">
        <PixelIcon name="bolt" size="md" />
      </div>
      <div class="min-w-0">
        <h1 class="text-xl font-extrabold tracking-tight text-[var(--cb-px-text)]">
          {{ t('auth.guestTitle') }}
        </h1>
        <p class="mt-0.5 text-xs leading-relaxed text-[var(--cb-px-muted)]">
          {{ t('auth.guestSubtitle') }}
        </p>
      </div>
    </div>

    <div v-if="!systemStore.capabilities.allowGuestJoin" class="cb-alert-warn p-4 text-sm">
      <div class="mb-1.5 flex items-center gap-2 font-bold">
        <Lock class="h-4 w-4 text-[var(--cb-px-amber)]" :stroke-width="2.25" aria-hidden="true" />
        <span>{{ t('auth.guestDisabledTitle') }}</span>
      </div>
      <p class="text-xs leading-relaxed">{{ t('auth.guestDisabledBody') }}</p>
      <div class="mt-4">
        <RouterLink to="/login" class="cb-btn cb-btn-primary" @click="playNav">
          {{ t('auth.goLogin') }}
        </RouterLink>
      </div>
    </div>

    <template v-else>
      <div
        v-if="authStore.errorMessage"
        role="alert"
        class="cb-alert-error mb-5 flex items-start gap-2.5 p-3.5 text-sm font-medium"
      >
        <ShieldAlert class="mt-0.5 h-4 w-4 shrink-0 text-[var(--cb-px-crimson)]" :stroke-width="2.25" aria-hidden="true" />
        <span>{{ authStore.errorMessage }}</span>
      </div>

      <form class="space-y-4" @submit.prevent="handleSubmit">
        <div>
          <label for="guest-nickname" class="mb-1.5 block text-xs font-bold uppercase tracking-wide text-[var(--cb-px-muted)]">
            {{ t('auth.nicknameLabel') }}
          </label>
          <input
            id="guest-nickname"
            v-model="nickname"
            name="nickname"
            type="text"
            minlength="2"
            maxlength="32"
            required
            :placeholder="t('auth.nicknamePlaceholder')"
            class="cb-input"
          />
        </div>

        <div>
          <label for="guest-room-code" class="mb-1.5 block text-xs font-bold uppercase tracking-wide text-[var(--cb-px-muted)]">
            {{ t('auth.roomCodeLabel') }}
          </label>
          <input
            id="guest-room-code"
            v-model="roomCode"
            name="roomCode"
            type="text"
            maxlength="12"
            :placeholder="t('auth.roomCodePlaceholder')"
            class="cb-input cb-hud uppercase placeholder:font-sans placeholder:normal-case"
          />
        </div>

        <button
          type="submit"
          :disabled="authStore.loading"
          class="cb-btn cb-btn-amber min-h-11 w-full text-sm font-extrabold"
        >
          {{ authStore.loading ? t('auth.guestLoading') : t('auth.guestSubmit') }}
        </button>
      </form>
    </template>
  </section>
</template>
