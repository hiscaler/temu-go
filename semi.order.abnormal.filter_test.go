package temu

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/hiscaler/temu-go/config"
	"github.com/hiscaler/temu-go/entity"
)

func TestSemiOrderQuerySendsPackageAbnormalTypes(t *testing.T) {
	requests := make(chan map[string]any, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode request: %v", err)
		}
		requests <- body
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":true,"result":{"totalItemNum":0,"pageItems":[]}}`))
	}))
	defer server.Close()
	client := NewClient(config.Config{Env: "prod", Region: entity.AmericanRegion, AppKey: "test-key", AppSecret: "test-secret", AccessToken: "test-token", Timeout: 5, Proxies: config.RegionEnvUrls{entity.AmericanRegion: {Prod: server.URL}}})
	_, _, _, _, err := client.Services.SemiManaged.Order.Query(context.Background(), SemiOrderQueryParams{RegionId: 211, PackageAbnormalTypeList: []string{"NO_TRACK", "WRONG_SHIPPING_ADDRESS"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := (<-requests)["packageAbnormalTypeList"]; !reflect.DeepEqual(got, []any{"NO_TRACK", "WRONG_SHIPPING_ADDRESS"}) {
		t.Fatalf("unexpected package abnormal types: %v", got)
	}
}
