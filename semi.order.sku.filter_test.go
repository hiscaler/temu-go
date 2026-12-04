package temu

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hiscaler/temu-go/config"
	"github.com/hiscaler/temu-go/entity"
)

func TestSemiOrderQueryParamsSkuId(t *testing.T) {
	var params SemiOrderQueryParams
	if err := json.Unmarshal([]byte(`{"skuId":542256881290}`), &params); err != nil {
		t.Fatal(err)
	}
	if params.SkuId != 542256881290 {
		t.Fatalf("got SKU ID %d", params.SkuId)
	}
	data, err := json.Marshal(params)
	if err != nil {
		t.Fatal(err)
	}
	var request map[string]any
	if err := json.Unmarshal(data, &request); err != nil {
		t.Fatal(err)
	}
	if request["skuId"] != float64(542256881290) {
		t.Fatalf("SKU ID missing from request: %s", data)
	}
	params.SkuId = 0
	data, err = json.Marshal(params)
	if err != nil {
		t.Fatal(err)
	}
	request = nil
	if err := json.Unmarshal(data, &request); err != nil {
		t.Fatal(err)
	}
	if _, exists := request["skuId"]; exists {
		t.Fatalf("empty SKU ID must be omitted: %s", data)
	}
}

func TestSemiOrderQuerySendsSkuId(t *testing.T) {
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

	client := NewClient(config.Config{
		Env:         "prod",
		Region:      entity.AmericanRegion,
		AppKey:      "test-key",
		AppSecret:   "test-secret",
		AccessToken: "test-token",
		Timeout:     5,
		Proxies:     config.RegionEnvUrls{entity.AmericanRegion: {Prod: server.URL}},
	})
	_, _, _, _, err := client.Services.SemiManaged.Order.Query(context.Background(), SemiOrderQueryParams{
		SkuId:    121968078634981,
		RegionId: 211,
	})
	if err != nil {
		t.Fatal(err)
	}
	request := <-requests
	if request["skuId"] != float64(121968078634981) {
		t.Fatalf("SKU ID missing from HTTP request")
	}
}
