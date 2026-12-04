package temu

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/go-resty/resty/v2"
	"github.com/hiscaler/temu-go/config"
	"github.com/hiscaler/temu-go/entity"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMarketingActivityReadOnly(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		assert.Equal(t, float64(5), body["activityType"])
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/bg.marketing.activity.list.get.global":
			_, _ = w.Write([]byte(`{"success":true,"result":{"activityList":[{"activityName":"Sale","thematicList":[{"activityThematicId":123,"activityType":5}]}]}}`))
		case "/bg.marketing.activity.product.get.global":
			assert.Equal(t, float64(10), body["rowCount"])
			assert.Equal(t, "next", body["searchScrollContext"])
			_, _ = w.Write([]byte(`{"success":true,"result":{"searchScrollContext":"cursor","hasMore":true,"matchList":[{"productId":456,"skcList":[{"skcId":789,"skuList":[{"skuId":99,"sitePriceList":[{"siteId":100,"suggestActivityPrice":1200}]}]}]}]}}`))
		default:
			t.Errorf("unexpected method: %s", r.URL.Path)
		}
	}))
	defer server.Close()
	service := marketingActivityService{httpClient: resty.New().SetBaseURL(server.URL)}
	items, err := service.Query(context.Background(), MarketingActivityQueryParams{ActivityType: 5})
	require.NoError(t, err)
	require.Len(t, items, 1)
	assert.Equal(t, int64(123), items[0].ThematicList[0].ActivityThematicId)
	result, err := service.Products(context.Background(), MarketingActivityProductQueryParams{ActivityType: 5, RowCount: 10, SearchScrollContext: "next"})
	require.NoError(t, err)
	require.Len(t, result.MatchList, 1)
	assert.True(t, result.HasMore)
	assert.Equal(t, "cursor", result.SearchScrollContext)
	assert.Equal(t, int64(456), result.MatchList[0].ProductId)
	assert.Equal(t, int64(1200), result.MatchList[0].SkcList[0].SkuList[0].SitePriceList[0].SuggestActivityPrice)
}

func TestMarketingActivityRoute(t *testing.T) {
	for _, method := range []string{"bg.marketing.activity.list.get.global", "bg.marketing.activity.product.get.global"} {
		assert.Equal(t, "https://openapi-b-partner.temu.com/openapi/router", baseUrl(method, entity.AmericanRegion, prodEnv, nil))
	}
}

// TestMarketingActivityQueryReal 使用配置的正式环境凭据只读查询活动列表
func TestMarketingActivityQueryReal(t *testing.T) {
	activityTypeText := os.Getenv("TEMU_MARKETING_ACTIVITY_TYPE")
	activityTypeText = "101"
	if activityTypeText == "" {
		t.Skip("set TEMU_MARKETING_ACTIVITY_TYPE to run the real activity query")
	}
	activityType, err := strconv.Atoi(activityTypeText)
	require.NoError(t, err)
	require.Contains(t, []int{1, 5, 13, 27, 101}, activityType)

	configData, err := os.ReadFile("./config/config.json")
	require.NoError(t, err)
	var cfg config.Config
	require.NoError(t, json.Unmarshal(configData, &cfg))
	require.Equal(t, "prod", cfg.Env, "real test requires the production environment")
	require.NotEmpty(t, cfg.AppKey, "app key is missing")
	require.NotEmpty(t, cfg.AppSecret, "app secret is missing")
	require.NotEmpty(t, cfg.AccessToken, "access token is missing")
	cfg.Debug = false
	cfg.LogLevel = "error"
	client := NewClient(cfg)

	queryCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	items, err := client.Services.MarketingActivity.Query(queryCtx, MarketingActivityQueryParams{ActivityType: activityType})
	require.NoError(t, err)
	t.Logf("activity_type=%d activity_count=%d", activityType, len(items))
	for _, item := range items {
		t.Logf("activity_name=%q thematic_count=%d", item.ActivityName, len(item.ThematicList))
		for _, thematic := range item.ThematicList {
			t.Logf("thematic_id=%d thematic_name=%q activity_type=%d", thematic.ActivityThematicId, thematic.ActivityThematicName, thematic.ActivityType)
		}
	}
}
