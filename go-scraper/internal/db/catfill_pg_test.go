package db

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// 실제 PostgreSQL로 캐시·매핑 조회를 확인한다. CATFILL_PG_URL 이 있을 때만 실행 (임시 DB 사용, 운영 DB 금지).
func TestCatfillQueriesOnPostgres(t *testing.T) {
	url := os.Getenv("CATFILL_PG_URL")
	if url == "" {
		t.Skip("CATFILL_PG_URL 없음")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	d := &DB{Pool: pool}
	for _, q := range []string{
		`DROP TABLE IF EXISTS category_mappings, raw_categories, local_search_cache`,
		`CREATE TABLE raw_categories (id bigserial PRIMARY KEY, raw_text text NOT NULL UNIQUE)`,
		`CREATE TABLE category_mappings (id bigserial PRIMARY KEY, raw_category_id bigint NOT NULL UNIQUE, standard_category_id bigint NOT NULL)`,
		`CREATE TABLE local_search_cache (title_hash bytea PRIMARY KEY, title text, address text, lat numeric, lng numeric, category text, updated_at timestamptz DEFAULT now() - interval '90 days')`,
		`INSERT INTO raw_categories (raw_text) VALUES ('음식점>한식'), ('카페,디저트')`,
		`INSERT INTO category_mappings (raw_category_id, standard_category_id) SELECT id, 3 FROM raw_categories WHERE raw_text = '음식점>한식'`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	// 2,500개 제목으로 1000개 묶음 경계를 넘김. 오래된 캐시(90일 전)도 읽어야 함
	var titles []string
	for i := 0; i < 2500; i++ {
		title := fmt.Sprintf("가게%d", i)
		titles = append(titles, title)
		if i%1000 == 999 || i == 5 {
			if _, err := pool.Exec(ctx, `INSERT INTO local_search_cache (title_hash, title, category) VALUES ($1, $2, '음식점>한식')`, sha1Hash(title), title); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := pool.Exec(ctx, `INSERT INTO local_search_cache (title_hash, title, category) VALUES ($1, '빈카테고리', '')`, sha1Hash("빈카테고리")); err != nil {
		t.Fatal(err)
	}
	texts, err := d.CachedCategoryTexts(ctx, append(titles, "빈카테고리"))
	if err != nil {
		t.Fatal(err)
	}
	if len(texts) != 3 || texts["가게5"] != "음식점>한식" || texts["가게1999"] != "음식점>한식" {
		t.Fatalf("texts = %v", texts)
	}
	mapping, err := d.CategoryMappingsByText(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(mapping) != 1 || mapping["음식점>한식"] != 3 {
		t.Fatalf("mapping = %v", mapping)
	}
}
