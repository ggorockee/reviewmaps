package chehumdan

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ggorockee/reviewmaps/go-scraper/internal/config"
	"github.com/ggorockee/reviewmaps/go-scraper/internal/scraper"
	"github.com/ggorockee/reviewmaps/go-scraper/pkg/models"
)

// testdata 는 2026-12-08 체험단닷컴 실제 페이지 (상세의 신청자 목록은 개인정보라 지움)
//
//	list.html          전체 목록 1쪽
//	detail_dated.html  23297 기간 있는 방문 공고 (경기 포천, 2026-12-03 ~ 2026-12-12)
//	detail_always.html 23299 상시모집 방문 공고 (좌표 있음)
//	detail_home.html   9952 상시모집 재택 기자단 (좌표 없음)
func read(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

var testNow = time.Date(2026, 12, 8, 21, 0, 0, 0, kst)

func TestParseListRealPage(t *testing.T) {
	items := ParseList(read(t, "list.html"))
	if len(items) != 40 {
		t.Fatalf("한 쪽 40건 기대 (같은 공고 두 번 나오는 것 제외), got %d", len(items))
	}
	var found *ListItem
	for i := range items {
		if items[i].Number == "23297" {
			found = &items[i]
		}
	}
	if found == nil {
		t.Fatal("23297 없음")
	}
	if found.Category != "893" || found.Region != "경기도 포천시" || !strings.HasPrefix(found.Status, "모집중") {
		t.Errorf("목록 값: %+v", *found)
	}
	if !strings.HasPrefix(found.Title, "피부관리 체험단") {
		t.Errorf("목록 제목: %q", found.Title)
	}
}

func TestOpenItemsSkipsClosed(t *testing.T) {
	got := OpenItems([]ListItem{{Number: "1", Status: "상시모집"}, {Number: "2", Status: "모집마감"}, {Number: "3", Status: "모집중 D-2"}, {Number: "4", Status: "베스트발표 종료"}})
	if len(got) != 2 || got[0].Number != "1" || got[1].Number != "3" {
		t.Errorf("모집 중만: %+v", got)
	}
}

func TestDatedVisitCampaign(t *testing.T) {
	d := ParseDetail(read(t, "detail_dated.html"))
	if d.Title != "피부관리 체험단 모집합니다" || d.OfferKind != "선제공" || d.Offer != "10만원" {
		t.Errorf("제목·제공: %+v", d)
	}
	if d.ApplyPeriod != "2026-12-03 ~ 2026-12-12" || d.ReviewPeriod != "2026-12-14 ~ 2026-12-31" {
		t.Errorf("기간: %q / %q", d.ApplyPeriod, d.ReviewPeriod)
	}
	if d.Lat == nil || *d.Lat < 37.8 || *d.Lat > 37.9 {
		t.Errorf("좌표: %v", d.Lat)
	}
	c, ok := ToCampaign(ListItem{Number: "23297", Category: "893", Region: "경기도 포천시"}, d, testNow)
	if !ok {
		t.Fatal("저장 대상이어야 함")
	}
	if c.Platform != "체험단닷컴" || *c.CampaignType != "방문형" || *c.Region != "경기도 포천시" || c.Lat == nil {
		t.Errorf("방문형: %+v", c)
	}
	if *c.ContentLink != "https://chehumdan.com/detail.php?number=23297" || !strings.HasPrefix(*c.ImgURL, "https://chehumdan.com/mallimg/") {
		t.Errorf("링크·이미지: %s %s", *c.ContentLink, *c.ImgURL)
	}
	if want := time.Date(2026, 12, 12, 23, 59, 59, 0, kst); !c.ApplyDeadline.Equal(want) {
		t.Errorf("마감 KST 23:59:59: %v", c.ApplyDeadline)
	}
	if want := time.Date(2026, 12, 31, 23, 59, 59, 0, kst); !c.ReviewDeadline.Equal(want) {
		t.Errorf("후기 마감: %v", c.ReviewDeadline)
	}
	if c.CampaignChannel != "blog" {
		t.Errorf("채널: %q", c.CampaignChannel)
	}
	if _, ok := ToCampaign(ListItem{Number: "23297", Category: "893"}, d, time.Date(2026, 12, 13, 0, 0, 1, 0, kst)); ok {
		t.Error("마감이 지나면 제외")
	}
}

func TestAlwaysOpenVisitCampaign(t *testing.T) {
	d := ParseDetail(read(t, "detail_always.html"))
	if d.ApplyPeriod != "상시모집" || d.Offer != "자연/콤보 눈썹 시술권 제공" || d.Lat == nil {
		t.Errorf("상시 방문: %+v", d)
	}
	c, ok := ToCampaign(ListItem{Number: "23299", Category: "893", Region: "경기도 광주시"}, d, testNow)
	if !ok || !c.ApplyDeadline.Equal(AlwaysOpen) || c.ApplyFrom != nil || c.ReviewDeadline != nil {
		t.Errorf("상시모집 마감 = AlwaysOpen: %v %+v", ok, c.ApplyDeadline)
	}
}

func TestHomeReporterCampaign(t *testing.T) {
	d := ParseDetail(read(t, "detail_home.html"))
	if d.Lat != nil {
		t.Errorf("재택은 좌표 없음: %v", *d.Lat)
	}
	c, ok := ToCampaign(ListItem{Number: "9952", Category: "1013", Region: "재택", Title: "[기자단]원고료5만원+우수상금! ..."}, d, testNow)
	if !ok {
		t.Fatal("저장 대상")
	}
	if *c.CampaignType != "기자단" || c.Region != nil || c.Lat != nil {
		t.Errorf("재택 기자단: type=%s region=%v", *c.CampaignType, c.Region)
	}
	if !strings.Contains(c.Offer, "원고료 5만원") {
		t.Errorf("제공: %q", c.Offer)
	}
	if RawCategory("1013") != "체험단닷컴>재택>디지털" || RawCategory("890") != "체험단닷컴>방문>맛집" || RawCategory("1014") != "체험단닷컴>기타(1014)" {
		t.Error("원본 카테고리 이름")
	}
}

func TestChannelsOrder(t *testing.T) {
	got := channels([][]string{{"", "youtube"}, {"", "etc_blog1"}, {"", "instagram"}, {"", "etc_blog2"}})
	if strings.Join(got, ",") != "blog,instagram,youtube" {
		t.Errorf("채널 순서·중복: %v", got)
	}
}

type fakeStore struct {
	keep  []string
	calls int
}

func (f *fakeStore) SoftDeleteMissing(_ context.Context, _ string, keep []string) (int64, error) {
	f.calls++
	f.keep = keep
	return 3, nil
}

// newTestScraper 목록 1쪽(실제) → 2쪽 빈 쪽, 상세는 번호와 상관없이 detail 파일 하나로 응답
func newTestScraper(t *testing.T, detail string, failNumbers map[string]bool) (*Scraper, *fakeStore, *[]models.Campaign) {
	list, page := read(t, "list.html"), read(t, detail)
	st := &fakeStore{}
	var saved []models.Campaign
	s := &Scraper{
		BaseScraper: &scraper.BaseScraper{Config: &config.Config{Chehumdan: config.ChehumdanConfig{Enabled: true}}},
		store:       st,
		sleep:       func(context.Context, time.Duration) bool { return true },
		now:         func() time.Time { return testNow },
		save: func(_ context.Context, cs []models.Campaign) error {
			saved = cs
			return nil
		},
	}
	s.fetchPage = func(_ context.Context, url string) (string, error) {
		switch {
		case strings.Contains(url, "start=0&"):
			return list, nil
		case strings.Contains(url, "all_campaign"):
			return list, nil // 같은 쪽 → 새 번호 없음 → 목록 끝
		}
		for n := range failNumbers {
			if strings.HasSuffix(url, "="+n) {
				return "", errors.New("timeout")
			}
		}
		return page, nil
	}
	return s, st, &saved
}

func TestRunSavesAndPrunesMissing(t *testing.T) {
	s, st, saved := newTestScraper(t, "detail_always.html", nil)
	if err := s.Run(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	// 상세를 한 파일로 답하므로 모든 공고의 저장 키가 같다 → 1건만 저장 (DB 고유 제약 위반 방지)
	if len(*saved) != 1 || st.calls != 1 || len(st.keep) != len(OpenItems(ParseList(read(t, "list.html")))) {
		t.Errorf("저장 %d건, 내리기 호출 %d, 남길 링크 %d", len(*saved), st.calls, len(st.keep))
	}
}

func TestRunFailsWhenManyDetailsFail(t *testing.T) {
	fail := map[string]bool{}
	for i, it := range ParseList(read(t, "list.html")) {
		if i < 15 {
			fail[it.Number] = true
		}
	}
	s, _, _ := newTestScraper(t, "detail_always.html", fail)
	if err := s.Run(context.Background(), nil); err == nil || !strings.Contains(err.Error(), "상세 실패") {
		t.Errorf("상세 실패 20%% 초과는 오류: %v", err)
	}
}

func TestRunRefusesTinyList(t *testing.T) {
	st := &fakeStore{}
	s := &Scraper{
		BaseScraper: &scraper.BaseScraper{Config: &config.Config{Chehumdan: config.ChehumdanConfig{Enabled: true}}},
		store:       st,
		sleep:       func(context.Context, time.Duration) bool { return true },
		now:         func() time.Time { return testNow },
		fetchPage:   func(context.Context, string) (string, error) { return "<html>점검 중</html>", nil },
		save:        func(context.Context, []models.Campaign) error { t.Error("저장하면 안 됨"); return nil },
	}
	if err := s.Run(context.Background(), nil); err == nil || st.calls != 0 {
		t.Errorf("목록이 비면 저장·내리기 없이 오류: err=%v calls=%d", err, st.calls)
	}
}

func TestDisabledDoesNothing(t *testing.T) {
	s := &Scraper{BaseScraper: &scraper.BaseScraper{Config: &config.Config{}}}
	if err := s.Run(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
}
