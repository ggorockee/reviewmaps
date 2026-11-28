// admindev: 관리자 화면(admin/) 로컬 개발용 API 서버.
// 운영 DB 없이 메모리 SQLite에 예시 데이터를 넣고 /admin/v1만 띄운다. 로그인은 개발용 로그인 버튼.
//
//	cd server && go run ./cmd/admindev        # :3000, 화면은 admin/에서 npm run dev (:3001)
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/ggorockee/reviewmaps/server/internal/admin"
	"github.com/ggorockee/reviewmaps/server/internal/adminapi"
	"github.com/ggorockee/reviewmaps/server/internal/database"
	"github.com/ggorockee/reviewmaps/server/internal/models"
)

func main() {
	addr := flag.String("addr", ":3000", "listen address")
	origin := flag.String("origin", "http://localhost:3001", "admin UI origin")
	flag.Parse()

	g, err := gorm.Open(sqlite.Open("file:admindev?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		log.Fatal(err)
	}
	if err := g.AutoMigrate(&models.User{}, &models.SocialAccount{}, &models.EmailVerification{}, &models.FCMDevice{},
		&models.Category{}, &models.Campaign{}, &models.Keyword{}, &models.KeywordAlert{}, &models.RawCategory{},
		&models.CategoryMapping{}, &models.AppSetting{}, &models.AppVersion{}, &models.AdConfig{},
		&models.RateLimitConfig{}, &models.AdminSession{}, &models.AdminAuditLog{},
		&models.CampaignStayDetail{}, &models.CampaignStayOverride{}); err != nil {
		log.Fatal(err)
	}
	g.Exec(`CREATE TABLE local_search_cache (title_hash text primary key, title text, category text)`)
	seed(g)

	db := &database.DB{DB: g}
	app := fiber.New()
	adminapi.Mount(app, &adminapi.Options{
		DB:        db,
		Allowlist: admin.ParseAllowlist("dev@review-maps.local"),
		Sessions:  &admin.Sessions{DB: g, TTL: 12 * time.Hour},
		Origin:    *origin,
		DevEmail:  "dev@review-maps.local",
		StayRun:   fakeStayRun{},
	})
	log.Printf("admindev: %s (UI origin %s)", *addr, *origin)
	log.Fatal(app.Listen(*addr))
}

func ptr[T any](v T) *T { return &v }

func seed(g *gorm.DB) {
	now := time.Now()
	names := []string{"맛집", "뷰티/헬스", "여행/숙박", "생활", "액티비티", "쇼핑", "반려동물", "문화"}
	cats := make([]models.Category, len(names))
	for i, n := range names {
		cats[i] = models.Category{Name: n, DisplayOrder: i + 1, CreatedAt: now}
		g.Create(&cats[i])
	}
	raws := []struct {
		text  string
		cat   int // 0이면 미매핑
		usage int
	}{
		{"음식점>한식>국밥", 1, 40}, {"음식점>한식>냉면", 1, 12}, {"음식점>카페", 1, 30}, {"미용>네일샵", 2, 9},
		{"1", 0, 120}, {"2", 0, 45}, {"음식점>한식>순대국", 0, 22}, {"음식점>일식>오마카세", 0, 8},
		{"미용>왁싱", 0, 5}, {"농업>곡물재배", 0, 1}, {"스포츠시설>파크골프장", 0, 3},
	}
	for i, r := range raws {
		rc := models.RawCategory{RawText: r.text, CreatedAt: now.Add(-time.Duration(i) * time.Hour)}
		g.Create(&rc)
		if r.cat > 0 {
			g.Create(&models.CategoryMapping{RawCategoryID: rc.ID, StandardCategoryID: cats[r.cat-1].ID})
		}
		for j := 0; j < r.usage; j++ {
			g.Exec(`INSERT INTO local_search_cache (title_hash, title, category) VALUES (?, ?, ?)`, fmt.Sprintf("%d-%d", i, j), "t", r.text)
		}
	}
	var users []models.User
	for i := 1; i <= 7; i++ {
		u := models.User{Username: fmt.Sprintf("user%d", i), Email: fmt.Sprintf("user%d@example.com", i), Password: "x",
			LoginMethod: []string{"google", "kakao", "apple", "email"}[i%4], Name: fmt.Sprintf("사용자%d", i), IsActive: i != 5,
			DateJoined: now.AddDate(0, 0, -i*3)}
		g.Create(&u)
		users = append(users, u)
		g.Create(&models.SocialAccount{UserID: u.ID, Provider: u.LoginMethod, ProviderUserID: fmt.Sprint(i), Email: ptr(u.Email), CreatedAt: u.DateJoined, UpdatedAt: u.DateJoined})
		g.Create(&models.FCMDevice{UserID: &u.ID, FCMToken: fmt.Sprintf("fcmtoken%02dabcdefghijklmnop", i), DeviceType: "ios", IsActive: true, CreatedAt: now, UpdatedAt: now})
	}
	for i := 0; i < 30; i++ {
		var cat *uint
		if i%2 == 0 {
			cat = &cats[i%len(cats)].ID
		}
		src := []string{"inflexer", "리뷰노트"}[i%2]
		c := models.Campaign{Platform: src, Source: &src, Company: fmt.Sprintf("가게 %d", i+1), Title: ptr(fmt.Sprintf("[체험] 가게 %d 방문 리뷰", i+1)),
			Offer: "2인 식사권", CategoryID: cat, ApplyDeadline: ptr(now.AddDate(0, 0, i%10)), ContentLink: ptr("https://example.com"),
			CreatedAt: now.Add(-time.Duration(i) * time.Hour), UpdatedAt: now}
		g.Create(&c)
		if i < 6 {
			kw := models.Keyword{UserID: &users[i].ID, Keyword: []string{"강남", "성수", "홍대", "네일", "카페", "부산"}[i], IsActive: i != 3, CreatedAt: now, UpdatedAt: now}
			g.Create(&kw)
			g.Create(&models.KeywordAlert{KeywordID: kw.ID, CampaignID: &c.ID, MatchedField: "title", IsRead: i%2 == 0, CreatedAt: now.AddDate(0, 0, -i*10), UpdatedAt: now})
		}
	}
	seedStay(g, cats, now)
	g.Create(&models.AppSetting{Key: "keyword_limit", Value: []byte("10"), Description: ptr("사용자당 키워드 최대 개수"), IsActive: true, CreatedAt: now, UpdatedAt: now})
	g.Create(&models.AppVersion{Platform: "ios", Version: "2.1.0", MinimumVersion: "2.0.0", IsActive: true})
	g.Create(&models.AppVersion{Platform: "android", Version: "2.1.0", MinimumVersion: "2.0.0", IsActive: true})
}

// seedStay 여행 상세 화면의 예시: 상세 요일, 7일 전부, 요일 없음, 상세 없는 숙소.
func seedStay(g *gorm.DB, cats []models.Category, now time.Time) {
	lodging := models.Category{Name: "숙박", DisplayOrder: len(cats) + 1, CreatedAt: now}
	g.Create(&lodging)
	samples := []struct {
		company, offer string
		possible       *string
		hasDetail      bool
	}{
		{"바다펜션", "오션뷰 1박 숙박권", ptr("월 / 화 / 수 / 목"), true},
		{"숲속스테이", "독채 1박", ptr("월 / 화 / 수 / 목 / 금 / 토 / 일"), true},
		{"호수글램핑", "글램핑 1박 (12월 5일 지정)", nil, true},
		{"산마루펜션", "평일 1박(조식 일요일 제외)", nil, false},
	}
	for i, s := range samples {
		link := fmt.Sprintf("https://example.com/campaigns/%d", 1000+i)
		src := "리뷰노트"
		c := models.Campaign{Platform: src, Source: &src, Company: s.company, Title: ptr("[숙박] " + s.company), Offer: s.offer,
			CategoryID: &lodging.ID, ContentLink: &link, CreatedAt: now.Add(time.Duration(i) * time.Minute), UpdatedAt: now}
		if s.hasDetail {
			fetched := now.Add(-time.Duration(i+1) * time.Hour)
			c.PossibleDays, c.DetailFetchedAt = s.possible, &fetched
			c.PossibleTime, c.SameDayVisit = ptr("오후 3시 ~ 오전 11시"), ptr(false)
			c.ReservationNotice = ptr("예약은 방문 3일 전까지 문자로 해 주세요.\n주말은 마감될 수 있습니다.")
			g.Create(&models.CampaignStayDetail{Platform: src, ContentLink: link, PossibleDays: s.possible,
				PossibleTime: c.PossibleTime, FetchedAt: fetched})
		}
		g.Create(&c)
	}
}

// fakeStayRun 로컬 화면 확인용 수집 상태 (운영은 Prometheus).
type fakeStayRun struct{}

func (fakeStayRun) StayRun(context.Context) (*adminapi.StayRun, error) {
	now := time.Now()
	return &adminapi.StayRun{Running: true, ProgressTotal: ptr(int64(8)), ProgressDone: ptr(int64(2)),
		ProgressErrors: ptr(int64(0)), NextRequestAt: ptr(now.Add(8 * time.Minute)), Target: ptr(int64(401)),
		Fetched: ptr(int64(230)), Reused: ptr(int64(171)), Errors: ptr(int64(0)), Missing: ptr(int64(0)),
		WithDays: ptr(int64(394)), SessionOK: ptr(true), SessionExpiresAt: ptr(now.Add(60 * time.Hour)),
		Blocked: ptr(false)}, nil
}
