/** 여행 상세(이용 요일) 화면의 계산·표시 규칙 */
import type { StayRow, StayRun } from './types'

export const WEEKDAYS = ['월', '화', '수', '목', '금', '토', '일']
export const HOLIDAY = '공휴일'

type Color = 'success' | 'warning' | 'neutral' | 'primary' | 'error'

export const DISPLAY_LABELS: Record<StayRow['display'], { label: string, color: Color, help: string }> = {
  detail: { label: '상세 요일 표시', color: 'success', help: '수집한 상세 페이지의 요일이 앱에 보입니다.' },
  all_week: { label: '표시 안 함 (7일 전부)', color: 'neutral', help: '7일 모두 가능이라 앱은 요일을 보여주지 않습니다.' },
  text: { label: '제공 내역 글로 판단', color: 'warning', help: '상세 요일이 없어 앱이 제공 내역 글에서 확실한 경우만 요일을 보여줍니다. 잘못 보이면 숨기세요.' },
  hidden: { label: '관리자: 숨김', color: 'primary', help: '관리자가 숨겼습니다. 앱에 요일이 보이지 않습니다.' },
  manual: { label: '관리자: 직접 입력', color: 'primary', help: '관리자가 입력한 요일이 앱에 보입니다.' }
}

export const STAY_FILTERS = [
  { label: '상세 있음', value: 'detail' },
  { label: '상세는 있고 요일 없음', value: 'no_days' },
  { label: '7일 전부 (표시 안 함)', value: 'all_week' },
  { label: '상세 없는 숙박·여행', value: 'no_detail' },
  { label: '관리자가 수정함', value: 'override' },
  { label: '전체 캠페인', value: 'all' }
]

/** "월 / 화" → ['월', '화'] (목록에 없는 말은 버리지 않고 그대로 둠) */
export function splitDays(value?: string | null): string[] {
  return (value ?? '').split('/').map(v => v.trim()).filter(Boolean)
}

/** 요일 선택 전환. 가능·불가에 같은 요일이 동시에 들어가지 않게 반대쪽에서 뺀다. */
export function toggleDay(selected: string[], other: string[], day: string): [string[], string[]] {
  if (selected.includes(day)) return [selected.filter(d => d !== day), other]
  return [[...selected, day], other.filter(d => d !== day)]
}

/** 저장할 수 없는 이유. 저장할 수 있으면 null */
export function manualProblem(possible: string[], impossible: string[]): string | null {
  if (!possible.length && !impossible.length) return '요일을 하나 이상 고르세요.'
  if (WEEKDAYS.every(d => possible.includes(d)) && !impossible.length) {
    return '7일 전부 가능은 앱에 표시되지 않습니다. "숨기기"를 고르세요.'
  }
  return null
}

/** 만료까지 남은 일수 (지났으면 음수) */
export function daysLeft(iso: string, now: Date): number {
  return Math.floor((new Date(iso).getTime() - now.getTime()) / 86400000)
}

/** 화면 위에 띄울 문제 목록. 없으면 빈 배열 */
export function stayWarnings(run: StayRun | null, runError: string, notApplied: number, now: Date) {
  const out: { color: Color, title: string }[] = []
  if (!run) out.push({ color: 'warning', title: runError || '수집 상태를 알 수 없습니다.' })
  if (run?.session_ok === false) out.push({ color: 'error', title: '리뷰노트 세션이 만료됐거나 없습니다. 상세 수집이 멈춥니다.' })
  else if (run?.session_expires_at && daysLeft(run.session_expires_at, now) < 3) {
    out.push({ color: 'warning', title: '리뷰노트 세션이 3일 안에 만료됩니다. 노트북에서 갱신하세요.' })
  }
  if (run?.blocked) out.push({ color: 'error', title: '리뷰노트가 요청을 막아 상세 수집을 멈췄습니다.' })
  if (run && !run.running && run.last_success === false) out.push({ color: 'error', title: '마지막 상세 수집이 실패했습니다.' })
  if (notApplied > 0) {
    out.push({ color: 'error', title: `관리자 수정 ${notApplied}건이 앱 데이터에 반영돼 있지 않습니다. 다음 수집 뒤에도 남으면 수집 로그를 확인하세요.` })
  }
  return out
}
