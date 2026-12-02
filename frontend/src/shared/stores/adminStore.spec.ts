import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { apiClient, ApiError } from '@/shared/api/client'
import { createDefaultAccessPolicy, mapAccessPolicyToWire } from '@/shared/types/api'
import { useAdminStore } from './adminStore'
import { useSystemStore } from './systemStore'
import { t } from '@/shared/i18n/vi'

describe('useAdminStore', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.restoreAllMocks()
  })

  it('loads and saves access policy while syncing systemStore capabilities', async () => {
    const wireInitial = mapAccessPolicyToWire({
      ...createDefaultAccessPolicy(),
      allowWanRooms: false,
    })
    const wireUpdated = mapAccessPolicyToWire({
      ...createDefaultAccessPolicy(),
      registrationMode: 'approval',
      allowAnonymousSolo: false,
      allowWanRooms: true,
    })

    vi.spyOn(apiClient, 'get').mockResolvedValueOnce({ access_policy: wireInitial })
    vi.spyOn(apiClient, 'patch').mockResolvedValueOnce({ access_policy: wireUpdated })

    const adminStore = useAdminStore()
    const systemStore = useSystemStore()

    await adminStore.loadSettings()
    expect(adminStore.policy.allowWanRooms).toBe(false)
    expect(systemStore.capabilities.allowWanRooms).toBe(false)

    const saved = await adminStore.savePolicy({
      ...adminStore.policy,
      registrationMode: 'approval',
      allowWanRooms: true,
    })
    expect(saved).toBe(true)
    expect(adminStore.successMessage).toBe(t('admin.policy.saved'))
    expect(systemStore.capabilities.allowWanRooms).toBe(true)
  })

  it('handles user CRUD and surfaces localized API errors cleanly', async () => {
    const getSpy = vi.spyOn(apiClient, 'get').mockResolvedValueOnce({
      users: [{ id: 'u1', email: 'a@b.c', username: 'alpha', role: 'player', status: 'active' }],
      total: 1,
    })
    vi.spyOn(apiClient, 'patch').mockResolvedValueOnce({
      user: { id: 'u1', email: 'a@b.c', username: 'alpha', role: 'creator', status: 'active' },
    })
    vi.spyOn(apiClient, 'post').mockRejectedValueOnce(new ApiError(409, 'ERR_USERNAME_TAKEN'))

    const adminStore = useAdminStore()
    await adminStore.fetchUsers({ search: 'alpha', role: 'player' })
    expect(getSpy).toHaveBeenCalledWith('/admin/users?search=alpha&role=player')
    expect(adminStore.users).toHaveLength(1)

    const patched = await adminStore.updateUser('u1', { role: 'creator' })
    expect(patched).toBe(true)
    expect(adminStore.users[0]?.role).toBe('creator')

    const created = await adminStore.createUser({
      email: 'dup@b.c',
      username: 'alpha',
      password: 'Password123!',
      role: 'player',
      status: 'active',
    })
    expect(created).toBe(false)
    expect(adminStore.errorMessage).toBe(t('ERR_USERNAME_TAKEN'))
  })

  it('creates, updates, and deletes categories in local cache', async () => {
    vi.spyOn(apiClient, 'post').mockResolvedValueOnce({
      category: { id: 'c1', slug: 'algo', name: 'Thuật toán', description: 'Cấu trúc', orderIndex: 1, isActive: true },
    })
    vi.spyOn(apiClient, 'patch').mockResolvedValueOnce({
      category: { id: 'c1', slug: 'algo', name: 'Thuật toán Pro', description: 'Cấu trúc', orderIndex: 1, isActive: false },
    })
    vi.spyOn(apiClient, 'delete').mockResolvedValueOnce(undefined)

    const adminStore = useAdminStore()
    expect(
      await adminStore.createCategory({ slug: 'algo', name: 'Thuật toán', description: 'Cấu trúc', orderIndex: 1, isActive: true }),
    ).toBe(true)
    expect(adminStore.categories).toHaveLength(1)

    expect(await adminStore.updateCategory('c1', { isActive: false, name: 'Thuật toán Pro' })).toBe(true)
    expect(adminStore.categories[0]?.isActive).toBe(false)

    expect(await adminStore.deleteCategory('c1')).toBe(true)
    expect(adminStore.categories).toHaveLength(0)
  })
})
