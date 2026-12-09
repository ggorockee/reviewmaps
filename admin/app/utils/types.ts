/** /admin/v1 응답 타입 (server/internal/adminapi) */

export interface Page<T> { items: T[], total: number, page: number, size: number }

export interface AuditLog {
  id: number
  admin_email: string
  action: string
  entity: string
  entity_id: string
  before?: string
  after?: string
  created_at: string
}

export interface Summary {
  users_total: number
  users_today: number
  keywords_active: number
  alerts_last_7_days: number
  campaigns_active: number
  campaigns_deleted: number
  campaigns_no_category: number
  raw_categories_unmapped: number
  recent_changes: AuditLog[]
}

export interface CoverageRow { source: string, total: number, no_category: number, no_category_ratio: number }

export interface UserRow {
  id: number
  email: string
  name: string
  login_method: string
  is_active: boolean
  is_staff: boolean
  date_joined: string
  last_login?: string
}

export interface UserDetail extends UserRow {
  social_accounts: { provider: string, email?: string, created_at: string }[]
  keywords: { id: number, keyword: string, is_active: boolean, created_at: string }[]
  devices: { id: number, device_type: string, token_hint: string, is_active: boolean, updated_at: string }[]
}

export interface KeywordRow {
  id: number
  keyword: string
  user_id?: number
  user_email?: string
  anonymous: boolean
  is_active: boolean
  alert_count: number
  created_at: string
}

export interface AlertRow {
  id: number
  keyword_id: number
  keyword: string
  campaign_id?: number
  campaign_title?: string
  matched_field: string
  is_read: boolean
  created_at: string
}

export interface CampaignRow {
  id: number
  platform: string
  source?: string
  company: string
  title?: string
  offer: string
  category_id?: number
  category_name?: string
  campaign_type?: string
  campaign_channel?: string
  region?: string
  address?: string
  apply_deadline?: string
  content_link?: string
  status?: string
  promotion_level: number
  created_at: string
  deleted_at?: string
}

export interface CategoryRow {
  id: number
  name: string
  display_order: number
  mapping_count: number
  campaign_count: number
  created_at: string
}

export interface StayRun {
  running: boolean
  started_at?: string
  last_run_at?: string
  last_success?: boolean
  progress_total?: number
  progress_done?: number
  progress_errors?: number
  next_request_at?: string
  target?: number
  fetched?: number
  reused?: number
  errors?: number
  missing?: number
  with_days?: number
  session_ok?: boolean
  session_expires_at?: string
  blocked?: boolean
}

export interface StayStatus {
  counts: {
    stored: number
    linked: number
    linked_with_days: number
    lodging_without_detail: number
    overrides: number
    overrides_not_applied: number
    refetch_pending: number
    last_fetched_at?: string
  }
  run: StayRun | null
  run_error: string
}

export interface StayRow extends CampaignRow {
  possible_days?: string
  impossible_days?: string
  possible_time?: string
  same_day_visit?: boolean
  reservation_notice?: string
  detail_fetched_at?: string
  detail?: {
    possible_days?: string
    impossible_days?: string
    fetched_at: string
    refetch_requested_at?: string
  }
  override?: {
    mode: 'hide' | 'manual'
    note?: string
    admin_email: string
    updated_at: string
  }
  display: 'detail' | 'all_week' | 'text' | 'hidden' | 'manual'
}

export const ACTION_LABELS: Record<string, string> = {
  create: '추가', update: '수정', delete: '삭제', restore: '복구', reorder: '순서 변경',
  map: '매핑', unmap: '매핑 해제', bulk_delete: '일괄 삭제', refetch: '다시 받기 요청'
}

export const ENTITY_LABELS: Record<string, string> = {
  user: '사용자', keyword: '키워드', keyword_alert: '키워드 알림', campaign: '캠페인', category: '카테고리',
  category_mapping: '카테고리 매핑', app_setting: '앱 설정',
  stay_override: '이용 요일 수정', stay_detail: '여행 상세'
}

export const LOGIN_METHOD_LABELS: Record<string, string> = {
  email: '이메일', google: 'Google', kakao: '카카오', apple: 'Apple'
}

// 키워드 알림 일괄 정리 대상 요약 (POST /admin/v1/alerts/bulk-delete, 정리 전 기준)
export interface AlertCleanupSummary {
  matched: number
  read: number
  unread: number
  visible_in_app: number
  keywords: number
  owners: number
  oldest?: string
  newest?: string
  retention_days: number
  app_cutoff: string
}

export interface AlertCleanupResponse {
  matched: number
  deleted: number
  dry_run: boolean
  summary: AlertCleanupSummary
  remaining?: number
}
