/**
 * Network discovery response from GET /api/v1/system/network-info.
 */
export interface NetworkInfo {
  networkMode: 'lan' | 'public' | 'hybrid'
  joinBaseUrl: string
  needsHostIpConfirmation: boolean
  hostIp?: string
  port?: number
  wanEnabled?: boolean
  clientIsPrivateLan?: boolean
  lanBaseUrl?: string
  publicBaseUrl?: string
}

/**
 * Public quiz category record.
 */
export interface CategoryItem {
  id: string
  slug: string
  name: string
  description: string
  orderIndex: number
  isActive?: boolean
}

