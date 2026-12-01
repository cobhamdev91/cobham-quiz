<script setup lang="ts">
import { reactive, ref } from 'vue'
import { Check, Pencil, Plus, Trash2, X } from 'lucide-vue-next'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
import { useAdminStore } from '@/shared/stores/adminStore'
import type { CategoryItem } from '@/shared/types/api'
import { t } from '@/shared/i18n/vi'

const adminStore = useAdminStore()
const { playSuccess, playError, playNav } = useRetroSfx()

const form = reactive({
  slug: '',
  name: '',
  description: '',
  orderIndex: 10,
  isActive: true,
})

const editingId = ref<string | null>(null)
const editForm = reactive({
  name: '',
  description: '',
  orderIndex: 0,
})

async function handleCreate(): Promise<void> {
  const ok = await adminStore.createCategory({
    slug: form.slug.trim().toLowerCase(),
    name: form.name.trim(),
    description: form.description.trim(),
    orderIndex: Number(form.orderIndex) || 0,
    isActive: form.isActive,
  })
  if (ok) {
    playSuccess()
    form.slug = ''
    form.name = ''
    form.description = ''
    form.orderIndex = 10
  } else {
    playError()
  }
}

function startEdit(cat: CategoryItem): void {
  playNav()
  editingId.value = cat.id
  editForm.name = cat.name
  editForm.description = cat.description
  editForm.orderIndex = cat.orderIndex
}

function cancelEdit(): void {
  editingId.value = null
}

async function saveEdit(catId: string): Promise<void> {
  const ok = await adminStore.updateCategory(catId, {
    name: editForm.name.trim(),
    description: editForm.description.trim(),
    orderIndex: Number(editForm.orderIndex) || 0,
  })
  if (ok) {
    playSuccess()
    editingId.value = null
  } else {
    playError()
  }
}

async function handleToggleActive(cat: CategoryItem): Promise<void> {
  await adminStore.updateCategory(cat.id, { isActive: !(cat.isActive ?? true) })
}
</script>

<template>
  <div class="gba-panel space-y-6 p-6">
    <h2 class="font-pixel text-2xl font-bold tracking-[0.02em] text-[#1E293B]">{{ t('admin.categories.heading') }}</h2>

    <form class="gba-panel-muted grid gap-3 p-4 sm:grid-cols-6" @submit.prevent="handleCreate">
      <input
        v-model="form.slug"
        type="text"
        required
        :placeholder="t('admin.categories.slug')"
        :aria-label="t('admin.categories.slug')"
        class="gba-input"
      />
      <input
        v-model="form.name"
        type="text"
        required
        :placeholder="t('admin.categories.name')"
        :aria-label="t('admin.categories.name')"
        class="gba-input"
      />
      <input
        v-model="form.description"
        type="text"
        :placeholder="t('admin.categories.description')"
        :aria-label="t('admin.categories.description')"
        class="gba-input sm:col-span-2"
      />
      <input
        v-model.number="form.orderIndex"
        type="number"
        min="0"
        :placeholder="t('admin.categories.order')"
        :aria-label="t('admin.categories.order')"
        class="gba-input"
      />
      <button
        type="submit"
        class="gba-btn gba-btn-primary px-4"
      >
        <Plus class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
        <span>{{ t('admin.categories.create') }}</span>
      </button>
    </form>

    <div class="gba-table-wrap">
      <table class="gba-table">
        <thead>
          <tr>
            <th class="px-4 py-3">{{ t('admin.categories.slug') }}</th>
            <th class="px-4 py-3">{{ t('admin.categories.name') }}</th>
            <th class="px-4 py-3">{{ t('admin.categories.order') }}</th>
            <th class="px-4 py-3">{{ t('admin.users.colStatus') }}</th>
            <th class="px-4 py-3">{{ t('admin.users.colActions') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="cat in adminStore.categories" :key="cat.id">
            <td class="px-4 py-3 font-mono text-xs font-semibold text-[#1E293B]">{{ cat.slug }}</td>
            <td class="px-4 py-3">
              <div v-if="editingId === cat.id" class="space-y-2">
                <input
                  v-model="editForm.name"
                  :data-testid="`edit-category-name-${cat.id}`"
                  type="text"
                  required
                  :aria-label="t('admin.categories.name')"
                  class="gba-input text-xs"
                />
                <input
                  v-model="editForm.description"
                  :data-testid="`edit-category-desc-${cat.id}`"
                  type="text"
                  :aria-label="t('admin.categories.description')"
                  class="gba-input text-xs"
                />
              </div>
              <template v-else>
                <div class="font-bold text-[#1E293B]">{{ cat.name }}</div>
                <div class="text-xs text-[#475569]">{{ cat.description }}</div>
              </template>
            </td>
            <td class="px-4 py-3 font-mono text-sm font-semibold text-[#1E293B]">
              <input
                v-if="editingId === cat.id"
                v-model.number="editForm.orderIndex"
                :data-testid="`edit-category-order-${cat.id}`"
                type="number"
                min="0"
                :aria-label="t('admin.categories.order')"
                class="gba-input w-24 text-xs"
              />
              <span v-else>{{ cat.orderIndex }}</span>
            </td>
            <td class="px-4 py-3">
              <span
                class="gba-badge"
                :class="cat.isActive ? 'gba-badge-emerald' : 'gba-badge-neutral'"
              >
                {{ cat.isActive ? t('admin.categories.active') : t('admin.categories.retired') }}
              </span>
            </td>
            <td class="px-4 py-3">
              <div class="flex flex-wrap items-center gap-2">
                <template v-if="editingId === cat.id">
                  <button
                    :data-testid="`save-category-${cat.id}`"
                    type="button"
                    class="gba-btn gba-btn-emerald gba-btn-compact px-3 py-1.5"
                    @click="saveEdit(cat.id)"
                  >
                    <Check class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
                    <span>{{ t('admin.categories.save') }}</span>
                  </button>
                  <button
                    type="button"
                    class="gba-btn gba-btn-secondary gba-btn-compact px-3 py-1.5"
                    @click="cancelEdit"
                  >
                    <X class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
                    <span>{{ t('admin.categories.cancel') }}</span>
                  </button>
                </template>
                <template v-else>
                  <button
                    :data-testid="`edit-category-${cat.id}`"
                    type="button"
                    class="gba-btn gba-btn-secondary gba-btn-compact px-3 py-1.5"
                    @click="startEdit(cat)"
                  >
                    <Pencil class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
                    <span>{{ t('admin.categories.edit') }}</span>
                  </button>
                  <button
                    type="button"
                    class="gba-btn gba-btn-ghost gba-btn-compact px-3 py-1.5"
                    @click="handleToggleActive(cat)"
                  >
                    {{ t('admin.categories.toggleActive') }}
                  </button>
                  <button
                    type="button"
                    class="gba-btn gba-btn-danger gba-btn-compact px-3 py-1.5"
                    @click="adminStore.deleteCategory(cat.id)"
                  >
                    <Trash2 class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
                    <span>{{ t('admin.categories.delete') }}</span>
                  </button>
                </template>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>
