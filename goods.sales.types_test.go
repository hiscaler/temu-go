package temu

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-resty/resty/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGoodsSalesQueryDocumentedTypes(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/bg.goods.sales.get", r.URL.Path)
		var body map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		assert.Equal(t, "15.5", body["maxAvailableSaleDays"])
		assert.Equal(t, []any{"SKC-001"}, body["skcExtCodeList"])
		assert.Equal(t, []any{map[string]any{"cat1": float64(12), "cat3": float64(34)}}, body["categoryList"])
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":true,"result":{"total":1,"subOrderList":[{"productSkcId":1,"mark":"4.8","skuQuantityDetailList":[{"availableSaleDaysFromInventory":"2.5","availableSaleDays":"3.5","warehouseAvailableSaleDays":null}]}]}}`))
	}))
	defer server.Close()

	service := goodsSalesService{httpClient: resty.New().SetBaseURL(server.URL)}
	items, err := service.Query(context.Background(), GoodsSalesQueryParams{
		MaxAvailableSaleDays: "15.5",
		SkcExtCodeList:       []string{"SKC-001"},
		CategoryList:         []GoodsSalesCategory{{Cat1: 12, Cat3: 34}},
	})
	require.NoError(t, err)
	require.Len(t, items, 1)
	assert.Equal(t, "4.8", items[0].Mark.String)
	require.Len(t, items[0].SkuQuantityDetailList, 1)
	detail := items[0].SkuQuantityDetailList[0]
	assert.Equal(t, "2.5", detail.AvailableSaleDaysFromInventory.String)
	assert.Equal(t, "3.5", detail.AvailableSaleDays.String)
	assert.False(t, detail.WarehouseAvailableSaleDays.Valid)
}
