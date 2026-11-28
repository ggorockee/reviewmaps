-- 관리자 이용 요일 수정(override)과 상세 다시 받기 요청
-- Migration: add_stay_override
-- Date: 2026-11-29
-- Purpose: 관리자 화면에서 잘못 보이는 이용 요일을 숨기거나 직접 고치고, 상세를 다시 받게 하기 위함.
--          campaign 행은 수집 때마다 DELETE 후 INSERT 되므로 수정 값을 따로 보관하고 go-scraper가 다시 덮어쓴다.
-- 적용 순서: 이 SQL → 서버·go-scraper 배포 (코드가 새 테이블·컬럼을 읽는다)

CREATE TABLE IF NOT EXISTS campaign_stay_override (
    platform        VARCHAR(20)  NOT NULL,
    content_link    TEXT         NOT NULL,
    mode            VARCHAR(10)  NOT NULL CHECK (mode IN ('hide', 'manual')),
    possible_days   TEXT         NULL,
    impossible_days TEXT         NULL,
    note            TEXT         NULL,
    admin_email     VARCHAR(254) NOT NULL,
    updated_at      TIMESTAMPTZ  NOT NULL DEFAULT now(),
    PRIMARY KEY (platform, content_link)
);
COMMENT ON TABLE campaign_stay_override IS '관리자가 고친 이용 요일 (수집 뒤 campaign 에 덮어씀)';
COMMENT ON COLUMN campaign_stay_override.mode IS 'hide: 앱에 요일 표시 안 함(7일 전부를 저장), manual: 직접 입력한 요일';

ALTER TABLE campaign_stay_detail ADD COLUMN IF NOT EXISTS refetch_requested_at TIMESTAMPTZ NULL;
COMMENT ON COLUMN campaign_stay_detail.refetch_requested_at IS '관리자가 다시 받기를 요청한 시각 (fetched_at 보다 뒤면 다음 상세 수집 대상)';

-- 되돌리기 (배포한 코드를 먼저 이전 버전으로 되돌린 뒤):
-- DROP TABLE IF EXISTS campaign_stay_override;
-- ALTER TABLE campaign_stay_detail DROP COLUMN IF EXISTS refetch_requested_at;
