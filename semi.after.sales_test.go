package temu

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hiscaler/temu-go/config"
	"github.com/hiscaler/temu-go/entity"
)

func TestSemiAfterSalesQuery(t *testing.T) {
	requests := make(chan map[string]any, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode request: %v", err)
		}
		requests <- body
		w.Header().Set("Content-Type", "application/json")
		if body["type"] == "bg.aftersales.parentaftersales.list.get" {
			_, _ = w.Write([]byte(`{"success":true,"result":{"total":201,"pageNumber":1,"data":[{"parentAfterSalesSn":"P1","parentOrderSn":"O1","afterSalesStatusGroup":5,"operateExpireTimeMs":1737962678123}]}}`))
		} else {
			_, _ = w.Write([]byte(`{"success":true,"result":{"total":1,"pageNumber":1,"data":[{"parentAfterSalesSn":"P1","afterSalesSn":"A1","productSkuId":429862919513,"applyAfterSalesGoodsNumber":2,"productList":[{"productSkuId":429862919513,"extCode":"CODE"}]}]}}`))
		}
	}))
	defer server.Close()
	client := NewClient(config.Config{Env: "prod", Region: entity.AmericanRegion, AppKey: "test", AppSecret: "test", AccessToken: "test", Timeout: 5, Proxies: config.RegionEnvUrls{entity.AmericanRegion: {Prod: server.URL}}})

	parents, total, pages, last, err := client.Services.SemiManaged.AfterSales.ParentQuery(context.Background(), SemiParentAfterSalesQueryParams{PageSize: 200, UpdateAtStart: 1737377517, UpdateAtEnd: 1738068733, AfterSalesStatusGroup: 5})
	if err != nil || len(parents) != 1 || total != -1 || pages != -1 || !last || parents[0].OperateExpireTimeMs != 1737962678123 {
		t.Fatalf("unexpected parent response: items=%v total=%d pages=%d last=%v err=%v", parents, total, pages, last, err)
	}
	parentRequest := <-requests
	if parentRequest["type"] != "bg.aftersales.parentaftersales.list.get" || parentRequest["pageNo"] != float64(1) || parentRequest["pageSize"] != float64(200) || parentRequest["updateAtStart"] != float64(1737377517) || parentRequest["afterSalesStatusGroup"] != float64(5) {
		t.Fatal("parent query parameters were not transmitted correctly")
	}

	details, total, pages, last, err := client.Services.SemiManaged.AfterSales.Query(context.Background(), SemiAfterSalesQueryParams{ParentAfterSalesSnList: []string{"P1"}})
	if err != nil || len(details) != 1 || total != 1 || pages != 1 || !last || details[0].ProductSkuId != 429862919513 || len(details[0].ProductList) != 1 || details[0].ProductList[0].ExtCode != "CODE" {
		t.Fatalf("unexpected detail response: items=%v total=%d pages=%d last=%v err=%v", details, total, pages, last, err)
	}
	detailRequest := <-requests
	list, ok := detailRequest["parentAfterSalesSnList"].([]any)
	if detailRequest["type"] != "bg.aftersales.aftersales.list.get" || detailRequest["pageSize"] != float64(10) || !ok || len(list) != 1 || list[0] != "P1" {
		t.Fatal("detail query parameters were not transmitted correctly")
	}
}

func TestSemiAfterSalesDetailRefundAmount(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":true,"result":{"afterSalesList":[{"afterSalesSn":"A1","applyRefundAmount":{"currency":"USD","amount":1275}}]}}`))
	}))
	defer server.Close()
	client := NewClient(config.Config{Env: "prod", Region: entity.AmericanRegion, AppKey: "test", AppSecret: "test", AccessToken: "test", Timeout: 5, Proxies: config.RegionEnvUrls{entity.AmericanRegion: {Prod: server.URL}}})
	detail, err := client.Services.SemiManaged.AfterSales.Detail(context.Background(), SemiParentAfterSalesDetailParams{ParentOrderSn: "O1", ParentAfterSalesSn: "P1"})
	if err != nil || len(detail.AfterSalesList) != 1 || detail.AfterSalesList[0].ApplyRefundAmount == nil || detail.AfterSalesList[0].ApplyRefundAmount.Amount != 1275 || detail.AfterSalesList[0].ApplyRefundAmount.Currency != "USD" {
		t.Fatalf("refund amount was not preserved: detail=%+v error=%v", detail, err)
	}
	serialized, err := json.Marshal(detail)
	if err != nil {
		t.Fatal(err)
	}
	var result map[string]any
	if err := json.Unmarshal(serialized, &result); err != nil {
		t.Fatal(err)
	}
	item := result["afterSalesList"].([]any)[0].(map[string]any)
	amount, ok := item["applyRefundAmount"].(map[string]any)
	if !ok || amount["amount"] != float64(1275) || amount["currency"] != "USD" {
		t.Fatalf("refund amount lost after serialization: %s", serialized)
	}
}

func TestSemiAfterSalesUploadReturnFile(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/galerie/general_file" {
			if err := r.ParseMultipartForm(1024); err != nil {
				t.Error(err)
				return
			}
			if r.FormValue("sign") != "test-signature" {
				t.Error("incorrect signature")
			}
			file, header, err := r.FormFile("file")
			if err != nil {
				t.Error(err)
				return
			}
			defer file.Close()
			data, _ := io.ReadAll(file)
			if header.Filename != "label.pdf" || string(data) != "fake label" {
				t.Error("incorrect file")
			}
			_, _ = w.Write([]byte(`{"url":"https://example.test/label.pdf"}`))
			return
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			return
		}
		if body["type"] != "temu.aftersales.signature.get" {
			t.Error("incorrect signature endpoint")
		}
		_, _ = w.Write([]byte(`{"success":true,"result":{"signature":"test-signature"}}`))
	}))
	defer server.Close()
	client := NewClient(config.Config{Env: "prod", Region: entity.AmericanRegion, AppKey: "test", AppSecret: "test", AccessToken: "test", Timeout: 5, Proxies: config.RegionEnvUrls{entity.AmericanRegion: {Prod: server.URL}}})
	url, err := client.Services.SemiManaged.AfterSales.UploadReturnFile(context.Background(), "label.pdf", []byte("fake label"))
	if err != nil || url != "https://example.test/label.pdf" {
		t.Fatalf("upload failed: %v", err)
	}
	if _, err := client.Services.SemiManaged.AfterSales.UploadReturnFile(context.Background(), "label.pdf", nil); err == nil {
		t.Fatal("empty file must fail")
	}
}

func TestSemiAfterSalesUploadReturnFileRejectsPlatformErrors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/galerie/general_file" {
			_, _ = w.Write([]byte(`{"error_code":42,"error_msg":"rejected"}`))
			return
		}
		_, _ = w.Write([]byte(`{"success":true,"result":{"signature":"fake"}}`))
	}))
	defer server.Close()
	client := NewClient(config.Config{Env: "prod", Region: entity.AmericanRegion, AppKey: "test", AppSecret: "test", AccessToken: "test", Timeout: 5, Proxies: config.RegionEnvUrls{entity.AmericanRegion: {Prod: server.URL}}})
	if _, err := client.Services.SemiManaged.AfterSales.UploadReturnFile(context.Background(), "label.pdf", []byte("mock")); err == nil {
		t.Fatal("platform upload errors must not be reported as success")
	}
}

func TestSemiAfterSalesInvalidParams(t *testing.T) {
	for _, params := range []SemiParentAfterSalesQueryParams{
		{},
		{CreateAtStart: 1},
		{UpdateAtStart: 2, UpdateAtEnd: 1},
		{UpdateAtStart: 1, UpdateAtEnd: 2, PageSize: 201},
		{UpdateAtStart: 1, UpdateAtEnd: 2, AfterSalesStatusGroup: 8},
	} {
		if err := params.Normalize(); err == nil {
			t.Fatalf("expected invalid parent parameters: %+v", params)
		}
	}
	for _, params := range []SemiAfterSalesQueryParams{{}, {ParentAfterSalesSnList: []string{" "}}, {ParentAfterSalesSnList: []string{"P1"}, PageNo: -1}} {
		if err := params.Normalize(); err == nil {
			t.Fatalf("expected invalid detail parameters: %+v", params)
		}
	}
}

func TestSemiAfterSalesParentQueryCreateTime(t *testing.T) {
	requests := make(chan map[string]any, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		requests <- body
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":true,"result":{"data":[]}}`))
	}))
	defer server.Close()
	client := NewClient(config.Config{Env: "prod", Region: entity.AmericanRegion, AppKey: "test", AppSecret: "test", AccessToken: "test", Timeout: 5, Proxies: config.RegionEnvUrls{entity.AmericanRegion: {Prod: server.URL}}})
	_, _, _, _, err := client.Services.SemiManaged.AfterSales.ParentQuery(context.Background(), SemiParentAfterSalesQueryParams{CreateAtStart: 1737377517, CreateAtEnd: 1738068733})
	if err != nil {
		t.Fatal(err)
	}
	body := <-requests
	if body["createAtStart"] != float64(1737377517) || body["createAtEnd"] != float64(1738068733) {
		t.Fatal("incorrect create time parameters")
	}
	if _, exists := body["updateAtStart"]; exists {
		t.Fatal("unexpected update time parameter")
	}
}

func TestSemiAfterSalesOperations(t *testing.T) {
	requests := make(chan map[string]any, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		requests <- body
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":true}`))
	}))
	defer server.Close()
	client := NewClient(config.Config{Env: "prod", Region: entity.AmericanRegion, AppKey: "test", AppSecret: "test", AccessToken: "test", Timeout: 5, Proxies: config.RegionEnvUrls{entity.AmericanRegion: {Prod: server.URL}}})
	if err := client.Services.SemiManaged.AfterSales.IssueRefund(context.Background(), SemiAfterSalesRefundParams{ParentOrderSn: "O1", ParentAfterSalesSn: "P1", OpenApiRefundType: SemiAfterSalesFullRefund}); err != nil {
		t.Fatal(err)
	}
	refund := <-requests
	if refund["type"] != "temu.aftersales.refund.issue" || refund["openApiRefundType"] != float64(1) || refund["parentAfterSalesSn"] != "P1" {
		t.Fatalf("invalid refund request: %v", refund["type"])
	}
	label := SemiReturnLabelParams{ParentOrderSn: "O1", ParentAfterSalesSn: "P1", ReturnLabelDTOList: []SemiReturnLabel{{CarrierId: 1, TrackingNumber: "T1", MallWarehouseId: "W1", ReturnLabelUrl: "https://example.test/label.pdf"}}}
	if err := client.Services.SemiManaged.AfterSales.UploadReturnLabel(context.Background(), label); err != nil {
		t.Fatal(err)
	}
	request := <-requests
	if request["type"] != "temu.aftersales.upload.returnlabel" {
		t.Fatal("incorrect label endpoint")
	}
	label.ReturnLabelDTOList[0].ReturnLabelUrl = ""
	if err := label.Normalize(); err == nil {
		t.Fatal("missing drop-off label must be rejected")
	}
	if err := (&SemiAfterSalesRefundParams{ParentOrderSn: "O1", ParentAfterSalesSn: "P1", OpenApiRefundType: 2}).Normalize(); err == nil {
		t.Fatal("partial refund must be rejected")
	}
}

func TestSemiAfterSalesPreparationQueries(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		w.Header().Set("Content-Type", "application/json")
		switch body["type"] {
		case "temu.aftersales.returnlabel.prepare.get":
			_, _ = w.Write([]byte(`{"success":true,"result":{"availableReturnWarehouseList":[{"warehouseId":"W1","warehouseName":"warehouse"}]}}`))
		case "temu.aftersales.carrier.get":
			if body["returnWarehouseRegionId1"] != float64(211) {
				t.Error("incorrect region")
			}
			_, _ = w.Write([]byte(`{"success":true,"result":{"carrierDTOList":[{"carrierId":2,"carrierName":"carrier"}]}}`))
		case "temu.aftersales.signature.get":
			_, _ = w.Write([]byte(`{"success":true,"result":{"signature":"fake-signature"}}`))
		default:
			t.Errorf("unexpected endpoint: %v", body["type"])
		}
	}))
	defer server.Close()
	client := NewClient(config.Config{Env: "prod", Region: entity.AmericanRegion, AppKey: "test", AppSecret: "test", AccessToken: "test", Timeout: 5, Proxies: config.RegionEnvUrls{entity.AmericanRegion: {Prod: server.URL}}})
	preparation, err := client.Services.SemiManaged.AfterSales.PrepareReturnLabel(context.Background(), SemiParentAfterSalesDetailParams{ParentOrderSn: "O1", ParentAfterSalesSn: "P1"})
	if err != nil || len(preparation.AvailableReturnWarehouseList) != 1 || preparation.AvailableReturnWarehouseList[0].WarehouseId != "W1" {
		t.Fatalf("invalid preparation: %v", err)
	}
	carriers, err := client.Services.SemiManaged.AfterSales.ReturnCarriers(context.Background(), 211)
	if err != nil || len(carriers) != 1 || carriers[0].CarrierId != 2 {
		t.Fatalf("invalid carriers: %v", err)
	}
	signature, err := client.Services.SemiManaged.AfterSales.ReturnUploadSignature(context.Background())
	if err != nil || signature != "fake-signature" {
		t.Fatalf("invalid signature: %v", err)
	}
}
