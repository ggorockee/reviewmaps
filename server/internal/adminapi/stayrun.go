package adminapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// stayRunQuery go-scraper reviewnote-detail 이 Pushgateway 에 올린 지표.
const stayRunQuery = `{__name__=~"reviewmaps_scraper_.*",scraper="reviewnote-detail"}`

// PrometheusStayRun Prometheus HTTP API(읽기)로 상세 수집 상태를 읽는다.
type PrometheusStayRun struct {
	URL    string
	Client *http.Client
}

// StayRun 지표가 하나도 없으면 실패 (비어 있는 상태를 정상처럼 보이지 않게).
func (p *PrometheusStayRun) StayRun(ctx context.Context) (*StayRun, error) {
	client := p.Client
	if client == nil {
		client = &http.Client{Timeout: 3 * time.Second}
	}
	u := strings.TrimRight(p.URL, "/") + "/api/v1/query?query=" + url.QueryEscape(stayRunQuery)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, errors.New("잘못된 Prometheus 주소")
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, errors.New("지표 서버(Prometheus)에 연결할 수 없음")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("지표 서버(Prometheus) 응답 %d", resp.StatusCode)
	}
	var body struct {
		Data struct {
			Result []struct {
				Metric map[string]string `json:"metric"`
				Value  [2]any            `json:"value"`
			} `json:"result"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, errors.New("지표 서버(Prometheus) 응답을 읽을 수 없음")
	}
	values := map[string]float64{}
	for _, r := range body.Data.Result {
		text, _ := r.Value[1].(string)
		v, err := strconv.ParseFloat(text, 64)
		if err != nil {
			continue
		}
		name := strings.TrimPrefix(r.Metric["__name__"], "reviewmaps_scraper_")
		if t := r.Metric["type"]; name == "last_run_detail" && t != "" {
			name += ":" + t
		}
		values[name] = v
	}
	if len(values) == 0 {
		return nil, errors.New("상세 수집 지표가 없음")
	}
	return stayRunFrom(values), nil
}

func stayRunFrom(values map[string]float64) *StayRun {
	number := func(name string) *int64 {
		v, ok := values[name]
		if !ok {
			return nil
		}
		n := int64(v)
		return &n
	}
	flag := func(name string) *bool {
		v, ok := values[name]
		if !ok {
			return nil
		}
		b := v == 1
		return &b
	}
	at := func(name string) *time.Time {
		v, ok := values[name]
		if !ok || v <= 0 {
			return nil
		}
		t := time.Unix(int64(v), 0)
		return &t
	}
	return &StayRun{
		Running:          values["running"] == 1,
		StartedAt:        at("run_started_timestamp_seconds"),
		LastRunAt:        at("last_run_timestamp_seconds"),
		LastSuccess:      flag("last_run_success"),
		ProgressTotal:    number("detail_progress_total"),
		ProgressDone:     number("detail_progress_done"),
		ProgressErrors:   number("detail_progress_errors"),
		NextRequestAt:    at("detail_progress_next_timestamp_seconds"),
		Target:           number("last_run_detail:target"),
		Fetched:          number("last_run_detail:fetched"),
		Reused:           number("last_run_detail:reused"),
		Errors:           number("last_run_detail:error"),
		Missing:          number("last_run_detail:missing"),
		WithDays:         number("last_run_detail:with_days"),
		SessionOK:        flag("detail_session_ok"),
		SessionExpiresAt: at("detail_session_expiry_timestamp_seconds"),
		Blocked:          flag("detail_blocked"),
	}
}
