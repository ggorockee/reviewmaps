package adminapi

// 여행 상세(이용 요일) 관리: 수집 상태 확인, 상세 조회, 잘못 보이는 요일 숨기기·직접 고치기, 다시 받기.
//
// campaign 행은 수집 때마다 DELETE 후 INSERT 되므로 관리자가 고친 값은 campaign_stay_override 에 보관하고,
// 저장 즉시 campaign 행에도 반영한다. 이후 수집에서는 go-scraper 가 같은 값을 다시 덮어쓴다.

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/ggorockee/reviewmaps/server/internal/models"
)

const (
	reviewnotePlatform = "리뷰노트"
	overrideHide       = "hide"
	overrideManual     = "manual"
	maxNoteLength      = 500
)

// weekdays 원본 표기 순서 (campaign.possible_days 는 "월 / 화 / 수" 형식)
var weekdays = []string{"월", "화", "수", "목", "금", "토", "일"}

const holiday = "공휴일"

// allWeek 7일 전부: 앱은 이 값을 "표시 안 함"으로 처리하므로 숨김에 쓴다 (mobile stay_availability.dart).
var allWeek = strings.Join(weekdays, " / ")

// StayRunReader 상세 수집의 마지막 실행·진행 지표를 읽는다 (운영은 Prometheus).
type StayRunReader interface {
	StayRun(ctx context.Context) (*StayRun, error)
}

// StayRun 상세 수집 상태. 값이 없는 항목은 nil.
type StayRun struct {
	Running          bool       `json:"running"`
	StartedAt        *time.Time `json:"started_at,omitempty"`
	LastRunAt        *time.Time `json:"last_run_at,omitempty"`
	LastSuccess      *bool      `json:"last_success,omitempty"`
	ProgressTotal    *int64     `json:"progress_total,omitempty"`
	ProgressDone     *int64     `json:"progress_done,omitempty"`
	ProgressErrors   *int64     `json:"progress_errors,omitempty"`
	NextRequestAt    *time.Time `json:"next_request_at,omitempty"`
	Target           *int64     `json:"target,omitempty"`
	Fetched          *int64     `json:"fetched,omitempty"`
	Reused           *int64     `json:"reused,omitempty"`
	Errors           *int64     `json:"errors,omitempty"`
	Missing          *int64     `json:"missing,omitempty"`
	WithDays         *int64     `json:"with_days,omitempty"`
	SessionOK        *bool      `json:"session_ok,omitempty"`
	SessionExpiresAt *time.Time `json:"session_expires_at,omitempty"`
	Blocked          *bool      `json:"blocked,omitempty"`
}

type stayCounts struct {
	Stored        int64      `json:"stored"`
	Linked        int64      `json:"linked"`
	LinkedDays    int64      `json:"linked_with_days"`
	LodgingNoData int64      `json:"lodging_without_detail"`
	Overrides     int64      `json:"overrides"`
	NotApplied    int64      `json:"overrides_not_applied"`
	Refetch       int64      `json:"refetch_pending"`
	LastFetchedAt *time.Time `json:"last_fetched_at,omitempty"`
}

// lodgingWithoutDetail 앱의 숙박·여행 카테고리인 리뷰노트 공고 중 상세가 없는 것 (제공 내역 글로 요일을 판단하게 됨).
func lodgingWithoutDetail(q *gorm.DB) *gorm.DB {
	return q.Where("campaign.platform = ? AND campaign.detail_fetched_at IS NULL", reviewnotePlatform).
		Where("campaign.category_id IN (SELECT id FROM categories WHERE name IN ?)", []string{"숙박", "여행", "여행/숙박"})
}

// notAppliedQuery 저장한 수정 값이 campaign 행에 반영되지 않은 건수 (수집 뒤 덮어쓰기가 실패한 상태).
func notAppliedQuery(db *gorm.DB) *gorm.DB {
	return db.Model(&models.Campaign{}).
		Joins("JOIN campaign_stay_override o ON o.platform = campaign.platform AND o.content_link = campaign.content_link").
		Where("COALESCE(campaign.possible_days, '') <> COALESCE(o.possible_days, '') OR " +
			"COALESCE(campaign.impossible_days, '') <> COALESCE(o.impossible_days, '')")
}

func (h *handlers) stayStatus(c *fiber.Ctx) error {
	var s stayCounts
	db := h.db.DB
	linked := func() *gorm.DB {
		return db.Model(&models.Campaign{}).Where("campaign.platform = ? AND campaign.detail_fetched_at IS NOT NULL", reviewnotePlatform)
	}
	var last models.CampaignStayDetail
	lastErr := db.Order("fetched_at DESC").Take(&last).Error
	if lastErr == nil {
		s.LastFetchedAt = &last.FetchedAt
	} else if !errors.Is(lastErr, gorm.ErrRecordNotFound) {
		return notFoundOr(lastErr, "stay detail")
	}
	for _, err := range []error{
		db.Model(&models.CampaignStayDetail{}).Count(&s.Stored).Error,
		linked().Count(&s.Linked).Error,
		linked().Where("campaign.possible_days IS NOT NULL OR campaign.impossible_days IS NOT NULL").Count(&s.LinkedDays).Error,
		lodgingWithoutDetail(db.Model(&models.Campaign{})).Count(&s.LodgingNoData).Error,
		db.Model(&models.CampaignStayOverride{}).Count(&s.Overrides).Error,
		notAppliedQuery(db).Count(&s.NotApplied).Error,
		db.Model(&models.CampaignStayDetail{}).
			Where("refetch_requested_at IS NOT NULL AND refetch_requested_at > fetched_at").Count(&s.Refetch).Error,
	} {
		if err != nil {
			return notFoundOr(err, "stay status")
		}
	}
	res := fiber.Map{"counts": s, "run": nil, "run_error": ""}
	if h.stayRun == nil {
		res["run_error"] = "수집 상태 조회가 설정되지 않았습니다 (PROMETHEUS_URL)"
	} else if run, err := h.stayRun.StayRun(c.UserContext()); err != nil {
		res["run_error"] = "수집 상태를 가져오지 못했습니다: " + err.Error()
	} else {
		res["run"] = run
	}
	return c.JSON(res)
}

type stayRow struct {
	campaignDTO
	PossibleDays      *string                      `json:"possible_days,omitempty"`
	ImpossibleDays    *string                      `json:"impossible_days,omitempty"`
	PossibleTime      *string                      `json:"possible_time,omitempty"`
	SameDayVisit      *bool                        `json:"same_day_visit,omitempty"`
	ReservationNotice *string                      `json:"reservation_notice,omitempty"`
	DetailFetchedAt   *time.Time                   `json:"detail_fetched_at,omitempty"`
	Detail            *models.CampaignStayDetail   `json:"detail,omitempty"`
	Override          *models.CampaignStayOverride `json:"override,omitempty"`
	// Display 앱에 어떻게 보이는지: hidden(관리자 숨김) manual(관리자 입력) detail(상세 요일)
	// all_week(7일 전부라 표시 안 함) text(제공 내역 글로 앱이 판단)
	Display string `json:"display"`
}

func filled(s *string) bool { return s != nil && strings.TrimSpace(*s) != "" }

func displayOf(m models.Campaign, o *models.CampaignStayOverride) string {
	if o != nil {
		if o.Mode == overrideHide {
			return "hidden"
		}
		return "manual"
	}
	if !filled(m.PossibleDays) && !filled(m.ImpossibleDays) {
		return "text"
	}
	if !filled(m.ImpossibleDays) && m.PossibleDays != nil && *m.PossibleDays == allWeek {
		return "all_week"
	}
	return "detail"
}

// stayRows 캠페인에 상세 원본과 수정 값을 붙인다.
func (h *handlers) stayRows(rows []models.Campaign) ([]stayRow, error) {
	links := make([]string, 0, len(rows))
	for _, m := range rows {
		if m.ContentLink != nil {
			links = append(links, *m.ContentLink)
		}
	}
	details := map[string]models.CampaignStayDetail{}
	overrides := map[string]models.CampaignStayOverride{}
	if len(links) > 0 {
		var ds []models.CampaignStayDetail
		if err := h.db.Where("content_link IN ?", links).Find(&ds).Error; err != nil {
			return nil, err
		}
		for _, d := range ds {
			details[d.Platform+"|"+d.ContentLink] = d
		}
		var os []models.CampaignStayOverride
		if err := h.db.Where("content_link IN ?", links).Find(&os).Error; err != nil {
			return nil, err
		}
		for _, o := range os {
			overrides[o.Platform+"|"+o.ContentLink] = o
		}
	}
	out := make([]stayRow, len(rows))
	for i, m := range rows {
		r := stayRow{campaignDTO: toCampaignDTO(m), PossibleDays: m.PossibleDays, ImpossibleDays: m.ImpossibleDays,
			PossibleTime: m.PossibleTime, SameDayVisit: m.SameDayVisit, ReservationNotice: m.ReservationNotice,
			DetailFetchedAt: m.DetailFetchedAt}
		if m.ContentLink != nil {
			key := m.Platform + "|" + *m.ContentLink
			if d, ok := details[key]; ok {
				r.Detail = &d
			}
			if o, ok := overrides[key]; ok {
				r.Override = &o
			}
		}
		r.Display = displayOf(m, r.Override)
		out[i] = r
	}
	return out, nil
}

// listStayCampaigns ?filter=detail|no_days|all_week|no_detail|override|all&q=
func (h *handlers) listStayCampaigns(c *fiber.Ctx) error {
	pageNo, size, offset := paging(c)
	q := h.db.Model(&models.Campaign{})
	switch filter := c.Query("filter", "detail"); filter {
	case "detail":
		q = q.Where("campaign.detail_fetched_at IS NOT NULL")
	case "no_days":
		q = q.Where("campaign.detail_fetched_at IS NOT NULL AND campaign.possible_days IS NULL AND campaign.impossible_days IS NULL")
	case "all_week":
		q = q.Where("campaign.possible_days = ? AND campaign.impossible_days IS NULL", allWeek)
	case "no_detail":
		q = lodgingWithoutDetail(q)
	case "override":
		q = q.Where("EXISTS (SELECT 1 FROM campaign_stay_override o " +
			"WHERE o.platform = campaign.platform AND o.content_link = campaign.content_link)")
	case "all":
	default:
		return fiber.NewError(fiber.StatusBadRequest, "unknown filter")
	}
	if s := c.Query("q"); s != "" {
		p := like(s)
		q = q.Where(ilike("company")+" OR "+ilike("COALESCE(title, '')")+" OR "+ilike("offer"), p, p, p)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return notFoundOr(err, "campaigns")
	}
	var rows []models.Campaign
	if err := q.Preload("Category").Order("campaign.created_at DESC, campaign.id DESC").
		Limit(size).Offset(offset).Find(&rows).Error; err != nil {
		return notFoundOr(err, "campaigns")
	}
	items, err := h.stayRows(rows)
	if err != nil {
		return notFoundOr(err, "stay detail")
	}
	return c.JSON(page[stayRow]{Items: items, Total: total, Page: pageNo, Size: size})
}

// stayTarget 수정 대상 캠페인. 링크가 없으면 다시 수집된 뒤 찾을 수 없어 고칠 수 없다.
func stayTarget(tx *gorm.DB, c *fiber.Ctx) (models.Campaign, error) {
	var m models.Campaign
	id, err := idParam(c)
	if err != nil {
		return m, err
	}
	if err := tx.Unscoped().Take(&m, id).Error; err != nil {
		return m, err
	}
	if !filled(m.ContentLink) {
		return m, fiber.NewError(fiber.StatusConflict, "campaign has no link")
	}
	return m, nil
}

func (h *handlers) getStayCampaign(c *fiber.Ctx) error {
	id, err := idParam(c)
	if err != nil {
		return err
	}
	var m models.Campaign
	if err := h.db.Unscoped().Preload("Category").Take(&m, id).Error; err != nil {
		return notFoundOr(err, "campaign")
	}
	rows, err := h.stayRows([]models.Campaign{m})
	if err != nil {
		return notFoundOr(err, "stay detail")
	}
	return c.JSON(rows[0])
}

// joinDays 선택한 요일을 정해진 순서의 원본 표기로 만든다. 허용하지 않은 값이 있으면 실패.
func joinDays(selected []string, allowHoliday bool) (*string, error) {
	order := weekdays
	if allowHoliday {
		order = append(slices.Clone(weekdays), holiday)
	}
	for _, d := range selected {
		if !slices.Contains(order, d) {
			return nil, fiber.NewError(fiber.StatusBadRequest, "unknown day: "+d)
		}
	}
	var out []string
	for _, d := range order {
		if slices.Contains(selected, d) {
			out = append(out, d)
		}
	}
	if len(out) == 0 {
		return nil, nil
	}
	s := strings.Join(out, " / ")
	return &s, nil
}

type overrideRequest struct {
	Mode           string   `json:"mode"`
	PossibleDays   []string `json:"possible_days"`
	ImpossibleDays []string `json:"impossible_days"`
	Note           string   `json:"note"`
}

func (r overrideRequest) values() (possible, impossible, note *string, err error) {
	if n := strings.TrimSpace(r.Note); n != "" {
		if len([]rune(n)) > maxNoteLength {
			return nil, nil, nil, fiber.NewError(fiber.StatusBadRequest, "note is too long")
		}
		note = &n
	}
	switch r.Mode {
	case overrideHide:
		week := allWeek
		return &week, nil, note, nil
	case overrideManual:
		if possible, err = joinDays(r.PossibleDays, false); err != nil {
			return nil, nil, nil, err
		}
		if impossible, err = joinDays(r.ImpossibleDays, true); err != nil {
			return nil, nil, nil, err
		}
		if possible == nil && impossible == nil {
			return nil, nil, nil, fiber.NewError(fiber.StatusBadRequest, "select at least one day")
		}
		for _, d := range r.PossibleDays {
			if slices.Contains(r.ImpossibleDays, d) {
				return nil, nil, nil, fiber.NewError(fiber.StatusBadRequest, "a day cannot be both possible and impossible: "+d)
			}
		}
		// 7일 전부 가능만 고르면 앱에는 아무것도 보이지 않으므로 숨김을 쓰게 한다
		if possible != nil && *possible == allWeek && impossible == nil {
			return nil, nil, nil, fiber.NewError(fiber.StatusBadRequest, "all days are not shown in the app; use hide")
		}
		return possible, impossible, note, nil
	}
	return nil, nil, nil, fiber.NewError(fiber.StatusBadRequest, "mode must be hide or manual")
}

// setCampaignDays 같은 링크의 campaign 행(숨긴 것 포함)에 요일 값을 쓴다.
func setCampaignDays(tx *gorm.DB, platform, link string, possible, impossible *string) error {
	return tx.Unscoped().Model(&models.Campaign{}).Where("platform = ? AND content_link = ?", platform, link).
		UpdateColumns(map[string]any{"possible_days": possible, "impossible_days": impossible}).Error
}

func overrideSnapshot(m models.Campaign, o *models.CampaignStayOverride) fiber.Map {
	s := fiber.Map{"company": m.Company, "platform": m.Platform, "mode": "none",
		"possible_days": m.PossibleDays, "impossible_days": m.ImpossibleDays}
	if o != nil {
		s["mode"], s["note"] = o.Mode, o.Note
	}
	return s
}

func findOverride(tx *gorm.DB, platform, link string) (*models.CampaignStayOverride, error) {
	var o models.CampaignStayOverride
	err := tx.Where("platform = ? AND content_link = ?", platform, link).Take(&o).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &o, nil
}

func stayError(err error) error {
	var fe *fiber.Error
	if errors.As(err, &fe) {
		return fe
	}
	return notFoundOr(err, "campaign")
}

func (h *handlers) putStayOverride(c *fiber.Ctx) error {
	var req overrideRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	possible, impossible, note, err := req.values()
	if err != nil {
		return err
	}
	err = h.db.Transaction(func(tx *gorm.DB) error {
		m, err := stayTarget(tx, c)
		if err != nil {
			return err
		}
		before, err := findOverride(tx, m.Platform, *m.ContentLink)
		if err != nil {
			return err
		}
		o := models.CampaignStayOverride{Platform: m.Platform, ContentLink: *m.ContentLink, Mode: req.Mode,
			PossibleDays: possible, ImpossibleDays: impossible, Note: note, AdminEmail: adminEmail(c), UpdatedAt: time.Now()}
		if err := tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "platform"}, {Name: "content_link"}},
			UpdateAll: true,
		}).Create(&o).Error; err != nil {
			return err
		}
		if err := setCampaignDays(tx, m.Platform, *m.ContentLink, possible, impossible); err != nil {
			return err
		}
		after := m
		after.PossibleDays, after.ImpossibleDays = possible, impossible
		return h.audit(tx, c, "stay_override", "update", strconv.Itoa(int(m.ID)),
			overrideSnapshot(m, before), overrideSnapshot(after, &o))
	})
	if err != nil {
		return stayError(err)
	}
	return h.getStayCampaign(c)
}

// deleteStayOverride 수정을 취소하고 수집한 상세 값으로 되돌린다 (상세가 없으면 비움).
func (h *handlers) deleteStayOverride(c *fiber.Ctx) error {
	err := h.db.Transaction(func(tx *gorm.DB) error {
		m, err := stayTarget(tx, c)
		if err != nil {
			return err
		}
		before, err := findOverride(tx, m.Platform, *m.ContentLink)
		if err != nil {
			return err
		}
		if before == nil {
			return gorm.ErrRecordNotFound
		}
		if err := tx.Where("platform = ? AND content_link = ?", m.Platform, *m.ContentLink).
			Delete(&models.CampaignStayOverride{}).Error; err != nil {
			return err
		}
		var d models.CampaignStayDetail
		err = tx.Where("platform = ? AND content_link = ?", m.Platform, *m.ContentLink).Take(&d).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if err := setCampaignDays(tx, m.Platform, *m.ContentLink, d.PossibleDays, d.ImpossibleDays); err != nil {
			return err
		}
		after := m
		after.PossibleDays, after.ImpossibleDays = d.PossibleDays, d.ImpossibleDays
		return h.audit(tx, c, "stay_override", "delete", strconv.Itoa(int(m.ID)),
			overrideSnapshot(m, before), overrideSnapshot(after, nil))
	})
	if err != nil {
		return stayError(err)
	}
	return h.getStayCampaign(c)
}

// refetchStayDetail 다음 상세 수집(00:00~08:00)에서 다시 받게 표시한다. 지금 바로 요청하지 않는다.
func (h *handlers) refetchStayDetail(c *fiber.Ctx) error {
	err := h.db.Transaction(func(tx *gorm.DB) error {
		m, err := stayTarget(tx, c)
		if err != nil {
			return err
		}
		res := tx.Model(&models.CampaignStayDetail{}).Where("platform = ? AND content_link = ?", m.Platform, *m.ContentLink).
			UpdateColumn("refetch_requested_at", time.Now())
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			// 상세가 없는 공고는 수집 대상이면 다음 실행에서 자동으로 받는다
			return fiber.NewError(fiber.StatusConflict, "no stored detail")
		}
		return h.audit(tx, c, "stay_detail", "refetch", strconv.Itoa(int(m.ID)), nil,
			fiber.Map{"company": m.Company, "platform": m.Platform})
	})
	if err != nil {
		return stayError(err)
	}
	return h.getStayCampaign(c)
}
