import type { AlertCleanupSummary } from './types'

// cleanupAppEffect 정리하면 사용자 앱 화면이 어떻게 바뀌는지 한 문장으로.
// 앱은 최근 retention_days 일 알림만 보여 주므로 그보다 오래된 알림은 정리해도 앱 화면이 그대로다.
export function cleanupAppEffect(s: AlertCleanupSummary): string {
  if (s.matched === 0) return '정리할 알림이 없습니다.'
  if (s.visible_in_app === 0) {
    return `앱 화면은 바뀌지 않습니다. 모두 앱 보관 기간(${s.retention_days}일)이 지나 이미 앱에서 보이지 않는 알림입니다.`
  }
  const hidden = s.matched - s.visible_in_app
  const rest = hidden > 0 ? ` 나머지 ${hidden.toLocaleString('ko-KR')}건은 이미 앱에서 보이지 않습니다.` : ''
  return `사용자 앱 알림 목록에서 ${s.visible_in_app.toLocaleString('ko-KR')}건이 사라집니다.${rest}`
}
