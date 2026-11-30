<script setup lang="ts">
import { reactive } from 'vue'
import { Plus, Trash2 } from 'lucide-vue-next'
import { useAdminStore } from '@/shared/stores/adminStore'
import type { CategoryItem } from '@/shared/types/api'
import { t } from '@/shared/i18n/vi'

const adminStore = useAdminStore()

const form = reactive({
  slug: '',
  name: '',
  description: '',
  orderIndex: 10,
  isActive: true,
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
    form.slug = ''
    form.name = ''
    form.description = ''
  }
}

async function handleToggleActive(cat: CategoryItem): Promise<void> {
  await adminStore.updateCategory(cat.id, { isActive: !(cat.isActive ?? true) })
}
</script>

<template>
  <div class="space-y-6 rounded-2xl border border-slate-200 bg-white p-6">
    <h2 class="text-lg font-bold text-slate-900">{{ t('admin.categories.heading') }}</h2>

    <form class="grid gap-3 sm:grid-cols-5" @submit.prevent="handleCreate">
      <input
        v-model="form.slug"
        type="text"
        required
        :placeholder="t('admin.categories.slug')"
        :aria-label="t('admin.categories.slug')"
        class="min-h-11 rounded-xl border border-slate-300 px-3 text-sm"
      />
      <input
        v-model="form.name"
        type="text"
        required
        :placeholder="t('admin.categories.name')"
        :aria-label="t('admin.categories.name')"
        class="min-h-11 rounded-xl border border-slate-300 px-3 text-sm"
      />
      <input
        v-model="form.description"
        type="text"
        :placeholder="t('admin.categories.description')"
        :aria-label="t('admin.categories.description')"
        class="min-h-11 rounded-xl border border-slate-300 px-3 text-sm sm:col-span-2"
      />
      <button
        type="submit"
        class="inline-flex min-h-11 items-center justify-center gap-2 rounded-xl bg-teal-700 px-4 text-sm font-semibold text-white hover:bg-teal-800"
      >
        <Plus class="h-4 w-4" aria-hidden="true" />
        <span>{{ t('admin.categories.create') }}</span>
      </button>
    </form>

    <div class="overflow-x-auto rounded-xl border border-slate-200">
      <table class="w-full text-left text-sm">
        <thead class="bg-slate-50 text-xs font-semibold uppercase text-slate-600">
          <tr>
            <th class="px-4 py-3">{{ t('admin.categories.slug') }}</th>
            <th class="px-4 py-3">{{ t('admin.categories.name') }}</th>
            <th class="px-4 py-3">{{ t('admin.categories.order') }}</th>
            <th class="px-4 py-3">{{ t('admin.users.colStatus') }}</th>
            <th class="px-4 py-3">{{ t('admin.users.colActions') }}</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-slate-100">
          <tr v-for="cat in adminStore.categories" :key="cat.id">
            <td class="px-4 py-3 font-mono text-xs text-slate-700">{{ cat.slug }}</td>
            <td class="px-4 py-3">
              <div class="font-semibold text-slate-900">{{ cat.name }}</div>
              <div class="text-xs text-slate-500">{{ cat.description }}</div>
            </td>
            <td class="px-4 py-3 text-slate-700">{{ cat.orderIndex }}</td>
            <td class="px-4 py-3">
              <span
                class="inline-flex rounded-full px-2.5 py-0.5 text-xs font-semibold"
                :class="cat.isActive ? 'bg-emerald-50 text-emerald-800' : 'bg-slate-100 text-slate-600'"
              >
                {{ cat.isActive ? t('admin.categories.active') : t('admin.categories.retired') }}
              </span>
            </td>
            <td class="px-4 py-3">
              <div class="flex items-center gap-2">
                <button
                  type="button"
                  class="min-h-9 rounded-lg border border-slate-300 px-3 text-xs font-medium text-slate-700 hover:bg-slate-50"
                  @click="handleToggleActive(cat)"
                >
                  {{ t('admin.categories.toggleActive') }}
                </button>
                <button
                  type="button"
                  class="inline-flex min-h-9 items-center gap-1 rounded-lg border border-red-200 bg-red-50 px-3 text-xs font-medium text-red-700 hover:bg-red-100"
                  @click="adminStore.deleteCategory(cat.id)"
                >
                  <Trash2 class="h-3.5 w-3.5" aria-hidden="true" />
                  <span>{{ t('admin.categories.delete') }}</span>
                </button>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>

