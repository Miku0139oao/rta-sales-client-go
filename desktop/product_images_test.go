package desktop

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Miku0139oao/rta-sales-client-go/rtasales"
)

type fakeProductClient struct {
	mu      sync.Mutex
	details map[string]rtasales.ProductDetail
	errs    map[string]error
	calls   map[string]int
}

func (c *fakeProductClient) Stores(context.Context) ([]rtasales.Store, error) {
	return []rtasales.Store{{BusinessID: "107"}}, nil
}

func (c *fakeProductClient) Sales(context.Context, rtasales.SalesQuery) (*rtasales.SalesResult, error) {
	return &rtasales.SalesResult{}, nil
}

func (c *fakeProductClient) ProductDetail(_ context.Context, businessStoreID, articleCode string) (rtasales.ProductDetail, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.calls == nil {
		c.calls = make(map[string]int)
	}
	c.calls[businessStoreID+"|"+articleCode]++
	if err := c.errs[articleCode]; err != nil {
		return rtasales.ProductDetail{}, err
	}
	detail, ok := c.details[articleCode]
	if !ok {
		return rtasales.ProductDetail{}, errors.New("product not found")
	}
	return detail, nil
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

func testPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 200, G: 30, B: 30, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestLoadProductImagesFetchesAndCachesThumbnails(t *testing.T) {
	pngData := testPNG(t, 200, 100)
	imageURL := "https://img.rtacdn-os.com/20231208/55d9ff43-0762-3990-b10f-af1ef13bc08c"
	var imageRequests sync.Map
	previous := productImageHTTPClient
	productImageHTTPClient = func() *http.Client {
		return &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
			count, _ := imageRequests.LoadOrStore(request.URL.String(), new(int))
			*(count.(*int))++
			if request.URL.String() != imageURL {
				return &http.Response{StatusCode: http.StatusNotFound, Body: io.NopCloser(strings.NewReader(""))}, nil
			}
			return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(pngData))}, nil
		})}
	}
	t.Cleanup(func() { productImageHTTPClient = previous })

	client := &fakeProductClient{
		details: map[string]rtasales.ProductDetail{
			"230987": {ArticleCode: "230987", GoodsName: "RETURN回本關節筋肌240粒", Brand: "回本", Spec: "240pc", ItemNum: "0747742474446", ImageURL: imageURL},
			"111111": {ArticleCode: "111111", GoodsName: "沒有圖片商品", ImageURL: ""},
			"222222": {ArticleCode: "222222", GoodsName: "壞圖商品", ImageURL: "http://evil.example.com/x.png"},
		},
	}
	app, _, _ := newTestApp(t, new(fakeEngine), fakeClients{byAccount: map[string]accountClient{"account-one": client}})
	profile, err := app.CreateOrUpdateProfile(ProfileUpsertRequest{DisplayName: "Primary", Account: "account-one", Password: "pw", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}

	results, err := app.LoadProductImages(ProductImageRequest{
		ProfileID: profile.ID,
		StoreID:   "107",
		Codes:     []string{"230987", "111111", "222222", "230987", " "},
	})
	if err != nil {
		t.Fatalf("LoadProductImages: %v", err)
	}
	if len(results) != 3 {
		t.Fatalf("results = %d, want 3", len(results))
	}
	if results[0].Code != "230987" || results[0].GoodsName != "RETURN回本關節筋肌240粒" || results[0].Brand != "回本" || results[0].Spec != "240pc" || results[0].Error != "" {
		t.Fatalf("first result = %+v", results[0])
	}
	thumb, err := png.DecodeConfig(bytes.NewReader(results[0].Thumbnail))
	if err == nil {
		t.Fatalf("expected jpeg thumbnail, decoded as png: %+v", thumb)
	}
	decoded, format, err := image.Decode(bytes.NewReader(results[0].Thumbnail))
	if err != nil || format != "jpeg" {
		t.Fatalf("thumbnail decode = %v, format %q", err, format)
	}
	if bounds := decoded.Bounds(); bounds.Dx() != productImageThumbSize || bounds.Dy() != productImageThumbSize {
		t.Fatalf("thumbnail bounds = %v", bounds)
	}
	// Aspect 2:1 source sits centered on a white square canvas.
	if r, g, b, _ := decoded.At(80, 10).RGBA(); r>>8 != 255 || g>>8 != 255 || b>>8 != 255 {
		t.Fatalf("top letterbox pixel = %d,%d,%d; want white", r>>8, g>>8, b>>8)
	}
	if r, _, _, _ := decoded.At(80, 80).RGBA(); r>>8 < 180 {
		t.Fatalf("center pixel red = %d, want product red", r>>8)
	}

	if results[1].Code != "111111" || results[1].GoodsName != "沒有圖片商品" || results[1].Thumbnail != nil || results[1].Error != "" {
		t.Fatalf("second result = %+v", results[1])
	}
	if results[2].Code != "222222" || results[2].Thumbnail != nil || !strings.Contains(results[2].Error, "allowed CDN") {
		t.Fatalf("third result = %+v", results[2])
	}
	if requests := len(client.calls); requests != 3 {
		t.Fatalf("product detail calls = %d (%v), want 3", requests, client.calls)
	}

	// Second call is served from cache (success TTL is long, failure short).
	client.mu.Lock()
	client.calls = nil
	client.mu.Unlock()
	cached, err := app.LoadProductImages(ProductImageRequest{ProfileID: profile.ID, StoreID: "107", Codes: []string{"230987", "111111"}})
	if err != nil {
		t.Fatalf("cached LoadProductImages: %v", err)
	}
	if len(cached) != 2 || len(cached[0].Thumbnail) == 0 || cached[1].GoodsName != "沒有圖片商品" {
		t.Fatalf("cached results = %+v", cached)
	}
	client.mu.Lock()
	defer client.mu.Unlock()
	if len(client.calls) != 0 {
		t.Fatalf("cache miss on second call: %v", client.calls)
	}
}

func TestLoadProductImagesRejectsBadRequests(t *testing.T) {
	app, _, _ := newTestApp(t, new(fakeEngine), fakeClients{byAccount: map[string]accountClient{}})
	if _, err := app.LoadProductImages(ProductImageRequest{StoreID: "107", Codes: []string{"1"}}); err == nil {
		t.Fatal("missing profileId accepted")
	}
	if _, err := app.LoadProductImages(ProductImageRequest{ProfileID: "p", Codes: []string{"1"}}); err == nil {
		t.Fatal("missing storeId accepted")
	}
	if results, err := app.LoadProductImages(ProductImageRequest{ProfileID: "p", StoreID: "s"}); err != nil || len(results) != 0 {
		t.Fatalf("empty codes = %v, %v; want empty slice", results, err)
	}
	tooMany := make([]string, productImageMaxBatch+1)
	for index := range tooMany {
		tooMany[index] = strings.Repeat("x", 1+index%8)
	}
	if _, err := app.LoadProductImages(ProductImageRequest{ProfileID: "p", StoreID: "s", Codes: tooMany}); err == nil {
		t.Fatal("oversized batch accepted")
	}
}

type cacheOnlyResult struct{}

func TestAllowedProductImageURL(t *testing.T) {
	allowed := []string{
		"https://img.rtacdn-os.com/20231208/55d9ff43-0762-3990-b10f-af1ef13bc08c",
		"https://cdn.dmallcdn.com/a/b.png",
		"https://a.b.rtacdn-os.com/x.jpg",
	}
	for _, raw := range allowed {
		if !allowedProductImageURL(raw) {
			t.Errorf("expected allowed: %s", raw)
		}
	}
	for _, raw := range []string{
		"",
		"http://img.rtacdn-os.com/x",
		"https://evil.com/x.png",
		"https://rtacdn-os.com/x.png",
		"https://rtacdn-os.com.evil.com/x.png",
		"https://user@img.rtacdn-os.com/x",
		"file:///c:/x.png",
		"https://img.dmallcdn.com.evil/x.png",
	} {
		if allowedProductImageURL(raw) {
			t.Errorf("expected rejected: %s", raw)
		}
	}
}

func TestMakeProductThumbnailRejectsGarbage(t *testing.T) {
	if _, err := makeProductThumbnail([]byte("not an image")); err == nil {
		t.Fatal("garbage image accepted")
	}
}

func TestProductImageFailureCacheIsShort(t *testing.T) {
	if productImageFailureTTL <= 0 || productImageFailureTTL > 5*time.Minute {
		t.Fatalf("unexpected failure TTL %v", productImageFailureTTL)
	}
	if productImageSuccessTTL < time.Hour {
		t.Fatalf("unexpected success TTL %v", productImageSuccessTTL)
	}
}
