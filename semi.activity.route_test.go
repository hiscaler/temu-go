package temu

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/hiscaler/temu-go/config"
	"github.com/hiscaler/temu-go/entity"
	"github.com/hiscaler/temu-go/normal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSemiActivityQueryRoutes(t *testing.T) {
	regions := map[string]string{
		entity.ChinaRegion:         "https://openapi.kuajingmaihuo.com/openapi/router",
		entity.AmericanRegion:      "https://openapi-b-us.temu.com/openapi/router",
		entity.EuropeanUnionRegion: "https://openapi-b-eu.temu.com/openapi/router",
		entity.GlobalRegion:        "https://openapi-b-global.temu.com/openapi/router",
	}
	for region, expected := range regions {
		for _, method := range []string{"bg.promotion.activity.query", "bg.promotion.activity.candidate.goods.query"} {
			t.Run(region+"/"+method, func(t *testing.T) {
				assert.Equal(t, expected, baseUrl(method, region, prodEnv, nil))
			})
		}
	}
}

func TestSemiActivityReadOnlyProduction(t *testing.T) {
	if os.Getenv("TEMU_ACTIVITY_READONLY_TEST") != "1" {
		t.Skip("set TEMU_ACTIVITY_READONLY_TEST=1 to run the production read-only test")
	}
	data, err := os.ReadFile("config/config.json")
	require.NoError(t, err)
	var cfg config.Config
	require.NoError(t, json.Unmarshal(data, &cfg))
	require.Equal(t, "prod", cfg.Env)
	require.Equal(t, entity.AmericanRegion, cfg.Region)
	require.NotEmpty(t, cfg.ProxyURL)
	require.NotEmpty(t, cfg.AppKey)
	require.NotEmpty(t, cfg.AppSecret)
	require.NotEmpty(t, cfg.AccessToken)
	cfg.Debug = false
	cfg.LogLevel = "error"
	client := NewClient(cfg)
	candidateAttempted := false
	for _, activityType := range []int{2, 13, 27, 100} {
		queryCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		items, total, _, _, queryErr := client.Services.SemiManaged.Activity.Query(queryCtx, SemiActivityQueryParams{
			Pager: normal.Pager{Page: 1, PageSize: 10}, ActivityType: activityType,
		})
		cancel()
		if queryErr != nil {
			t.Errorf("activity type %d query failed: %v", activityType, queryErr)
			continue
		}
		t.Logf("activity type=%d total=%d returned=%d", activityType, total, len(items))
		for _, activity := range items {
			candidateAttempted = true
			candidateCtx, candidateCancel := context.WithTimeout(context.Background(), 30*time.Second)
			goods, count, _, _, candidateErr := client.Services.SemiManaged.Activity.Candidate(candidateCtx, SemiActivityCandidateQueryParams{
				Pager: normal.Pager{Page: 1, PageSize: 10}, ActivityId: int64(activity.ActivityId),
			})
			candidateCancel()
			if candidateErr != nil {
				t.Errorf("candidate query for activity %d failed: %v", activity.ActivityId, candidateErr)
				continue
			}
			t.Logf("activity_id=%d candidate_total=%d returned=%d", activity.ActivityId, count, len(goods))
			break
		}
	}
	if !candidateAttempted {
		t.Log("no activity ID available; candidate query was not attempted")
	}
}
