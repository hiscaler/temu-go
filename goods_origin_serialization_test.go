package temu

import (
	"encoding/json"
	"testing"
)

func TestGoodsCreateProductOriginSerialization(t *testing.T) {
	for _, test := range []struct {
		name     string
		country  string
		regionID string
		wantID   bool
	}{
		{name: "US omits region", country: "US"},
		{name: "CA omits region", country: "CA"},
		{name: "CN retains region", country: "CN", regionID: "43000000000002", wantID: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			var value GoodsCreateProductWhExtAttr
			value.ProductOrigin.Region1ShortName = test.country
			value.ProductOrigin.Region2Id = test.regionID
			encoded, err := json.Marshal(value)
			if err != nil {
				t.Fatal(err)
			}
			var rpcValue GoodsCreateProductWhExtAttr
			if err := json.Unmarshal(encoded, &rpcValue); err != nil {
				t.Fatal(err)
			}
			encoded, err = json.Marshal(rpcValue)
			if err != nil {
				t.Fatal(err)
			}
			var decoded struct {
				ProductOrigin map[string]any `json:"productOrigin"`
			}
			if err := json.Unmarshal(encoded, &decoded); err != nil {
				t.Fatal(err)
			}
			if decoded.ProductOrigin["region1ShortName"] != test.country {
				t.Fatalf("unexpected country: %s", encoded)
			}
			regionID, exists := decoded.ProductOrigin["region2Id"]
			if exists != test.wantID || (exists && regionID != test.regionID) {
				t.Fatalf("unexpected region: %s", encoded)
			}
		})
	}
}
