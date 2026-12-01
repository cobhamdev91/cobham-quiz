<script setup lang="ts">
import { ref } from 'vue'
import { useRouter, RouterLink } from 'vue-router'
import { Lock, ShieldAlert } from 'lucide-vue-next'
import PixelIcon from '@/shared/components/PixelIcon.vue'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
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
      await router.push(`/rooms/${res.room.room.code}`)
      return
    } catch {
      playError()
      await router.push(`/rooms/${encodeURIComponent(code)}`)
      return
    }
  }
  playSuccess()
  await router.push('/')
}
</script>

<template>
  <section class="mx-auto max-w-md px-4 py-10 sm:py-14">
    <div class="gba-dialog p-6 sm:p-8">
      <div class="mb-6 flex items-center gap-3">
        <div
          class="flex h-12 w-12 shrink-0 items-center justify-center border-[3px] border-[#1E293B] bg-[#F59E0B] text-[#1E293B] shadow-[2px_2px_0_#1E293B]"
        >
          <PixelIcon name="bolt" size="md" />
        </div>
        <div>
          <h1 class="font-pixel text-2xl font-bold tracking-[0.02em] text-[#1E293B]">
            {{ t('auth.guestTitle') }}
          </h1>
          <p class="text-sm text-[#475569]">{{ t('auth.guestSubtitle') }}</p>
        </div>
      </div>

      <div
        v-if="!systemStore.capabilities.allowGuestJoin"
        class="gba-alert-warn p-4 text-sm"
      >
        <div class="mb-1.5 flex items-center gap-2 font-bold">
          <Lock class="h-4 w-4 text-[#78350F]" :stroke-width="2.25" aria-hidden="true" />
          <span>{{ t('auth.guestDisabledTitle') }}</span>
        </div>
        <p>{{ t('auth.guestDisabledBody') }}</p>
        <div class="mt-4">
          <RouterLink to="/login" class="gba-btn gba-btn-primary" @click="playNav">
            {{ t('auth.goLogin') }}
          </RouterLink>
        </div>
      </div>

      <template v-else>
        <div
          v-if="authStore.errorMessage"
          role="alert"
          class="gba-alert-error mb-5 flex items-start gap-2.5 p-3.5 text-sm font-medium"
        >
          <ShieldAlert class="mt-0.5 h-4 w-4 shrink-0 text-[#DC2626]" :stroke-width="2.25" aria-hidden="true" />
          <span>{{ authStore.errorMessage }}</span>
        </div>

        <form class="space-y-4" @submit.prevent="handleSubmit">
          <div>
            <label for="guest-nickname" class="mb-1.5 block text-sm font-semibold text-[#1E293B]">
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
              class="gba-input"
            />
          </div>

          <div>
            <label for="guest-room-code" class="mb-1.5 block text-sm font-semibold text-[#1E293B]">
              {{ t('auth.roomCodeLabel') }}
            </label>
            <input
              id="guest-room-code"
              v-model="roomCode"
              name="roomCode"
              type="text"
              maxlength="12"
              :placeholder="t('auth.roomCodePlaceholder')"
              class="gba-input uppercase placeholder:normal-case"
            />
          </div>

          <button
            type="submit"
            :disabled="authStore.loading"
            class="gba-btn gba-btn-gold w-full text-lg"
          >
            {{ authStore.loading ? t('auth.guestLoading') : t('auth.guestSubmit') }}
          </button>
        </form>
      </template>
    </div>
  </section>
</template>
