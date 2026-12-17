export class ApiError extends Error {
  constructor(
    readonly status: number,
    message: string,
    readonly details: string[] = [],
  ) {
    super(message)
  }
}

async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers)
  if (init.body !== undefined) headers.set('Content-Type', 'application/json')

  const res = await fetch(`/api/v1${path}`, { ...init, headers, credentials: 'same-origin' })
  if (res.status === 204) return undefined as T

  const data: unknown = await res.json().catch(() => null)
  if (!res.ok) {
    const message =
      data && typeof data === 'object' && 'error' in data && typeof data.error === 'string'
        ? data.error
        : `HTTP ${res.status}`
    const details =
      data && typeof data === 'object' && 'details' in data && Array.isArray(data.details)
        ? data.details.filter((d): d is string => typeof d === 'string')
        : []
    throw new ApiError(res.status, message, details)
  }
  return data as T
}

export type Role = 'outsider' | 'member' | 'admin'

export interface User {
  id: string
  name: string
  img: string | null
  role: Role
  active: boolean
}

export interface Author {
  id: string
  name: string
  img: string | null
}

export interface GameSummary {
  id: string
  title: string
  description: string
  image: string | null
  min_participants: number | null
  max_participants: number | null
  duration_min: number | null
  duration_max: number | null
  no_materials: boolean
  publish_state: 'draft' | 'published'
  original_id: string | null
  variation_count: number
  authors: Author[]
  categories: GameCategory[]
}

export interface GamePage {
  games: GameSummary[]
  next_cursor: string | null
}

export interface Category {
  id: string
  name: string
  description: string
  display_order: number
}

export interface CategoryFamily {
  id: string
  name: string
  display_order: number
  categories: Category[]
}

export interface Location {
  id: string
  name: string
}

export interface GameSpine {
  min_participants: number | null
  max_participants: number | null
  duration_min: number | null
  duration_max: number | null
}

export interface GameCategory {
  id: string
  name: string
  description: string
  active: boolean
  display_order: number
  family_id: string
  family_name: string
}

export interface GameMaterial {
  id: string
  name: string
  description: string
  quantity_base: number
  quantity_per_participant: number
  optional: boolean
}

export type BlockType =
  'paragraph' | 'heading' | 'steps' | 'bullet_points' | 'note' | 'table' | 'image'

export interface GameBlock {
  id: string
  type: BlockType
  content: string
  position: number
}

export interface GameVariation {
  id: string
  title: string
  description: string
  min_participants: number | null
  max_participants: number | null
  duration_min: number | null
  duration_max: number | null
  no_materials: boolean
  publish_state: 'draft' | 'published'
}

export interface Material {
  id: string
  name: string
  description: string
}

export interface GameDraftInput {
  title: string
  description: string
  min_participants: number | null
  max_participants: number | null
  duration_min: number | null
  duration_max: number | null
  no_materials: boolean
}

export interface MaterialInput {
  id: string
  quantity_base: number
  quantity_per_participant: number
  optional: boolean
}

export interface ParsedMaterial {
  name: string
  quantity_base: number
  quantity_per_participant: number
  optional: boolean
  material_id: string | null
}

export interface ParsedGame {
  title: string
  description: string
  duration_min: number | null
  duration_max: number | null
  min_participants: number | null
  max_participants: number | null
  materials: ParsedMaterial[]
  blocks: { type: BlockType; content: string }[]
}

export interface GameDetail extends GameSummary {
  own: GameSpine
  locations: Location[]
  materials: GameMaterial[]
  blocks: GameBlock[]
  variations: GameVariation[]
}

export type SortOrder = 'relevance' | 'newest' | 'title' | 'duration'

export interface GameFilters {
  query?: string
  categories: string[]
  locations: string[]
  participants?: number
  duration?: number
  sort: SortOrder
}

function filtersToParams(filters: GameFilters, cursor?: string): URLSearchParams {
  const params = new URLSearchParams()
  if (filters.query) params.set('query', filters.query)
  filters.categories.forEach((id) => params.append('category', id))
  filters.locations.forEach((id) => params.append('location', id))
  if (filters.participants) params.set('participants', String(filters.participants))
  if (filters.duration) params.set('duration', String(filters.duration))
  if (filters.sort === 'title' || filters.sort === 'duration') params.set('sort', filters.sort)
  if (filters.sort === 'newest' && filters.query) params.set('sort', 'newest')
  params.set('limit', '24')
  if (cursor) params.set('cursor', cursor)
  return params
}

export const api = {
  me: () => request<User>('/auth/me'),
  login: (email: string, password: string) =>
    request<User>('/auth/login', { method: 'POST', body: JSON.stringify({ email, password }) }),
  logout: () => request<void>('/auth/logout', { method: 'POST' }),
  games: (filters: GameFilters, cursor?: string) =>
    request<GamePage>(`/games?${filtersToParams(filters, cursor)}`),
  game: (id: string) => request<GameDetail>(`/games/${id}`),
  categories: () => request<{ families: CategoryFamily[] }>('/categories'),
  locations: () => request<{ locations: Location[] }>('/locations'),
  createMaterial: (name: string, description?: string) =>
    request<Material>('/materials', {
      method: 'POST',
      body: JSON.stringify({ name, description }),
    }),
  duplicateGame: (id: string) => request<GameDetail>(`/games/${id}/duplicate`, { method: 'POST' }),
  parseGame: (text: string) =>
    request<ParsedGame>('/games/parse', { method: 'POST', body: JSON.stringify({ text }) }),
  materials: () => request<{ materials: Material[] }>('/materials'),
  createDraft: (input: GameDraftInput) =>
    request<GameDetail>('/games', { method: 'POST', body: JSON.stringify(input) }),
  editGame: (id: string, input: GameDraftInput) =>
    request<GameDetail>(`/games/${id}`, { method: 'PATCH', body: JSON.stringify(input) }),
  setCategories: (id: string, categories: string[]) =>
    request<GameDetail>(`/games/${id}/categories`, {
      method: 'PUT',
      body: JSON.stringify({ categories }),
    }),
  setLocations: (id: string, locations: string[]) =>
    request<GameDetail>(`/games/${id}/locations`, {
      method: 'PUT',
      body: JSON.stringify({ locations }),
    }),
  setMaterials: (id: string, materials: MaterialInput[]) =>
    request<GameDetail>(`/games/${id}/materials`, {
      method: 'PUT',
      body: JSON.stringify({ materials }),
    }),
  publish: (id: string) => request<GameDetail>(`/games/${id}/publish`, { method: 'POST' }),
  createVariation: (originalId: string, input: GameDraftInput) =>
    request<GameDetail>(`/games/${originalId}/variants`, {
      method: 'POST',
      body: JSON.stringify(input),
    }),
  setBlocks: (id: string, blocks: { type: BlockType; content: string }[]) =>
    request<GameDetail>(`/games/${id}/blocks`, {
      method: 'PUT',
      body: JSON.stringify({ blocks }),
    }),
}
