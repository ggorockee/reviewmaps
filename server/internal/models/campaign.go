package models

import (
	"encoding/json"
	"time"

	"gorm.io/gorm"
)

// Category represents campaign categories
// DB: categories
type Category struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	Name         string    `gorm:"column:name;size:100;not null;uniqueIndex:categories_name_key" json:"name"`
	DisplayOrder int       `gorm:"column:display_order;not null;default:99" json:"display_order"`
	CreatedAt    time.Time `gorm:"column:created_at;not null" json:"created_at"`

	// Relations
	Campaigns []Campaign `gorm:"foreignKey:CategoryID" json:"campaigns,omitempty"`
}

func (Category) TableName() string {
	return "categories"
}

// Campaign represents campaign data
// DB: campaign
type Campaign struct {
	ID              uint       `gorm:"primaryKey" json:"id"`
	CategoryID      *uint      `gorm:"column:category_id;index:idx_cpg_category" json:"category_id,omitempty"`
	Platform        string     `gorm:"column:platform;size:20;not null" json:"platform"`
	Company         string     `gorm:"column:company;size:255;not null" json:"company"`
	CompanyLink     *string    `gorm:"column:company_link;type:text" json:"company_link,omitempty"`
	Offer           string     `gorm:"column:offer;type:text;not null" json:"offer"`
	ApplyDeadline   *time.Time `gorm:"column:apply_deadline;index:idx_cpg_deadline" json:"apply_deadline,omitempty"`
	ReviewDeadline  *time.Time `gorm:"column:review_deadline" json:"review_deadline,omitempty"`
	ApplyFrom       *time.Time `gorm:"column:apply_from" json:"apply_from,omitempty"`
	Address         *string    `gorm:"column:address;type:text" json:"address,omitempty"`
	Lat             *float64   `gorm:"column:lat;type:double precision" json:"lat,omitempty"`
	Lng             *float64   `gorm:"column:lng;type:double precision" json:"lng,omitempty"`
	ImgURL          *string    `gorm:"column:img_url;type:text" json:"img_url,omitempty"`
	ContentLink     *string    `gorm:"column:content_link;type:text" json:"content_link,omitempty"`
	SearchText      *string    `gorm:"column:search_text;size:20" json:"search_text,omitempty"`
	Source          *string    `gorm:"column:source;size:100" json:"source,omitempty"`
	Title           *string    `gorm:"column:title;type:text" json:"title,omitempty"`
	CampaignType    *string    `gorm:"column:campaign_type;size:50;index:idx_cpg_type" json:"campaign_type,omitempty"`
	Region          *string    `gorm:"column:region;size:100;index:idx_cpg_region" json:"region,omitempty"`
	CampaignChannel *string    `gorm:"column:campaign_channel;size:255" json:"campaign_channel,omitempty"`
	Status          *string    `gorm:"column:status;size:20;index:idx_campaign_status" json:"status,omitempty"`
	// 상세 이용 조건 (go-scraper가 리뷰노트 여행 카테고리 상세에서 수집, migrations/add_stay_detail_to_campaign.sql)
	PossibleDays      *string        `gorm:"column:possible_days;type:text" json:"possible_days,omitempty"`
	ImpossibleDays    *string        `gorm:"column:impossible_days;type:text" json:"impossible_days,omitempty"`
	PossibleTime      *string        `gorm:"column:possible_time;type:text" json:"possible_time,omitempty"`
	SameDayVisit      *bool          `gorm:"column:same_day_visit" json:"same_day_visit,omitempty"`
	ReservationNotice *string        `gorm:"column:reservation_notice;type:text" json:"reservation_notice,omitempty"`
	DetailFetchedAt   *time.Time     `gorm:"column:detail_fetched_at" json:"detail_fetched_at,omitempty"`
	PromotionLevel    int            `gorm:"column:promotion_level;not null;default:0" json:"promotion_level"`
	CreatedAt         time.Time      `gorm:"column:created_at;not null;index:idx_cpg_created,sort:desc" json:"created_at"`
	UpdatedAt         time.Time      `gorm:"column:updated_at;not null" json:"updated_at"`
	DeletedAt         gorm.DeletedAt `gorm:"column:deleted_at;index:idx_cpg_deleted" json:"deleted_at,omitempty"`

	// Relations
	Category *Category `gorm:"foreignKey:CategoryID" json:"category,omitempty"`
}

func (Campaign) TableName() string {
	return "campaign"
}

// alwaysOpenAfter 마감일이 지금부터 이보다 멀면 "상시모집"으로 본다 (수집기가 상시모집에 2099-12-31 을 넣음:
// 서버 목록은 마감일이 지난 공고를 숨기므로 비워 둘 수 없다). 앱에 "D-26000"·"2099.12.31 마감"이 보이지 않게
// 응답에서는 마감일을 비운다 — 앱은 마감일이 없으면 D-day 를 숨기고 마감임박순에서 맨 뒤로 둔다.
const alwaysOpenAfter = 5 * 365 * 24 * time.Hour

// MarshalJSON 상시모집(아주 먼 마감일)은 apply_deadline 을 빼고 내려보낸다
func (c Campaign) MarshalJSON() ([]byte, error) {
	type plain Campaign
	p := plain(c)
	if IsAlwaysOpen(c.ApplyDeadline, time.Now()) {
		p.ApplyDeadline = nil
	}
	return json.Marshal(p)
}

// IsAlwaysOpen 마감일이 now 부터 5년보다 멀면 상시모집
func IsAlwaysOpen(deadline *time.Time, now time.Time) bool {
	return deadline != nil && deadline.Sub(now) > alwaysOpenAfter
}

// CampaignStayDetail 상세 이용 조건 원본 (go-scraper reviewnote-detail 소유).
// DB: campaign_stay_detail. 관리자는 조회하고 다시 받기 요청(refetch_requested_at)만 씁니다.
type CampaignStayDetail struct {
	Platform           string     `gorm:"column:platform;size:20;primaryKey" json:"platform"`
	ContentLink        string     `gorm:"column:content_link;type:text;primaryKey" json:"content_link"`
	SourceID           *int       `gorm:"column:source_id" json:"source_id,omitempty"`
	PossibleDays       *string    `gorm:"column:possible_days;type:text" json:"possible_days,omitempty"`
	ImpossibleDays     *string    `gorm:"column:impossible_days;type:text" json:"impossible_days,omitempty"`
	PossibleTime       *string    `gorm:"column:possible_time;type:text" json:"possible_time,omitempty"`
	SameDayVisit       *bool      `gorm:"column:same_day_visit" json:"same_day_visit,omitempty"`
	ReservationNotice  *string    `gorm:"column:reservation_notice;type:text" json:"reservation_notice,omitempty"`
	FetchedAt          time.Time  `gorm:"column:fetched_at;not null" json:"fetched_at"`
	RefetchRequestedAt *time.Time `gorm:"column:refetch_requested_at" json:"refetch_requested_at,omitempty"`
}

func (CampaignStayDetail) TableName() string { return "campaign_stay_detail" }

// CampaignStayOverride 관리자가 고친 이용 요일. 수집이 campaign 행을 다시 넣어도 go-scraper가 이 값을 덮어씁니다.
// possible_days·impossible_days 는 campaign 에 그대로 복사할 값입니다 (숨김은 7일 전부 → 앱이 표시하지 않음).
// DB: campaign_stay_override (migrations/add_stay_override.sql)
type CampaignStayOverride struct {
	Platform       string    `gorm:"column:platform;size:20;primaryKey" json:"platform"`
	ContentLink    string    `gorm:"column:content_link;type:text;primaryKey" json:"content_link"`
	Mode           string    `gorm:"column:mode;size:10;not null" json:"mode"`
	PossibleDays   *string   `gorm:"column:possible_days;type:text" json:"possible_days,omitempty"`
	ImpossibleDays *string   `gorm:"column:impossible_days;type:text" json:"impossible_days,omitempty"`
	Note           *string   `gorm:"column:note;type:text" json:"note,omitempty"`
	AdminEmail     string    `gorm:"column:admin_email;size:254;not null" json:"admin_email"`
	UpdatedAt      time.Time `gorm:"column:updated_at;not null" json:"updated_at"`
}

func (CampaignStayOverride) TableName() string { return "campaign_stay_override" }

// RawCategory represents original categories from sources
// DB: raw_categories
type RawCategory struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	RawText   string    `gorm:"column:raw_text;type:text;not null;uniqueIndex:raw_categories_raw_text_key" json:"raw_text"`
	CreatedAt time.Time `gorm:"column:created_at;not null" json:"created_at"`
}

func (RawCategory) TableName() string {
	return "raw_categories"
}

// CategoryMapping maps raw categories to standard categories
// DB: category_mappings
type CategoryMapping struct {
	ID                 uint `gorm:"primaryKey" json:"id"`
	RawCategoryID      uint `gorm:"column:raw_category_id;not null;uniqueIndex:category_mappings_raw_category_id_key" json:"raw_category_id"`
	StandardCategoryID uint `gorm:"column:standard_category_id;not null" json:"standard_category_id"`

	// Relations
	RawCategory      RawCategory `gorm:"foreignKey:RawCategoryID" json:"raw_category,omitempty"`
	StandardCategory Category    `gorm:"foreignKey:StandardCategoryID" json:"standard_category,omitempty"`
}

func (CategoryMapping) TableName() string {
	return "category_mappings"
}
