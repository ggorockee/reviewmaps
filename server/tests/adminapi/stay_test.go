package adminapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ggorockee/reviewmaps/server/internal/adminapi"
	"github.com/ggorockee/reviewmaps/server/internal/models"
)

func str(s string) *string { return &s }

// seedStay 상세가 있는 숙소 1건(같은 링크의 숨긴 행 1건 포함)과 상세가 없는 숙소 1건.
func seedStay(t *testing.T, e *env) (detail, hidden, noDetail models.Campaign) {
	t.Helper()
	now := time.Now()
	cat := models.Category{Name: "숙박", CreatedAt: now}
	must(t, e.db.Create(&cat).Error)
	link := "https://example.test/campaigns/1"
	detail = models.Campaign{Platform: "리뷰노트", Company: "바다펜션", Offer: "1박", CategoryID: &cat.ID, ContentLink: &link,
		PossibleDays: str("월 / 화"), DetailFetchedAt: &now, CreatedAt: now, UpdatedAt: now}
	must(t, e.db.Create(&detail).Error)
	hidden = detail
	hidden.ID = 0
	must(t, e.db.Create(&hidden).Error)
	must(t, e.db.Delete(&hidden).Error)
	other := "https://example.test/campaigns/2"
	noDetail = models.Campaign{Platform: "리뷰노트", Company: "산속펜션", Offer: "평일 1박", CategoryID: &cat.ID,
		ContentLink: &other, CreatedAt: now, UpdatedAt: now}
	must(t, e.db.Create(&noDetail).Error)
	must(t, e.db.Create(&models.CampaignStayDetail{Platform: "리뷰노트", ContentLink: link,
		PossibleDays: str("월 / 화"), FetchedAt: now}).Error)
	return detail, hidden, noDetail
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func days(t *testing.T, e *env, id uint) (string, string) {
	t.Helper()
	var m models.Campaign
	must(t, e.db.Unscoped().Take(&m, id).Error)
	text := func(s *string) string {
		if s == nil {
			return ""
		}
		return *s
	}
	return text(m.PossibleDays), text(m.ImpossibleDays)
}

type stayList struct {
	Total int `json:"total"`
	Items []struct {
		Company string `json:"company"`
		Display string `json:"display"`
	} `json:"items"`
}

func list(t *testing.T, e *env, query, tok string) stayList {
	t.Helper()
	code, body, _ := e.do(t, "GET", "/admin/v1/stay/campaigns"+query, nil, tok)
	if code != 200 {
		t.Fatalf("list %s: %d %s", query, code, body)
	}
	var out stayList
	must(t, json.Unmarshal([]byte(body), &out))
	return out
}

func TestStayRequiresLogin(t *testing.T) {
	e := newEnv(t)
	for _, path := range []string{"/admin/v1/stay/status", "/admin/v1/stay/campaigns"} {
		if code, _, _ := e.do(t, "GET", path, nil, ""); code != 401 {
			t.Fatalf("%s: want 401, got %d", path, code)
		}
	}
	if code, _, _ := e.do(t, "PUT", "/admin/v1/stay/campaigns/1/override", map[string]any{"mode": "hide"}, ""); code != 401 {
		t.Fatalf("override without login: %d", code)
	}
}

func TestStayListAndStatus(t *testing.T) {
	e := newEnv(t)
	tok := e.login(t)
	seedStay(t, e)
	if got := list(t, e, "", tok); got.Total != 1 || got.Items[0].Display != "detail" {
		t.Fatalf("detail filter: %+v", got)
	}
	if got := list(t, e, "?filter=no_detail", tok); got.Total != 1 || got.Items[0].Company != "산속펜션" || got.Items[0].Display != "text" {
		t.Fatalf("no_detail filter: %+v", got)
	}
	if got := list(t, e, "?filter=all&q=산속", tok); got.Total != 1 {
		t.Fatalf("search: %+v", got)
	}
	if code, _, _ := e.do(t, "GET", "/admin/v1/stay/campaigns?filter=zzz", nil, tok); code != 400 {
		t.Fatalf("unknown filter: %d", code)
	}
	code, body, _ := e.do(t, "GET", "/admin/v1/stay/status", nil, tok)
	if code != 200 {
		t.Fatalf("status: %d %s", code, body)
	}
	for _, want := range []string{`"stored":1`, `"linked":1`, `"linked_with_days":1`, `"lodging_without_detail":1`,
		`"overrides":0`, `"overrides_not_applied":0`, `"run":null`, "설정되지 않았습니다"} {
		if !strings.Contains(body, want) {
			t.Fatalf("status missing %s: %s", want, body)
		}
	}
}

func TestStayOverrideHideManualAndRestore(t *testing.T) {
	e := newEnv(t)
	tok := e.login(t)
	detail, hidden, noDetail := seedStay(t, e)
	url := func(id uint) string { return fmt.Sprintf("/admin/v1/stay/campaigns/%d/override", id) }

	// 숨김: 7일 전부를 저장 (앱은 표시하지 않음), 같은 링크의 숨긴 행에도 반영
	code, body, _ := e.do(t, "PUT", url(detail.ID), map[string]any{"mode": "hide", "note": "날짜 지정 상품"}, tok)
	if code != 200 || !strings.Contains(body, `"display":"hidden"`) {
		t.Fatalf("hide: %d %s", code, body)
	}
	for _, id := range []uint{detail.ID, hidden.ID} {
		if p, i := days(t, e, id); p != "월 / 화 / 수 / 목 / 금 / 토 / 일" || i != "" {
			t.Fatalf("hidden values %d: %q %q", id, p, i)
		}
	}
	// 직접 입력: 순서를 정리하고 공휴일은 불가에만
	code, body, _ = e.do(t, "PUT", url(detail.ID), map[string]any{"mode": "manual",
		"possible_days": []string{"목", "월"}, "impossible_days": []string{"공휴일", "토"}}, tok)
	if code != 200 || !strings.Contains(body, `"display":"manual"`) {
		t.Fatalf("manual: %d %s", code, body)
	}
	if p, i := days(t, e, detail.ID); p != "월 / 목" || i != "토 / 공휴일" {
		t.Fatalf("manual values: %q %q", p, i)
	}
	var n int64
	e.db.Model(&models.CampaignStayOverride{}).Count(&n)
	if n != 1 {
		t.Fatalf("override rows: %d", n)
	}
	// 수집이 campaign 값을 다시 덮어쓰면 "반영 안 됨"으로 보인다
	e.db.Model(&models.Campaign{}).Where("id = ?", detail.ID).UpdateColumn("possible_days", "화")
	if _, status, _ := e.do(t, "GET", "/admin/v1/stay/status", nil, tok); !strings.Contains(status, `"overrides_not_applied":1`) {
		t.Fatalf("not applied: %s", status)
	}
	// 되돌리기: 수집한 상세 값으로
	code, body, _ = e.do(t, "DELETE", url(detail.ID), nil, tok)
	if code != 200 || !strings.Contains(body, `"display":"detail"`) {
		t.Fatalf("restore: %d %s", code, body)
	}
	if p, i := days(t, e, detail.ID); p != "월 / 화" || i != "" {
		t.Fatalf("restored: %q %q", p, i)
	}
	if code, _, _ := e.do(t, "DELETE", url(detail.ID), nil, tok); code != 404 {
		t.Fatalf("delete twice: %d", code)
	}
	// 상세가 없는 공고도 숨길 수 있고, 되돌리면 비워진다
	if code, body, _ := e.do(t, "PUT", url(noDetail.ID), map[string]any{"mode": "hide"}, tok); code != 200 {
		t.Fatalf("hide without detail: %d %s", code, body)
	}
	if code, _, _ := e.do(t, "DELETE", url(noDetail.ID), nil, tok); code != 200 {
		t.Fatalf("restore without detail: %d", code)
	}
	if p, i := days(t, e, noDetail.ID); p != "" || i != "" {
		t.Fatalf("cleared: %q %q", p, i)
	}
	var logs int64
	e.db.Model(&models.AdminAuditLog{}).Where("entity = ?", "stay_override").Count(&logs)
	if logs != 5 {
		t.Fatalf("audit logs: %d", logs)
	}
}

func TestStayOverrideValidation(t *testing.T) {
	e := newEnv(t)
	tok := e.login(t)
	detail, _, _ := seedStay(t, e)
	url := fmt.Sprintf("/admin/v1/stay/campaigns/%d/override", detail.ID)
	for name, body := range map[string]map[string]any{
		"unknown mode":     {"mode": "x"},
		"no days":          {"mode": "manual"},
		"unknown day":      {"mode": "manual", "possible_days": []string{"월요"}},
		"holiday possible": {"mode": "manual", "possible_days": []string{"공휴일"}},
		"both":             {"mode": "manual", "possible_days": []string{"월"}, "impossible_days": []string{"월"}},
		"all week":         {"mode": "manual", "possible_days": []string{"월", "화", "수", "목", "금", "토", "일"}},
		"note too long":    {"mode": "hide", "note": strings.Repeat("가", 501)},
	} {
		if code, res, _ := e.do(t, "PUT", url, body, tok); code != 400 {
			t.Fatalf("%s: want 400, got %d %s", name, code, res)
		}
	}
	if p, _ := days(t, e, detail.ID); p != "월 / 화" {
		t.Fatalf("rejected request changed data: %q", p)
	}
	if code, _, _ := e.do(t, "PUT", "/admin/v1/stay/campaigns/9999/override", map[string]any{"mode": "hide"}, tok); code != 404 {
		t.Fatalf("missing campaign: %d", code)
	}
}

func TestStayRefetch(t *testing.T) {
	e := newEnv(t)
	tok := e.login(t)
	detail, _, noDetail := seedStay(t, e)
	url := func(id uint) string { return fmt.Sprintf("/admin/v1/stay/campaigns/%d/refetch", id) }
	if code, body, _ := e.do(t, "POST", url(detail.ID), nil, tok); code != 200 || !strings.Contains(body, "refetch_requested_at") {
		t.Fatalf("refetch: %d %s", code, body)
	}
	if code, _, _ := e.do(t, "POST", url(noDetail.ID), nil, tok); code != 409 {
		t.Fatalf("refetch without detail: %d", code)
	}
	if _, status, _ := e.do(t, "GET", "/admin/v1/stay/status", nil, tok); !strings.Contains(status, `"refetch_pending":1`) {
		t.Fatalf("pending: %s", status)
	}
}

func TestPrometheusStayRun(t *testing.T) {
	result := `{"status":"success","data":{"result":[
		{"metric":{"__name__":"reviewmaps_scraper_running"},"value":[0,"1"]},
		{"metric":{"__name__":"reviewmaps_scraper_detail_progress_done"},"value":[0,"2"]},
		{"metric":{"__name__":"reviewmaps_scraper_detail_progress_total"},"value":[0,"8"]},
		{"metric":{"__name__":"reviewmaps_scraper_last_run_detail","type":"with_days"},"value":[0,"394"]},
		{"metric":{"__name__":"reviewmaps_scraper_detail_session_ok"},"value":[0,"1"]},
		{"metric":{"__name__":"reviewmaps_scraper_detail_session_expiry_timestamp_seconds"},"value":[0,"1797064988"]}]}}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("query") == "" {
			w.WriteHeader(400)
			return
		}
		_, _ = io.WriteString(w, result)
	}))
	defer srv.Close()
	run, err := (&adminapi.PrometheusStayRun{URL: srv.URL}).StayRun(context.Background())
	must(t, err)
	if !run.Running || *run.ProgressDone != 2 || *run.ProgressTotal != 8 || *run.WithDays != 394 || !*run.SessionOK ||
		run.SessionExpiresAt.Unix() != 1797064988 || run.Missing != nil || run.LastSuccess != nil {
		t.Fatalf("run: %+v", run)
	}
	result = `{"status":"success","data":{"result":[]}}`
	if _, err := (&adminapi.PrometheusStayRun{URL: srv.URL}).StayRun(context.Background()); err == nil {
		t.Fatal("empty metrics must be an error")
	}
	srv.Close()
	_, err = (&adminapi.PrometheusStayRun{URL: srv.URL}).StayRun(context.Background())
	if err == nil || errors.Is(err, context.Canceled) {
		t.Fatalf("unreachable: %v", err)
	}
}
