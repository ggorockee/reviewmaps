package models

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestCampaignJSONHidesAlwaysOpenDeadline(t *testing.T) {
	far := time.Date(2099, 12, 31, 23, 59, 59, 0, time.UTC)
	soon := time.Now().Add(72 * time.Hour)

	b, err := json.Marshal(Campaign{ID: 1, Platform: "체험단닷컴", ApplyDeadline: &far})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "apply_deadline") {
		t.Errorf("상시모집은 apply_deadline 없이: %s", b)
	}

	b, _ = json.Marshal(Campaign{ID: 2, ApplyDeadline: &soon})
	if !strings.Contains(string(b), "apply_deadline") {
		t.Errorf("일반 마감일은 그대로: %s", b)
	}

	// 다른 구조체 안(알림의 campaign)과 포인터에서도 같은 규칙
	b, _ = json.Marshal(struct {
		Campaign *Campaign `json:"campaign"`
	}{&Campaign{ID: 3, ApplyDeadline: &far}})
	if strings.Contains(string(b), "apply_deadline") {
		t.Errorf("포인터로 감싸도 숨김: %s", b)
	}
}
