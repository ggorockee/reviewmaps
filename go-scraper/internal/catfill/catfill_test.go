package catfill

import (
	"context"
	"errors"
	"testing"

	"github.com/ggorockee/reviewmaps/go-scraper/pkg/models"
)

func ptr[T any](v T) *T { return &v }

func visit(title string, cat *int64) models.Campaign {
	return models.Campaign{Title: title, CampaignType: ptr("방문형"), CategoryID: cat}
}

func TestApplyFillsOnlyEmptyVisitCampaigns(t *testing.T) {
	campaigns := []models.Campaign{
		visit("가게A", nil),                       // 캐시·매핑 있음 → 채움
		visit("가게B", ptr(int64(9))),             // 이미 카테고리 있음 → 그대로
		visit("가게C", nil),                       // 캐시 있으나 매핑 없음
		visit("가게D", nil),                       // 캐시 없음
		{Title: "배송", CampaignType: ptr("배송형")}, // 방문형 아님
		visit("가게A", nil),                       // 같은 제목 두 번째 공고도 채움
		visit("가게E", nil),                       // 매핑 없는 같은 원문 → 한 번만 보고
	}
	texts := map[string]string{"가게A": "음식점>한식", "가게B": "음식점>한식", "가게C": "카페,디저트>베이커리", "가게E": "카페,디저트>베이커리", "배송": "음식점>한식"}
	mapping := map[string]int64{"음식점>한식": 1}

	r := Apply(campaigns, texts, mapping)

	if r.Candidates != 5 || r.CacheFound != 4 || r.Filled != 2 {
		t.Fatalf("결과 = %+v", r)
	}
	if len(r.Unmapped) != 1 || r.Unmapped[0] != "카페,디저트>베이커리" {
		t.Fatalf("매핑 없는 원문 = %v", r.Unmapped)
	}
	if *campaigns[0].CategoryID != 1 || *campaigns[5].CategoryID != 1 {
		t.Fatal("가게A가 채워지지 않음")
	}
	if *campaigns[1].CategoryID != 9 {
		t.Fatal("기존 카테고리를 덮어씀")
	}
	if campaigns[2].CategoryID != nil || campaigns[3].CategoryID != nil || campaigns[4].CategoryID != nil {
		t.Fatal("채우면 안 되는 공고가 채워짐")
	}
	// 같은 ID 포인터를 공유하지 않아야 한 공고를 고쳐도 다른 공고가 바뀌지 않음
	if campaigns[0].CategoryID == campaigns[5].CategoryID {
		t.Fatal("포인터 공유")
	}
}

func TestTitlesAreUniqueTargets(t *testing.T) {
	got := Titles([]models.Campaign{visit("가", nil), visit("가", nil), visit("나", ptr(int64(1))), visit("", nil)})
	if len(got) != 1 || got[0] != "가" {
		t.Fatalf("Titles = %v", got)
	}
}

type fakeStore struct {
	texts      map[string]string
	mapping    map[string]int64
	textsErr   error
	registered []string
}

func (f *fakeStore) CachedCategoryTexts(_ context.Context, _ []string) (map[string]string, error) {
	return f.texts, f.textsErr
}
func (f *fakeStore) CategoryMappingsByText(_ context.Context) (map[string]int64, error) {
	return f.mapping, nil
}
func (f *fakeStore) GetOrCreateRawCategory(_ context.Context, raw string) (*int64, error) {
	f.registered = append(f.registered, raw)
	return ptr(int64(1)), nil
}

func TestFillRegistersUnmappedAndSurvivesErrors(t *testing.T) {
	store := &fakeStore{texts: map[string]string{"가": "새원문"}, mapping: map[string]int64{}}
	campaigns := []models.Campaign{visit("가", nil)}
	r, err := Fill(context.Background(), store, campaigns)
	if err != nil || r.Filled != 0 || len(store.registered) != 1 || store.registered[0] != "새원문" {
		t.Fatalf("r=%+v err=%v registered=%v", r, err, store.registered)
	}

	broken := &fakeStore{textsErr: errors.New("db down")}
	campaigns = []models.Campaign{visit("가", nil)}
	if _, err := Fill(context.Background(), broken, campaigns); err == nil {
		t.Fatal("에러를 돌려줘야 함")
	}
	if campaigns[0].CategoryID != nil {
		t.Fatal("실패했는데 공고가 바뀜")
	}

	// 대상이 없으면 DB를 부르지 않음
	if r, err := Fill(context.Background(), broken, nil); err != nil || r.Candidates != 0 {
		t.Fatalf("빈 입력 r=%+v err=%v", r, err)
	}
}
