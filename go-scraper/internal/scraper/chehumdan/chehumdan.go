// Package chehumdan 체험단닷컴(chehumdan.com) 체험단 수집기.
//
// 2026-04 이후 inflexer 가 체험단닷컴의 새 공고를 주지 않아(오래된 "[미공개]" 자리표시만 남음)
// 사이트를 직접 읽는다 (2026-12-08 개발자 결정). 로그인 없이 보이는 공개 페이지만 쓴다:
//   - 전체 목록 html_file.php?file=all_campaign.html (한 쪽 40건) → 공고 번호·카테고리·지역·상태
//   - 상세 detail.php?number=N → 제목, 제공 내역, 모집·후기 기간, 지도 좌표, 대표 이미지
//
// 업체명·주소는 "체험단으로 선정되면 확인 가능"이라 비어 있다 (지역과 지도 좌표만 공개).
// 요청을 줄이려고 하루 1번, 요청 사이 CHEHUMDAN_REQUEST_DELAY_MS 대기, User-Agent 에 리뷰맵 수집기임을 밝힌다.
// robots.txt 는 목록·상세 경로를 막지 않는다 (2026-12-08 확인). 끄기 스위치 CHEHUMDAN_ENABLED.
//
// 조사·규칙: claudedocs/2-수집기/2.5-체험단닷컴-직접-수집.md
package chehumdan

import (
	"context"
	"fmt"
	"html"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ggorockee/reviewmaps/go-scraper/internal/config"
	"github.com/ggorockee/reviewmaps/go-scraper/internal/db"
	"github.com/ggorockee/reviewmaps/go-scraper/internal/logger"
	"github.com/ggorockee/reviewmaps/go-scraper/internal/runstats"
	"github.com/ggorockee/reviewmaps/go-scraper/internal/scraper"
	"github.com/ggorockee/reviewmaps/go-scraper/internal/telemetry"
	"github.com/ggorockee/reviewmaps/go-scraper/pkg/models"
)

const (
	// PlatformName 리뷰맵에 보이는 플랫폼 이름 (inflexer 가 쓰던 이름과 같게 해 기존 화면·통계를 잇는다)
	PlatformName = "체험단닷컴"
	siteURL      = "https://chehumdan.com"
	pageSize     = 40
	maxListPages = 25
	userAgent    = "Mozilla/5.0 (compatible; ReviewMapsBot/1.0; +https://review-maps.com)"
	// 원본 카테고리 앞에 붙여 다른 출처와 구분 → 관리자 화면 카테고리 매핑
	rawCategoryPrefix = "체험단닷컴>"
	// 목록이 이보다 적으면 사이트 구조가 바뀐 것으로 보고 "사라진 공고 내리기"를 하지 않는다
	minListForPrune = 20
	// 상세 실패가 이 비율을 넘으면 실패로 끝낸다 (알림이 가도록)
	maxDetailFailRatio = 0.2
)

var kst = time.FixedZone("KST", 9*3600)

// AlwaysOpen 상시모집 공고의 마감일. 서버는 마감일이 지난 공고를 숨기므로 먼 날짜를 쓰고,
// 서버 API 가 이렇게 먼 마감일은 비워서 내려 앱에 "D-26000" 이 보이지 않게 한다.
var AlwaysOpen = time.Date(2099, 12, 31, 23, 59, 59, 0, kst)

// 카테고리 번호 → 이름 (사이트 메뉴 재택 829 / 방문 832 기준, 2026-12-08)
var visitCategories = map[string]string{"832": "방문", "890": "맛집", "891": "카페", "893": "뷰티", "970": "기타"}
var homeCategories = map[string]string{"829": "재택", "850": "의류", "852": "악세사리", "853": "유아동", "854": "화장품", "1012": "식품", "1013": "디지털"}

// ListItem 목록 한 칸
type ListItem struct {
	Number   string
	Category string
	Status   string // "상시모집", "모집중 D-4", "모집마감" …
	Region   string // "서울 마포구", "재택"
	Title    string // 목록 제목 (말줄임 … 있음)
}

// Detail 상세 페이지에서 읽은 값
type Detail struct {
	Title        string
	OfferKind    string // 선제공·페이백 …
	Offer        string
	ApplyPeriod  string // "상시모집" 또는 "2026-12-03 ~ 2026-12-12"
	ReviewPeriod string
	Channels     []string
	Image        string
	Lat, Lng     *float64
}

// store 테스트에서 바꿔 끼우는 DB 기능
type store interface {
	SoftDeleteMissing(ctx context.Context, platform string, keepLinks []string) (int64, error)
}

// Scraper 체험단닷컴 수집기
type Scraper struct {
	*scraper.BaseScraper
	httpClient *http.Client
	telemetry  *telemetry.Telemetry
	store      store
	fetchPage  func(ctx context.Context, url string) (string, error)
	save       func(ctx context.Context, campaigns []models.Campaign) error
	category   func(ctx context.Context, raw string) *int64
	sleep      func(ctx context.Context, d time.Duration) bool
	now        func() time.Time
}

// New 체험단닷컴 수집기 생성
func New(cfg *config.Config, database *db.DB, tel *telemetry.Telemetry) *Scraper {
	s := &Scraper{
		BaseScraper: scraper.NewBaseScraper(cfg, database),
		httpClient:  &http.Client{Timeout: 30 * time.Second},
		telemetry:   tel,
		sleep:       sleepCtx,
		now:         time.Now,
	}
	if database != nil {
		s.store = database
	}
	s.fetchPage = s.fetchHTTP
	s.save = s.Save
	s.category = s.mappedCategory
	return s
}

// Run 목록 전체 → 모집 중인 공고 상세 → 저장 → 목록에서 사라진 공고 내리기
func (s *Scraper) Run(ctx context.Context, _ *string) error {
	log := logger.GetLogger("scraper.chehumdan")
	cfg := s.Config.Chehumdan
	if !cfg.Enabled {
		log.Warn("CHEHUMDAN_ENABLED=false 라 수집하지 않습니다")
		return nil
	}
	log.Infof("===== %s 수집 시작 =====", PlatformName)

	items, err := s.Scrape(ctx)
	if err != nil {
		return err
	}
	open := OpenItems(items)
	runstats.SetItems(runstats.StageScraped, len(open))
	log.Infof("목록 %d건, 모집 중 %d건", len(items), len(open))
	if len(open) < minListForPrune {
		return fmt.Errorf("모집 중 공고가 %d건뿐입니다 (사이트 구조 변경 의심, 저장하지 않음)", len(open))
	}

	var campaigns []models.Campaign
	// 저장 키(platform, title, offer, campaign_channel)가 같은 공고가 번호만 달리 여러 번 올라오기도 한다
	// (같은 업체가 같은 조건으로 다시 등록). DB 고유 제약에 걸리지 않게 먼저 나온(최신 번호) 하나만 저장
	seenKeys := map[string]bool{}
	dupes := 0
	fetched, failed := 0, 0
	now := s.now()
	for i, it := range open {
		if cfg.MaxDetailFetch > 0 && i >= cfg.MaxDetailFetch {
			log.Warnf("상세 조회 상한 %d건에서 멈춤 (나머지 %d건은 이번에 건너뜀)", cfg.MaxDetailFetch, len(open)-i)
			break
		}
		if i > 0 && !s.sleep(ctx, cfg.RequestDelay) {
			return ctx.Err()
		}
		page, err := s.fetchPage(ctx, DetailURL(it.Number))
		if err != nil {
			failed++
			log.Warnf("상세 %s 실패: %v", it.Number, err)
			continue
		}
		fetched++
		c, ok := ToCampaign(it, ParseDetail(page), now)
		if !ok {
			continue
		}
		key := c.Platform + "|" + c.Title + "|" + c.Offer + "|" + c.CampaignChannel
		if seenKeys[key] {
			dupes++
			continue
		}
		seenKeys[key] = true
		if s.category != nil {
			c.CategoryID = s.category(ctx, RawCategory(it.Category))
		}
		campaigns = append(campaigns, c)
	}
	runstats.SetItems(runstats.StageParsed, len(campaigns))
	runstats.SetEnrich(runstats.EnrichStats{Total: int64(fetched + failed), APICalled: int64(fetched + failed), Errors: int64(failed)})
	log.Infof("상세: 성공 %d, 실패 %d, 같은 키 중복 %d, 저장 대상 %d", fetched, failed, dupes, len(campaigns))

	if len(campaigns) == 0 {
		return fmt.Errorf("저장할 공고가 없습니다 (상세 %d건 실패)", failed)
	}
	if s.telemetry != nil {
		s.telemetry.AddCampaignsScraped(ctx, int64(len(campaigns)), PlatformName)
	}
	if err := s.save(ctx, campaigns); err != nil {
		return err
	}

	// 목록에서 사라진(마감·삭제) 공고 내리기. 상시모집은 마감일이 없어 cleanup 이 지우지 못한다.
	// 목록을 끝까지 읽었을 때만 한다 (중간 실패 시 멀쩡한 공고를 내리지 않도록).
	if s.store != nil {
		var keep []string
		for _, it := range open {
			keep = append(keep, DetailURL(it.Number))
		}
		n, err := s.store.SoftDeleteMissing(ctx, PlatformName, keep)
		if err != nil {
			return fmt.Errorf("사라진 공고 내리기 실패: %w", err)
		}
		log.Infof("목록에서 사라진 공고 %d건 내림 (soft delete)", n)
	}

	if total := fetched + failed; total > 0 && float64(failed)/float64(total) > maxDetailFailRatio {
		return fmt.Errorf("상세 실패 %d/%d건 (%.0f%% 초과)", failed, total, maxDetailFailRatio*100)
	}
	log.Infof("===== %s 수집 끝: %d건 =====", PlatformName, len(campaigns))
	return nil
}

// Scrape 전체 목록을 새 번호가 나오지 않을 때까지 (쪽 사이 대기)
func (s *Scraper) Scrape(ctx context.Context) ([]ListItem, error) {
	var all []ListItem
	seen := map[string]bool{}
	for page := 0; page < maxListPages; page++ {
		if page > 0 && !s.sleep(ctx, s.Config.Chehumdan.RequestDelay) {
			return nil, ctx.Err()
		}
		body, err := s.fetchPage(ctx, fmt.Sprintf("%s/html_file.php?start=%d&file=all_campaign.html", siteURL, page*pageSize))
		if err != nil {
			return nil, fmt.Errorf("목록 %d쪽 실패: %w", page+1, err)
		}
		added := 0
		for _, it := range ParseList(body) {
			if !seen[it.Number] {
				seen[it.Number] = true
				all = append(all, it)
				added++
			}
		}
		if added == 0 {
			break
		}
	}
	return all, nil
}

func (s *Scraper) fetchHTTP(ctx context.Context, url string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s 응답 %d", url, resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	return string(b), err
}

func (s *Scraper) mappedCategory(ctx context.Context, raw string) *int64 {
	if s.DB == nil || raw == "" {
		return nil
	}
	rawID, err := s.DB.GetOrCreateRawCategory(ctx, raw)
	if err != nil || rawID == nil {
		return nil
	}
	mapped, err := s.DB.FindMappedCategoryID(ctx, *rawID)
	if err != nil {
		return nil
	}
	return mapped
}

// DetailURL 공고 번호 → 상세 주소 (campaign.content_link)
func DetailURL(number string) string { return siteURL + "/detail.php?number=" + number }

var (
	thumbBox   = regexp.MustCompile(`<div class="thum-box">`)
	listNumber = regexp.MustCompile(`detail\.php\?number=(\d+)&(?:amp;)?category=(\d+)`)
	listStatus = regexp.MustCompile(`<span class="blink">([^<]*)</span>\s*<span[^>]*>\[([^\]]*)\]</span>`)
	listTitle  = regexp.MustCompile(`<p class="list-tit"><a[^>]*>([^<]*)</a>`)
)

// ParseList 목록 쪽 HTML → 공고 (한 쪽에 같은 공고가 두 번 나오면 한 번만)
func ParseList(body string) []ListItem {
	var out []ListItem
	seen := map[string]bool{}
	locs := thumbBox.FindAllStringIndex(body, -1)
	for i, loc := range locs {
		end := len(body)
		if i+1 < len(locs) {
			end = locs[i+1][0]
		}
		block := body[loc[0]:end]
		m := listNumber.FindStringSubmatch(block)
		st := listStatus.FindStringSubmatch(block)
		if m == nil || st == nil || seen[m[1]] {
			continue
		}
		seen[m[1]] = true
		it := ListItem{Number: m[1], Category: m[2], Status: clean(st[1]), Region: clean(st[2])}
		if t := listTitle.FindStringSubmatch(block); t != nil {
			it.Title = clean(t[1])
		}
		out = append(out, it)
	}
	return out
}

// OpenItems 모집 중인 공고만 (마감·종료 표시 제외)
func OpenItems(items []ListItem) []ListItem {
	var out []ListItem
	for _, it := range items {
		if strings.Contains(it.Status, "마감") || strings.Contains(it.Status, "종료") {
			continue
		}
		out = append(out, it)
	}
	return out
}

var (
	ogDesc      = regexp.MustCompile(`<meta property="og:description" content="([^"]*)"`)
	ogImage     = regexp.MustCompile(`<meta property="og:image" content="([^"]*)"`)
	offerBlock  = regexp.MustCompile(`(?s)<h3>제공내역</h3>\s*<p>\s*<span[^>]*>([^<]*)</span>\s*<span[^>]*>([^<]*)</span>`)
	applyPeriod = regexp.MustCompile(`모집신청기간 : <span[^>]*>([^<]*)</span>`)
	reviewSpan  = regexp.MustCompile(`체험 및 후기등록 : <span[^>]*>([^<]*)`)
	channelBox  = regexp.MustCompile(`(?s)<h3>모집체험단</h3>(.*?)</div>`)
	channelIcon = regexp.MustCompile(`img/icon_([a-z0-9_]+)_url\.png`)
	mapLatLng   = regexp.MustCompile(`daum\.maps\.LatLng\(\s*([0-9.]+)\s*,\s*([0-9.]+)\s*\)`)
	datePair    = regexp.MustCompile(`(\d{4}-\d{2}-\d{2})\s*~\s*(\d{4}-\d{2}-\d{2})`)
)

// ParseDetail 상세 HTML → 값 (못 찾은 값은 빈 값)
func ParseDetail(body string) Detail {
	var d Detail
	if m := ogDesc.FindStringSubmatch(body); m != nil {
		d.Title = clean(m[1])
	}
	if m := ogImage.FindStringSubmatch(body); m != nil {
		d.Image = strings.Replace(strings.TrimSpace(m[1]), "http://", "https://", 1)
	}
	if m := offerBlock.FindStringSubmatch(body); m != nil {
		d.OfferKind, d.Offer = clean(m[1]), clean(m[2])
	}
	if m := applyPeriod.FindStringSubmatch(body); m != nil {
		d.ApplyPeriod = clean(m[1])
	}
	if m := reviewSpan.FindStringSubmatch(body); m != nil {
		d.ReviewPeriod = clean(m[1])
	}
	if m := channelBox.FindStringSubmatch(body); m != nil {
		d.Channels = channels(channelIcon.FindAllStringSubmatch(m[1], -1))
	}
	if m := mapLatLng.FindStringSubmatch(body); m != nil {
		lat, err1 := strconv.ParseFloat(m[1], 64)
		lng, err2 := strconv.ParseFloat(m[2], 64)
		// 대한민국 범위 밖(0,0 등)은 좌표 없음으로 본다
		if err1 == nil && err2 == nil && lat > 33 && lat < 39 && lng > 124 && lng < 132 {
			d.Lat, d.Lng = &lat, &lng
		}
	}
	return d
}

var channelOrder = map[string]int{"blog": 1, "instagram": 2, "youtube": 3}

// channels 아이콘 이름 → 리뷰맵 채널 ("blog,instagram" 형식, inflexer 와 같음)
func channels(icons [][]string) []string {
	seen := map[string]bool{}
	var out []string
	for _, m := range icons {
		var ch string
		switch {
		case strings.Contains(m[1], "blog"):
			ch = "blog"
		case strings.Contains(m[1], "instagram"):
			ch = "instagram"
		case strings.Contains(m[1], "youtube"):
			ch = "youtube"
		default:
			continue
		}
		if !seen[ch] {
			seen[ch] = true
			out = append(out, ch)
		}
	}
	sort.Slice(out, func(i, j int) bool { return channelOrder[out[i]] < channelOrder[out[j]] })
	return out
}

// RawCategory 카테고리 번호 → 원본 카테고리 ("체험단닷컴>방문>맛집"), 모르는 번호는 "체험단닷컴>기타(1014)"
func RawCategory(id string) string {
	if name, ok := visitCategories[id]; ok {
		return rawCategoryPrefix + "방문>" + name
	}
	if name, ok := homeCategories[id]; ok {
		return rawCategoryPrefix + "재택>" + name
	}
	if id == "" {
		return ""
	}
	return rawCategoryPrefix + "기타(" + id + ")"
}

// ToCampaign 목록 + 상세 → 리뷰맵 캠페인. 마감이 지났거나 제목이 없으면 false
func ToCampaign(it ListItem, d Detail, now time.Time) (models.Campaign, bool) {
	title := firstNonEmpty(d.Title, strings.TrimSuffix(it.Title, "..."))
	if title == "" {
		return models.Campaign{}, false
	}
	link := DetailURL(it.Number)
	status := "active"
	channel := strings.Join(d.Channels, ",")
	if channel == "" {
		channel = "blog"
	}
	c := models.Campaign{
		Platform:        PlatformName,
		Source:          PlatformName,
		Title:           title,
		Company:         title,
		Offer:           firstNonEmpty(d.Offer, d.OfferKind),
		CampaignChannel: channel,
		ContentLink:     &link,
		CompanyLink:     &link,
		SearchText:      title,
		Status:          &status,
	}
	t := campaignType(it, title)
	c.CampaignType = &t
	if region := strings.TrimSpace(it.Region); region != "" && region != "재택" {
		c.Region = &region
	}
	if t == "방문형" && d.Lat != nil && d.Lng != nil {
		c.Lat, c.Lng = d.Lat, d.Lng
	}
	if d.Image != "" {
		c.ImgURL = &d.Image
	}

	if m := datePair.FindStringSubmatch(d.ApplyPeriod); m != nil {
		c.ApplyFrom = parseDate(m[1], false)
		c.ApplyDeadline = parseDate(m[2], true)
	} else {
		// "상시모집" 또는 기간을 못 읽음 → 상시모집으로 둔다 (목록에 모집 중으로 나온 공고만 여기 옴)
		open := AlwaysOpen
		c.ApplyDeadline = &open
	}
	if c.ApplyDeadline != nil && c.ApplyDeadline.Before(now) {
		return models.Campaign{}, false
	}
	if m := datePair.FindStringSubmatch(d.ReviewPeriod); m != nil {
		c.ReviewDeadline = parseDate(m[2], true)
	}
	return c, true
}

// campaignType 방문 카테고리 → 방문형, 재택 중 제목에 기자단 → 기자단, 나머지 재택 → 배송형
func campaignType(it ListItem, title string) string {
	if _, ok := visitCategories[it.Category]; ok && it.Region != "재택" {
		return "방문형"
	}
	if strings.Contains(title, "기자단") {
		return "기자단"
	}
	return "배송형"
}

// parseDate "2026-12-12" → KST 그날 00:00 (endOfDay 면 23:59:59)
func parseDate(v string, endOfDay bool) *time.Time {
	t, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(v), kst)
	if err != nil {
		return nil
	}
	if endOfDay {
		t = t.Add(24*time.Hour - time.Second)
	}
	return &t
}

var spaces = regexp.MustCompile(`\s+`)

func clean(s string) string {
	s = strings.ReplaceAll(html.UnescapeString(s), "\u00a0", " ")
	s = strings.ReplaceAll(s, "\ufeff", "")
	return strings.TrimSpace(spaces.ReplaceAllString(s, " "))
}

func firstNonEmpty(vs ...string) string {
	for _, v := range vs {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
