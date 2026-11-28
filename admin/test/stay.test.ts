import { describe, expect, it } from 'vitest'
import { daysLeft, manualProblem, splitDays, stayWarnings, toggleDay, WEEKDAYS } from '../app/utils/stay'

const now = new Date('2026-11-29T00:00:00Z')

describe('이용 요일 선택 규칙', () => {
  it('원본 표기를 요일로 나눈다', () => {
    expect(splitDays('월 / 화 / 공휴일')).toEqual(['월', '화', '공휴일'])
    expect(splitDays(undefined)).toEqual([])
  })

  it('가능과 불가에 같은 요일이 동시에 들어가지 않는다', () => {
    expect(toggleDay(['월'], ['화'], '화')).toEqual([['월', '화'], []])
    expect(toggleDay(['월', '화'], [], '월')).toEqual([['화'], []])
  })

  it('아무것도 안 고르거나 7일 전부면 저장할 수 없다', () => {
    expect(manualProblem([], [])).toContain('하나 이상')
    expect(manualProblem([...WEEKDAYS], [])).toContain('숨기기')
    expect(manualProblem(['월'], [])).toBeNull()
    expect(manualProblem([], ['토'])).toBeNull()
  })
})

describe('수집 상태 경고', () => {
  it('상태를 모르면 정상으로 보이지 않게 알린다', () => {
    expect(stayWarnings(null, '연결 실패', 0, now)).toEqual([{ color: 'warning', title: '연결 실패' }])
  })

  it('만료 임박·차단·실패·반영 안 됨', () => {
    const run = { running: false, last_success: false, blocked: true, session_ok: true, session_expires_at: '2026-11-30T00:00:00Z' }
    expect(stayWarnings(run, '', 2, now)).toHaveLength(4)
    expect(daysLeft(run.session_expires_at, now)).toBe(1)
  })

  it('정상이면 경고 없음', () => {
    const run = { running: true, session_ok: true, session_expires_at: '2026-12-12T00:00:00Z', blocked: false }
    expect(stayWarnings(run, '', 0, now)).toEqual([])
  })
})
