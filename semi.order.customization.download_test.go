package temu

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/hiscaler/temu-go/config"
	"github.com/hiscaler/temu-go/entity"
	"gopkg.in/guregu/null.v4"
)

func TestNormalizedCustomizationArchives(t *testing.T) {
	apiRequests := 0
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/expired.zip" {
			http.Error(w, "expired", http.StatusForbidden)
			return
		}
		if r.URL.Path == "/file.zip" {
			if r.Header.Get("toa-app-key") != "key" || r.Header.Get("toa-access-token") != "token" || r.Header.Get("toa-sign") == "" || !regexp.MustCompile(`^[0-9]{32}$`).MatchString(r.Header.Get("toa-random")) {
				t.Error("missing signed headers")
			}
			_, _ = w.Write([]byte("mock archive"))
			return
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body["type"] != "bg.order.customization.get" {
			t.Error("unexpected API")
		}
		apiRequests++
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"success":true,"result":[{"orderSn":"O1","customizedSvgList":[{"compressedFileUrl":%q},{"compressedFileUrl":%q}]}]}`, server.URL+"/file.zip", server.URL+"/expired.zip")
	}))
	defer server.Close()
	client := NewClient(config.Config{Env: "prod", Region: entity.AmericanRegion, AppKey: "key", AppSecret: "secret", AccessToken: "token", Timeout: 5, Proxies: config.RegionEnvUrls{entity.AmericanRegion: {Prod: server.URL}}})
	items, err := client.Services.SemiManaged.Order.NormalizedCustomizationInformation(context.Background(), "O1")
	if err != nil || len(items) != 1 || len(items[0].Archives) != 2 || apiRequests != 1 {
		t.Fatalf("unexpected result: %+v API requests: %d error: %v", items, apiRequests, err)
	}
	if items[0].Archives[0].Filename != "file.zip" || items[0].Archives[0].Base64 != base64.StdEncoding.EncodeToString([]byte("mock archive")) || items[0].Archives[0].Error != "" {
		t.Fatalf("incorrect archive: %+v", items[0].Archives[0])
	}
	if items[0].Archives[1].Error == "" || items[0].Archives[1].Base64 != "" {
		t.Fatalf("failed archive should retain an error: %+v", items[0].Archives[1])
	}
}

func TestCustomizationInformationPlainText(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":true,"result":[{"orderSn":"O1","customizedType":1,"customizedText":"First line\n Second line  "}]}`))
	}))
	defer server.Close()
	client := NewClient(config.Config{Env: "prod", Region: entity.AmericanRegion, AppKey: "key", AppSecret: "secret", AccessToken: "token", Timeout: 5, Proxies: config.RegionEnvUrls{entity.AmericanRegion: {Prod: server.URL}}})
	items, err := client.Services.SemiManaged.Order.NormalizedCustomizationInformation(context.Background(), "O1")
	if err != nil || len(items) != 1 || len(items[0].Surfaces) != 1 || len(items[0].Surfaces[0].Regions) != 1 || len(items[0].Surfaces[0].Regions[0].Texts) != 1 || items[0].Surfaces[0].Regions[0].Texts[0].Value != "First line\n Second line  " {
		t.Fatalf("plain text was not preserved: %+v error: %v", items, err)
	}
	if items[0].Archives == nil || len(items[0].Archives) != 0 {
		t.Fatalf("missing archives should be an empty array: %+v", items[0].Archives)
	}
}

func TestNormalizedCustomizationTextWhitespace(t *testing.T) {
	for _, text := range []struct {
		name  string
		value string
		empty bool
	}{
		{name: "empty", value: "", empty: true},
		{name: "whitespace", value: " \n\t ", empty: true},
		{name: "preserve", value: "  Alice\nBob  "},
	} {
		for _, plain := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/plain=%t", text.name, plain), func(t *testing.T) {
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					item := map[string]any{"orderSn": "O1"}
					if plain {
						item["customizedType"] = 1
						item["customizedText"] = text.value
					} else {
						item["previewList"] = []any{map[string]any{"previewType": 4, "customizedAreaId": "0", "customizedText": text.value}}
					}
					_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "result": []any{item}})
				}))
				defer server.Close()
				client := NewClient(config.Config{Env: "prod", Region: entity.AmericanRegion, AppKey: "key", AppSecret: "secret", AccessToken: "token", Timeout: 5, Proxies: config.RegionEnvUrls{entity.AmericanRegion: {Prod: server.URL}}})
				items, err := client.Services.SemiManaged.Order.NormalizedCustomizationInformation(context.Background(), "O1")
				if err != nil || len(items) != 1 || len(items[0].Surfaces) != 1 || len(items[0].Surfaces[0].Regions) != 1 {
					t.Fatalf("unexpected result: %+v error: %v", items, err)
				}
				region := items[0].Surfaces[0].Regions[0]
				if text.empty {
					if len(region.Texts) != 0 || !region.Error.Valid {
						t.Fatalf("empty text should be rejected: %+v", region)
					}
				} else if region.Error.Valid || len(region.Texts) != 1 || region.Texts[0].Value != text.value {
					t.Fatalf("text should be preserved: %+v", region)
				}
			})
		}
	}
}

func TestNormalizedCustomizationInformationBase64(t *testing.T) {
	previous, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(previous)
	image := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 0}
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/preview.png":
			if r.Header.Get("toa-sign") == "" {
				t.Error("missing image signature")
			}
			_, _ = w.Write(image)
		case "/bad.png":
			http.Error(w, "unavailable", http.StatusForbidden)
		default:
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"success":true,"result":[{"orderSn":"O1","previewList":[{"previewType":1,"imageUrl":%q},{"previewType":3,"imageUrl":%q},{"previewType":4,"customizedText":"Hello"}]}]}`, server.URL+"/preview.png", server.URL+"/bad.png")
		}
	}))
	defer server.Close()
	client := NewClient(config.Config{Env: "prod", Region: entity.AmericanRegion, AppKey: "key", AppSecret: "secret", AccessToken: "token", Timeout: 5, StaticFileServer: "http://a.com", Proxies: config.RegionEnvUrls{entity.AmericanRegion: {Prod: server.URL}}})
	items, err := client.Services.SemiManaged.Order.NormalizedCustomizationInformation(context.Background(), "O1")
	if err != nil || len(items) != 1 || len(items[0].Surfaces) != 1 {
		t.Fatalf("unexpected result: %+v error: %v", items, err)
	}
	surface := items[0].Surfaces[0]
	if surface.PreviewImage == nil || surface.PreviewImage.Base64.ValueOrZero() != "data:image/png;base64,"+base64.StdEncoding.EncodeToString(image) {
		t.Fatalf("incorrect base64 preview: %+v", surface.PreviewImage)
	}
	if len(surface.Regions) != 2 || !surface.Regions[0].Images[0].Error.Valid || surface.Regions[1].Texts[0].Value != "Hello" {
		t.Fatalf("incorrect error or text: %+v", surface.Regions)
	}
}

func TestNormalizedCustomizationInformationRetriesInvalidCache(t *testing.T) {
	previous, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(previous)
	cacheFile := filepath.Join("static_files", "temu", "semi", "images", "preview.png")
	if err := os.MkdirAll(filepath.Dir(cacheFile), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cacheFile, []byte(`{"error_code":5000003,"error_msg":"NOT_IN_IP_WHITE_LIST"}`), 0644); err != nil {
		t.Fatal(err)
	}
	allow := false
	calls := 0
	image := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 0}
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/preview.png" {
			calls++
			if allow {
				_, _ = w.Write(image)
			} else {
				_, _ = w.Write([]byte(`{"error_code":5000003,"error_msg":"NOT_IN_IP_WHITE_LIST"}`))
			}
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"success":true,"result":[{"orderSn":"O1","previewList":[{"previewType":1,"imageUrl":%q}]}]}`, server.URL+"/preview.png")
	}))
	defer server.Close()
	client := NewClient(config.Config{Env: "prod", Region: entity.AmericanRegion, AppKey: "key", AppSecret: "secret", AccessToken: "token", Timeout: 5, Proxies: config.RegionEnvUrls{entity.AmericanRegion: {Prod: server.URL}}})
	items, err := client.Services.SemiManaged.Order.NormalizedCustomizationInformation(context.Background(), "O1")
	if err != nil || calls != 1 || items[0].Surfaces[0].PreviewImage.Error.ValueOrZero() != "TEMU_IMAGE_IP_NOT_ALLOWED" {
		t.Fatalf("expected IP error after retry, calls=%d items=%+v err=%v", calls, items, err)
	}
	allow = true
	items, err = client.Services.SemiManaged.Order.NormalizedCustomizationInformation(context.Background(), "O1")
	if err != nil || calls != 2 || items[0].Surfaces[0].PreviewImage.Base64.ValueOrZero() != "data:image/png;base64,"+base64.StdEncoding.EncodeToString(image) {
		t.Fatalf("expected recovery after retry, calls=%d items=%+v err=%v", calls, items, err)
	}
}

func TestCustomizationDownloadsUseStoreProxy(t *testing.T) {
	previous, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(previous)
	image := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 0}
	imageRequests, archiveRequests := 0, 0
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Host == "image-test.invalid" {
			if r.Header.Get("toa-sign") == "" {
				t.Error("missing signature on proxied request")
			}
			if r.URL.Path == "/preview.png" {
				imageRequests++
				_, _ = w.Write(image)
			} else {
				archiveRequests++
				_, _ = w.Write([]byte("archive"))
			}
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":true,"result":[{"orderSn":"O1","previewList":[{"previewType":1,"imageUrl":"http://image-test.invalid/preview.png"}],"customizedSvgList":[{"compressedFileUrl":"http://image-test.invalid/archive.zip"}]}]}`))
	}))
	defer proxy.Close()
	client := NewClient(config.Config{Env: "prod", Region: entity.AmericanRegion, AppKey: "key", AppSecret: "secret", AccessToken: "token", Timeout: 5, ProxyURL: proxy.URL, Proxies: config.RegionEnvUrls{entity.AmericanRegion: {Prod: "http://temu-test.invalid"}}})
	items, err := client.Services.SemiManaged.Order.NormalizedCustomizationInformation(context.Background(), "O1")
	if err != nil || len(items) != 1 || items[0].Surfaces[0].PreviewImage.Base64.ValueOrZero() == "" || imageRequests != 1 {
		t.Fatalf("preview did not use configured proxy: calls=%d err=%v", imageRequests, err)
	}
	if len(items[0].Archives) != 1 || items[0].Archives[0].Base64 != base64.StdEncoding.EncodeToString([]byte("archive")) || archiveRequests != 1 {
		t.Fatalf("archive did not use configured proxy: calls=%d err=%v", archiveRequests, err)
	}
}

func TestCustomizationInformationGraphicPreview(t *testing.T) {
	previous, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(previous)
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/preview.png" {
			if r.Header.Get("toa-sign") == "" {
				t.Error("missing image signature")
			}
			_, _ = w.Write([]byte("mock image"))
			return
		}
		if r.URL.Path == "/bad.png" {
			http.Error(w, "unavailable", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"success":true,"result":[{"orderSn":"O1","customizedType":2,"previewList":[{"previewType":1,"imageUrl":%q},{"previewType":3,"imageUrl":%q},{"previewType":4,"customizedText":"Hello\nWorld"}]}]}`, server.URL+"/preview.png", server.URL+"/bad.png")
	}))
	defer server.Close()
	client := NewClient(config.Config{Env: "prod", Region: entity.AmericanRegion, AppKey: "key", AppSecret: "secret", AccessToken: "token", Timeout: 5, StaticFileServer: "http://localhost", Proxies: config.RegionEnvUrls{entity.AmericanRegion: {Prod: server.URL}}})
	items, err := client.Services.SemiManaged.Order.CustomizationInformation(context.Background(), "O1")
	if err != nil || len(items) != 1 || len(items[0].PreviewList) != 3 {
		t.Fatalf("unexpected result: %+v error: %v", items, err)
	}
	preview := items[0].PreviewList
	if !preview[0].ImageDownloadUrl.Valid || !preview[1].ImageDownloadError.Valid || preview[2].CustomizedText.ValueOrZero() != "Hello\nWorld" {
		t.Fatalf("unexpected previews: %+v", preview)
	}
}

func TestCustomizationFontFromActualTextElement(t *testing.T) {
	data := `{"surfaces":[{"regions":[{"font_list":[{"font_name":"Other"}],"elements":[{"type":2,"r_index":1,"text":"Hello","font":{"font_id":6478101420,"font_name":"StoryScript","font_url":"https://example.test/font.woff2"}}]}]}]}`
	previews := []entity.SemiOrderCustomizationInformationPreview{{PreviewType: 4, CustomizedAreaId: null.StringFrom("1"), CustomizedText: null.StringFrom("Hello")}}
	key := customizationTextKey{region: "1", text: "Hello"}
	fonts := customizationFonts(entity.CustomizedData(data), previews)
	if font := fonts[key]; font == nil || font.Name != "StoryScript" || font.URL != "https://example.test/font.woff2" {
		t.Fatalf("unexpected font: %+v", font)
	}
	if len(customizationFonts(entity.CustomizedData(data), append(previews, previews[0]))) != 0 {
		t.Fatal("ambiguous previews must not receive a font")
	}
	duplicate := `{"surfaces":[{"regions":[{"elements":[{"type":2,"r_index":1,"text":"Hello","font":{"font_name":"StoryScript"}},{"type":2,"r_index":1,"text":"Hello"}]}]}]}`
	if len(customizationFonts(entity.CustomizedData(duplicate), previews)) != 0 {
		t.Fatal("ambiguous elements must not receive a font")
	}
	withoutURL := `{"surfaces":[{"regions":[{"elements":[{"type":2,"r_index":1,"text":"Hello","font":{"font_id":42,"font_name":"Other"}}]}]}]}`
	if font := customizationFonts(entity.CustomizedData(withoutURL), previews)[key]; font == nil || font.Name != "Other" || font.URL != "" {
		t.Fatalf("font without URL was lost: %+v", font)
	}

}

func TestNormalizedCustomizationFontInText(t *testing.T) {
	data := `{"surfaces":[{"regions":[{"elements":[{"type":2,"r_index":1,"text":"Hello","font":{"font_id":6478101420,"font_name":"StoryScript","font_url":"https://example.test/font.woff2"}}]}]}]}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "result": []any{map[string]any{"orderSn": "O1", "customizedType": 2, "customizedData": data, "previewList": []any{map[string]any{"previewType": 4, "customizedAreaId": "1", "customizedText": "Hello"}}}}})
	}))
	defer server.Close()
	client := NewClient(config.Config{Env: "prod", Region: entity.AmericanRegion, AppKey: "key", AppSecret: "secret", AccessToken: "token", Timeout: 5, Proxies: config.RegionEnvUrls{entity.AmericanRegion: {Prod: server.URL}}})
	items, err := client.Services.SemiManaged.Order.NormalizedCustomizationInformation(context.Background(), "O1")
	if err != nil || len(items) != 1 || len(items[0].Surfaces) != 1 || len(items[0].Surfaces[0].Regions) != 1 || len(items[0].Surfaces[0].Regions[0].Texts) != 1 {
		t.Fatalf("unexpected result: %+v error: %v", items, err)
	}
	font := items[0].Surfaces[0].Regions[0].Texts[0].Font
	if font == nil || font.Name != "StoryScript" || font.URL != "https://example.test/font.woff2" {
		t.Fatalf("unexpected font: %+v", font)
	}
}
