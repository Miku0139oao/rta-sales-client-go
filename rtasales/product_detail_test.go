package rtasales

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestProductDetailResolvesStoreAndParsesImage(t *testing.T) {
	var mu sync.Mutex
	var detailForm url.Values
	detailCalls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/getVerifyCodeImg":
			http.SetCookie(w, &http.Cookie{Name: "challenge", Value: "active", Path: "/"})
			_, _ = w.Write([]byte("image"))
		case "/doLogin":
			if r.URL.Query().Get("verifyCode") != "RIGHT" {
				writeJSON(w, map[string]any{"code": "2020350002", "msg": "bad captcha"})
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "sid", Value: "valid", Path: "/"})
			writeJSON(w, map[string]any{"code": "0000"})
		case "/appQuery/listStore":
			if !hasCookie(r, "sid", "valid") {
				writeJSON(w, map[string]any{"code": "9800", "msg": "not logged in"})
				return
			}
			writeJSON(w, map[string]any{"code": "success", "data": []any{
				map[string]any{"key": "1042", "value": "107-Tai Wai (TA)"},
			}})
		case "/appQuery/detail":
			if !hasCookie(r, "sid", "valid") {
				writeJSON(w, map[string]any{"code": "9800", "msg": "not logged in"})
				return
			}
			if r.Method != http.MethodPost || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/x-www-form-urlencoded") || r.Header.Get("Origin") != "https://partner.rta-os.com" || r.Header.Get("Referer") != "https://partner.rta-os.com/" {
				t.Errorf("unexpected product detail request metadata")
			}
			if err := r.ParseForm(); err != nil {
				t.Errorf("parse form: %v", err)
			}
			mu.Lock()
			detailCalls++
			detailForm = r.PostForm
			mu.Unlock()
			writeJSON(w, map[string]any{
				"code":   "success",
				"result": "",
				"data": map[string]any{
					"goodsName":        "RETURN回本關節筋肌240粒",
					"goodMaterialCode": "230987",
					"itemNum":          "0747742474446",
					"brand":            "回本",
					"format":           "240pc",
					"imgUriPath":       "https://img.rtacdn-os.com/20231208/55d9ff43-0762-3990-b10f-af1ef13bc08c",
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client, err := NewClient(Config{
		Account:        "account",
		Password:       "secret",
		CookieFile:     filepath.Join(t.TempDir(), "cookies.json"),
		CaptchaSolvers: []CaptchaSolver{solverFunc(func(context.Context, []byte) (string, error) { return "RIGHT", nil })},
	})
	if err != nil {
		t.Fatal(err)
	}
	client.endpoints = endpoints{sso: server.URL, dsa: server.URL, cockpit: server.URL, authStores: server.URL}

	detail, err := client.ProductDetail(context.Background(), "107", "230987")
	if err != nil {
		t.Fatalf("ProductDetail: %v", err)
	}
	if detail.ArticleCode != "230987" || detail.GoodsName != "RETURN回本關節筋肌240粒" || detail.Brand != "回本" || detail.Spec != "240pc" || detail.ItemNum != "0747742474446" {
		t.Fatalf("detail = %+v", detail)
	}
	if detail.ImageURL != "https://img.rtacdn-os.com/20231208/55d9ff43-0762-3990-b10f-af1ef13bc08c" {
		t.Fatalf("image url = %q", detail.ImageURL)
	}
	mu.Lock()
	defer mu.Unlock()
	if detailCalls != 1 {
		t.Fatalf("detail calls = %d, want 1", detailCalls)
	}
	if detailForm.Get("shopId") != "1042" || detailForm.Get("rfId") != "230987" {
		t.Fatalf("detail form = %v, want shopId=1042 rfId=230987", detailForm)
	}
}

func TestProductDetailRejectsInvalidArticleCode(t *testing.T) {
	client, err := NewClient(Config{
		Account:        "account",
		Password:       "secret",
		CookieFile:     filepath.Join(t.TempDir(), "cookies.json"),
		CaptchaSolvers: []CaptchaSolver{solverFunc(func(context.Context, []byte) (string, error) { return "RIGHT", nil })},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{"", "  ", "a b", "12&34", strings.Repeat("9", 65)} {
		if _, err := client.ProductDetail(context.Background(), "107", code); err == nil {
			t.Fatalf("ProductDetail accepted invalid code %q", code)
		}
	}
}

func TestRelayAllowsProductDetailEndpoint(t *testing.T) {
	request, err := http.NewRequest(http.MethodPost, "https://manrdprequisition-partner.rta-os.com/appQuery/detail", strings.NewReader("shopId=1042&rfId=230987"))
	if err != nil {
		t.Fatal(err)
	}
	if !RelayRedirectAllowed(request) {
		t.Fatal("product detail endpoint should be relay-allowlisted")
	}
	upstream, err := BuildRelayUpstream(context.Background(), RelayRequest{
		Lane: "lane", Target: "productDetail", Params: url.Values{"shopId": {"1042"}, "rfId": {"230987"}},
	})
	if err != nil {
		t.Fatalf("BuildRelayUpstream: %v", err)
	}
	if upstream.URL.Path != "/appQuery/detail" {
		t.Fatalf("upstream path = %q", upstream.URL.Path)
	}
	if _, err := BuildRelayUpstream(context.Background(), RelayRequest{
		Lane: "lane", Target: "productDetail", Params: url.Values{"shopId": {"1042"}, "evil": {"1"}},
	}); err == nil {
		t.Fatal("unexpected relay parameter accepted")
	}
}
