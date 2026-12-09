import { describe, expect, it } from 'vitest'
import { cleanupAppEffect } from '../app/utils/alerts'
import type { AlertCleanupSummary } from '../app/utils/types'

const base: AlertCleanupSummary = {
  matched: 0, read: 0, unread: 0, visible_in_app: 0, keywords: 0, owners: 0,
  retention_days: 3, app_cutoff: '2026-12-06T00:00:00Z'
}

describe('cleanupAppEffect', () => {
  it('대상이 없으면 그렇게 말한다', () => {
    expect(cleanupAppEffect(base)).toBe('정리할 알림이 없습니다.')
  })
  it('모두 보관 기간이 지났으면 앱 화면은 그대로', () => {
    expect(cleanupAppEffect({ ...base, matched: 120 })).toContain('앱 화면은 바뀌지 않습니다')
  })
  it('앱에 보이는 알림이 섞여 있으면 사라지는 건수와 나머지를 함께', () => {
    const msg = cleanupAppEffect({ ...base, matched: 1500, visible_in_app: 20 })
    expect(msg).toContain('20건이 사라집니다')
    expect(msg).toContain('나머지 1,480건')
  })
})
