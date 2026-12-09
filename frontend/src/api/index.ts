import { download, request } from './client'

export interface Count { views: number; visits: number }
export interface SiteSummary {
  site_id: string; name: string; domain: string
  today_visits: number; week_visits: number; total_visits: number
}
export interface SiteDetail {
  site_id: string; site_code: string; name: string; domain: string; timezone: string
  counter_enabled: boolean; install_snippet: string; retention_days: number
  restrict_domain: boolean; exclude_localhost: boolean; excluded_ips: string[]
}
export interface SiteInfo { site_id: string; name: string; domain: string; timezone: string; has_data: boolean; detail_retention_days: number }
export interface SiteInput {
  name?: string; domain?: string; timezone?: string; retention_days?: number; counter_enabled?: boolean
  restrict_domain?: boolean; exclude_localhost?: boolean; excluded_ips?: string[]
}
export interface Summary {
  from: string; to: string; total: Count; unit: 'hour' | 'day'
  series: ({ time: string } & Count)[]
  detail_from?: string // 기간에 합친 날짜가 있으면, 이 날짜 앞은 일 단위로만 남아 있다
}
export interface PathRank { items: ({ path: string } & Count)[]; has_more: boolean }
export interface ValueRank { total: Count; items: ({ value: string } & Count)[]; has_more: boolean }
export interface Token {
  token_id: string; name: string; site_id: string
  created_at: string; revoked_at: string | null
}
export interface Storage {
  db_size_bytes: number; max_size_bytes: number; writer: boolean
  last_flush_at: string | null; last_replication_at: string | null; replication_ok: boolean
  buffered_hits: number; dropped_hits: number
}
export interface Range { from: string; to: string; path?: string }

const id = encodeURIComponent
const query = (params: object) => {
  const q = new URLSearchParams()
  for (const [k, v] of Object.entries(params)) if (v !== undefined && v !== '') q.set(k, String(v))
  return `?${q}`
}

export const api = {
  login: (password: string) => request<void>('POST', '/v1/auth/login', { password }),
  logout: () => request<void>('POST', '/v1/auth/logout'),
  sites: () => request<{ items: SiteSummary[] }>('GET', '/v1/admin/sites'),
  site: (siteId: string) => request<SiteDetail>('GET', `/v1/admin/sites/${id(siteId)}`),
  createSite: (input: SiteInput) => request<SiteDetail>('POST', '/v1/admin/sites', input),
  updateSite: (siteId: string, input: SiteInput) => request<SiteDetail>('PATCH', `/v1/admin/sites/${id(siteId)}`, input),
  deleteSite: (siteId: string) => request<void>('DELETE', `/v1/admin/sites/${id(siteId)}`),
  storage: () => request<Storage>('GET', '/v1/admin/storage'),
  info: (siteId: string) => request<SiteInfo>('GET', `/v1/sites/${id(siteId)}`),
  summary: (siteId: string, r: Range) => request<Summary>('GET', `/v1/sites/${id(siteId)}/summary${query(r)}`),
  paths: (siteId: string, r: Range, offset: number) =>
    request<PathRank>('GET', `/v1/sites/${id(siteId)}/paths${query({ from: r.from, to: r.to, offset })}`),
  events: (siteId: string, r: Range, limit: number) =>
    request<PathRank>('GET', `/v1/sites/${id(siteId)}/paths${query({ from: r.from, to: r.to, event: true, limit })}`),
  exportCsv: (siteId: string, r: Range) => download(`/v1/sites/${id(siteId)}/export${query(r)}`),
  tokens: () => request<{ items: Token[] }>('GET', '/v1/admin/tokens'),
  createToken: (name: string, siteId: string) =>
    request<Token & { token: string }>('POST', '/v1/admin/tokens', { name, site_id: siteId }),
  revokeToken: (tokenId: string) => request<void>('DELETE', `/v1/admin/tokens/${id(tokenId)}`),
  dimension: (siteId: string, kind: string, r: Range) =>
    request<ValueRank>('GET', `/v1/sites/${id(siteId)}/dimensions/${id(kind)}${query(r)}`),
}
