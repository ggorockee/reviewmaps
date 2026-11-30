// Package catfill 보강(장소 검색)을 거치지 않은 방문형 공고에 카테고리를 채운다.
//
// 카테고리 매핑은 원래 보강 단계(좌표 없는 방문형만)에서만 적용됐다. inflexer는 목록에서 좌표를 받아
// 방문형 대부분이 보강을 건너뛰어 카테고리가 비었다(2026-12-01 조사: 활성 방문형 11,383건 중 10,407건).
// 이전에 장소 검색을 한 기록(local_search_cache)의 카테고리 원문이 있으면 API 호출 없이 매핑을 적용한다.
package catfill

import (
	"context"

	"github.com/ggorockee/reviewmaps/go-scraper/pkg/models"
)

// Store 카테고리 채우기에 필요한 DB 조회.
type Store interface {
	// CachedCategoryTexts 제목 → 장소 검색 캐시의 카테고리 원문
	CachedCategoryTexts(ctx context.Context, titles []string) (map[string]string, error)
	// CategoryMappingsByText 원본 카테고리 문구 → 표준 카테고리 ID
	CategoryMappingsByText(ctx context.Context) (map[string]int64, error)
	// GetOrCreateRawCategory 관리자가 매핑할 수 있게 원본 카테고리를 등록
	GetOrCreateRawCategory(ctx context.Context, rawText string) (*int64, error)
}

// Result 채운 결과 (로그·테스트용).
type Result struct {
	Candidates int      // 카테고리가 빈 방문형 공고
	CacheFound int      // 그중 캐시에 카테고리 원문이 있는 공고
	Filled     int      // 매핑으로 채운 공고
	Unmapped   []string // 캐시에는 있으나 매핑이 없는 원문 (중복 제거)
}

func isVisitWithoutCategory(c *models.Campaign) bool {
	return c.CategoryID == nil && c.Title != "" && c.CampaignType != nil && *c.CampaignType == "방문형"
}

// Titles 채울 대상 공고의 제목 (중복 제거).
func Titles(campaigns []models.Campaign) []string {
	seen := map[string]bool{}
	var out []string
	for i := range campaigns {
		c := &campaigns[i]
		if isVisitWithoutCategory(c) && !seen[c.Title] {
			seen[c.Title] = true
			out = append(out, c.Title)
		}
	}
	return out
}

// Apply 캐시 원문과 매핑으로 카테고리가 빈 방문형 공고를 채운다. 이미 카테고리가 있는 공고는 건드리지 않는다.
func Apply(campaigns []models.Campaign, texts map[string]string, mapping map[string]int64) Result {
	var r Result
	unmapped := map[string]bool{}
	for i := range campaigns {
		c := &campaigns[i]
		if !isVisitWithoutCategory(c) {
			continue
		}
		r.Candidates++
		text, ok := texts[c.Title]
		if !ok || text == "" {
			continue
		}
		r.CacheFound++
		if id, ok := mapping[text]; ok {
			v := id
			c.CategoryID = &v
			r.Filled++
		} else if !unmapped[text] {
			unmapped[text] = true
			r.Unmapped = append(r.Unmapped, text)
		}
	}
	return r
}

// Fill DB에서 캐시·매핑을 읽어 Apply하고, 매핑이 없는 원문은 원본 카테고리로 등록한다.
// 실패해도 수집을 멈추지 않도록 에러는 돌려주기만 하고 공고는 그대로 둔다.
func Fill(ctx context.Context, store Store, campaigns []models.Campaign) (Result, error) {
	titles := Titles(campaigns)
	if len(titles) == 0 {
		return Result{}, nil
	}
	texts, err := store.CachedCategoryTexts(ctx, titles)
	if err != nil {
		return Result{}, err
	}
	mapping, err := store.CategoryMappingsByText(ctx)
	if err != nil {
		return Result{}, err
	}
	r := Apply(campaigns, texts, mapping)
	for _, text := range r.Unmapped {
		if _, err := store.GetOrCreateRawCategory(ctx, text); err != nil {
			return r, err
		}
	}
	return r, nil
}
