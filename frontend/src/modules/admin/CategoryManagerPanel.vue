<script setup lang="ts">
import { reactive, ref } from 'vue'
import { Badge, Button, Card, ConfirmModal } from '@cobham/ui-vue'
import { Check, Pencil, Plus, Trash2, X } from 'lucide-vue-next'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
import { useAdminStore } from '@/shared/stores/adminStore'
import type { CategoryItem } from '@/shared/types/index'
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
const deleteTarget = ref<CategoryItem | null>(null)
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

async function confirmDeleteCategory(): Promise<void> {
  if (!deleteTarget.value) return
  const ok = await adminStore.deleteCategory(deleteTarget.value.id)
  if (ok) playNav()
  else playError()
  deleteTarget.value = null
}
</script>

<template>
  <div>
    <div class="cb-panel space-y-6 p-5 sm:p-6">
      <h2 class="text-lg font-extrabold text-[var(--cb-text)]">{{ t('admin.categories.heading') }}</h2>

      <form class="cb-panel-recessed grid gap-3 p-4 sm:grid-cols-6" @submit.prevent="handleCreate">
        <input
          v-model="form.slug"
          type="text"
          required
          :placeholder="t('admin.categories.slug')"
          :aria-label="t('admin.categories.slug')"
          class="cb-input"
        />
        <input
          v-model="form.name"
          type="text"
          required
          :placeholder="t('admin.categories.name')"
          :aria-label="t('admin.categories.name')"
          class="cb-input"
        />
        <input
          v-model="form.description"
          type="text"
          :placeholder="t('admin.categories.description')"
          :aria-label="t('admin.categories.description')"
          class="cb-input sm:col-span-2"
        />
        <input
          v-model.number="form.orderIndex"
          type="number"
          min="0"
          :placeholder="t('admin.categories.order')"
          :aria-label="t('admin.categories.order')"
          class="cb-input cb-mono"
        />
        <Button type="submit" variant="primary" class="text-xs">
          <Plus class="h-4 w-4" aria-hidden="true" />
          <span>{{ t('admin.categories.create') }}</span>
        </Button>
      </form>

      <!-- Mobile Cards (<md) -->
      <div class="space-y-3 md:hidden">
        <Card v-for="cat in adminStore.categories" :key="`mobile-cat-${cat.id}`" flush>
          <div class="space-y-2 p-4">
            <div class="flex items-center justify-between gap-2">
              <Badge variant="neutral">{{ cat.slug }}</Badge>
              <Badge :variant="cat.isActive ? 'primary' : 'neutral'">
                {{ cat.isActive ? t('admin.categories.active') : t('admin.categories.retired') }}
              </Badge>
            </div>
            <div v-if="editingId === cat.id" class="space-y-2 pt-1">
              <input
                v-model="editForm.name"
                type="text"
                required
                :aria-label="t('admin.categories.name')"
                class="cb-input text-xs"
              />
              <input
                v-model="editForm.description"
                type="text"
                :aria-label="t('admin.categories.description')"
                class="cb-input text-xs"
              />
              <input
                v-model.number="editForm.orderIndex"
                type="number"
                min="0"
                :aria-label="t('admin.categories.order')"
                class="cb-input cb-mono text-xs"
              />
              <div class="flex flex-wrap gap-2">
                <Button variant="primary" size="xs" class="min-h-9 px-3 text-xs" @click="saveEdit(cat.id)">
                  <Check class="h-3.5 w-3.5" aria-hidden="true" />
                  <span>{{ t('admin.categories.save') }}</span>
                </Button>
                <Button variant="ghost" size="xs" class="min-h-9 px-3 text-xs" @click="cancelEdit">
                  <X class="h-3.5 w-3.5" aria-hidden="true" />
                  <span>{{ t('admin.categories.cancel') }}</span>
                </Button>
              </div>
            </div>
            <template v-else>
              <p class="text-sm font-bold text-[var(--cb-text)]">{{ cat.name }}</p>
              <p class="text-xs text-[var(--cb-muted)]">{{ cat.description }}</p>
              <div class="flex flex-wrap gap-2 pt-1">
                <Button
                  :data-testid="`mobile-edit-category-${cat.id}`"
                  variant="secondary"
                  size="xs"
                  class="min-h-9 px-3 text-xs"
                  @click="startEdit(cat)"
                >
                  <Pencil class="h-3.5 w-3.5" aria-hidden="true" />
                  <span>{{ t('admin.categories.edit') }}</span>
                </Button>
                <Button variant="ghost" size="xs" class="min-h-9 px-3 text-xs" @click="handleToggleActive(cat)">
                  {{ t('admin.categories.toggleActive') }}
                </Button>
                <Button variant="danger" size="xs" class="min-h-9 px-3 text-xs" @click="deleteTarget = cat">
                  {{ t('admin.categories.delete') }}
                </Button>
              </div>
            </template>
          </div>
        </Card>
      </div>

      <!-- Desktop Table (>=md) -->
      <div class="cb-scroll hidden max-h-[540px] overflow-auto border-2 border-[var(--cb-border-steel)] bg-[var(--cb-bg-deep)] md:block">
        <table class="w-full border-collapse text-left text-sm">
          <thead class="sticky top-0 z-10 border-b-2 border-[var(--cb-border-steel)] bg-[var(--cb-bg-header)] text-xs uppercase text-[var(--cb-muted)]">
            <tr>
              <th class="px-4 py-3">{{ t('admin.categories.slug') }}</th>
              <th class="px-4 py-3">{{ t('admin.categories.name') }}</th>
              <th class="px-4 py-3">{{ t('admin.categories.order') }}</th>
              <th class="px-4 py-3">{{ t('admin.users.colStatus') }}</th>
              <th class="px-4 py-3">{{ t('admin.users.colActions') }}</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-[var(--cb-border-steel)]">
            <tr v-for="cat in adminStore.categories" :key="cat.id">
              <td class="cb-mono px-4 py-3 text-xs font-semibold text-[var(--cb-text)]">{{ cat.slug }}</td>
              <td class="px-4 py-3">
                <div v-if="editingId === cat.id" class="space-y-2">
                  <input
                    v-model="editForm.name"
                    :data-testid="`edit-category-name-${cat.id}`"
                    type="text"
                    required
                    :aria-label="t('admin.categories.name')"
                    class="cb-input text-xs"
                  />
                  <input
                    v-model="editForm.description"
                    :data-testid="`edit-category-desc-${cat.id}`"
                    type="text"
                    :aria-label="t('admin.categories.description')"
                    class="cb-input text-xs"
                  />
                </div>
                <template v-else>
                  <div class="font-bold text-[var(--cb-text)]">{{ cat.name }}</div>
                  <div class="text-xs text-[var(--cb-muted)]">{{ cat.description }}</div>
                </template>
              </td>
              <td class="cb-mono px-4 py-3 text-sm font-semibold text-[var(--cb-text)]">
                <input
                  v-if="editingId === cat.id"
                  v-model.number="editForm.orderIndex"
                  :data-testid="`edit-category-order-${cat.id}`"
                  type="number"
                  min="0"
                  :aria-label="t('admin.categories.order')"
                  class="cb-input w-24 text-xs"
                />
                <span v-else>{{ cat.orderIndex }}</span>
              </td>
              <td class="px-4 py-3">
                <Badge :variant="cat.isActive ? 'primary' : 'neutral'">
                  {{ cat.isActive ? t('admin.categories.active') : t('admin.categories.retired') }}
                </Badge>
              </td>
              <td class="px-4 py-3">
                <div class="flex flex-wrap items-center gap-2">
                  <template v-if="editingId === cat.id">
                    <Button
                      :data-testid="`save-category-${cat.id}`"
                      variant="primary"
                      size="xs"
                      class="min-h-9 px-3 text-xs"
                      @click="saveEdit(cat.id)"
                    >
                      <Check class="h-3.5 w-3.5" aria-hidden="true" />
                      <span>{{ t('admin.categories.save') }}</span>
                    </Button>
                    <Button variant="ghost" size="xs" class="min-h-9 px-3 text-xs" @click="cancelEdit">
                      <X class="h-3.5 w-3.5" aria-hidden="true" />
                      <span>{{ t('admin.categories.cancel') }}</span>
                    </Button>
                  </template>
                  <template v-else>
                    <Button
                      :data-testid="`edit-category-${cat.id}`"
                      variant="secondary"
                      size="xs"
                      class="min-h-9 px-3 text-xs"
                      @click="startEdit(cat)"
                    >
                      <Pencil class="h-3.5 w-3.5" aria-hidden="true" />
                      <span>{{ t('admin.categories.edit') }}</span>
                    </Button>
                    <Button variant="ghost" size="xs" class="min-h-9 px-3 text-xs" @click="handleToggleActive(cat)">
                      {{ t('admin.categories.toggleActive') }}
                    </Button>
                    <Button variant="danger" size="xs" class="min-h-9 px-3 text-xs" @click="deleteTarget = cat">
                      <Trash2 class="h-3.5 w-3.5" aria-hidden="true" />
                      <span>{{ t('admin.categories.delete') }}</span>
                    </Button>
                  </template>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <ConfirmModal
      :open="Boolean(deleteTarget)"
      :title="t('admin.categories.delete')"
      :message="deleteTarget ? deleteTarget.name : ''"
      :confirm-label="t('admin.categories.delete')"
      :cancel-label="t('admin.categories.cancel')"
      danger
      :loading="adminStore.mutating"
      @update:open="(val) => { if (!val) deleteTarget = null }"
      @confirm="confirmDeleteCategory"
    />
  </div>
</template>
