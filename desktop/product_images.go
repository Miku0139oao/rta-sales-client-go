package desktop

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/Miku0139oao/rta-sales-client-go/rtasales"
)

const (
	productImageThumbSize    = 160
	productImageMaxBytes     = 8 << 20
	productImageMaxBatch     = 80
	productImageFetchWorkers = 4
	productImageSuccessTTL   = 12 * time.Hour
	productImageFailureTTL   = 2 * time.Minute
)

// ProductImageRequest asks for product thumbnails for one account/store.
// Article codes are business article codes (matnr).
type ProductImageRequest struct {
	ProfileID string   `json:"profileId"`
	StoreID   string   `json:"storeId"`
	Codes     []string `json:"codes"`
	Refresh   bool     `json:"refresh,omitempty"`
}

// ProductImageResult carries the product metadata and a small PNG/JPEG
// thumbnail (square, at most 160px) suitable for native image widgets.
type ProductImageResult struct {
	Code      string `json:"code"`
	GoodsName string `json:"goodsName,omitempty"`
	Brand     string `json:"brand,omitempty"`
	Spec      string `json:"spec,omitempty"`
	ImageURL  string `json:"imageUrl,omitempty"`
	Thumbnail []byte `json:"thumbnail,omitempty"`
	Error     string `json:"error,omitempty"`
}

type productImageCacheEntry struct {
	result  ProductImageResult
	expires time.Time
}

type productDetailClient interface {
	ProductDetail(ctx context.Context, businessStoreID, articleCode string) (rtasales.ProductDetail, error)
}

// LoadProductImages fetches product details (including the product image URL
// from RTA's appQuery/detail endpoint) and downloads a cached thumbnail for
// each requested article code. Individual failures are reported per result so
// one missing product never hides the others.
func (a *App) LoadProductImages(request ProductImageRequest) ([]ProductImageResult, error) {
	releaseAdmission, admissionErr := a.admitWork()
	if admissionErr != nil {
		return nil, admissionErr
	}
	defer releaseAdmission()
	profileID := strings.TrimSpace(request.ProfileID)
	storeID := strings.TrimSpace(request.StoreID)
	if profileID == "" {
		return nil, errors.New("profileId is required")
	}
	if storeID == "" {
		return nil, errors.New("storeId is required")
	}
	codes := make([]string, 0, len(request.Codes))
	seen := make(map[string]bool, len(request.Codes))
	for _, raw := range request.Codes {
		code := strings.TrimSpace(raw)
		if code == "" || seen[code] {
			continue
		}
		seen[code] = true
		codes = append(codes, code)
	}
	if len(codes) == 0 {
		return []ProductImageResult{}, nil
	}
	if len(codes) > productImageMaxBatch {
		return nil, fmt.Errorf("at most %d article codes per request", productImageMaxBatch)
	}

	results := make([]ProductImageResult, len(codes))
	pending := make([]string, 0, len(codes))
	indexByCode := make(map[string]int, len(codes))
	now := time.Now()
	a.productImageMu.Lock()
	for index, code := range codes {
		key := productImageCacheKey(profileID, storeID, code)
		if entry, ok := a.productImageCache[key]; ok && now.Before(entry.expires) {
			results[index] = cloneProductImageResult(entry.result)
			continue
		}
		indexByCode[code] = index
		pending = append(pending, code)
	}
	a.productImageMu.Unlock()
	if len(pending) == 0 {
		return results, nil
	}

	session, err := a.salesAnalysisAccountClient(profileID)
	if err != nil {
		return nil, err
	}
	client, ok := session.client.(productDetailClient)
	if !ok {
		return nil, errors.New("product images are not supported by the configured account client")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	fetcher := &productThumbnailFetcher{client: productImageHTTPClient()}
	fetched := make([]ProductImageResult, len(pending))
	workers := productImageFetchWorkers
	if workers > len(pending) {
		workers = len(pending)
	}
	jobs := make(chan int)
	var wg sync.WaitGroup
	for worker := 0; worker < workers; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for jobIndex := range jobs {
				code := pending[jobIndex]
				detail, detailErr := client.ProductDetail(ctx, storeID, code)
				if detailErr != nil {
					fetched[jobIndex] = ProductImageResult{Code: code, Error: detailErr.Error()}
					continue
				}
				result := ProductImageResult{
					Code:      code,
					GoodsName: detail.GoodsName,
					Brand:     detail.Brand,
					Spec:      detail.Spec,
				}
				if fetcher.allowed(detail.ImageURL) {
					result.ImageURL = detail.ImageURL
					thumbnail, thumbErr := fetcher.thumbnail(ctx, detail.ImageURL)
					if thumbErr != nil {
						result.Error = thumbErr.Error()
					} else {
						result.Thumbnail = thumbnail
					}
				} else if strings.TrimSpace(detail.ImageURL) != "" {
					result.Error = "product image URL is not from an allowed CDN host"
				}
				fetched[jobIndex] = result
			}
		}()
	}
	for jobIndex := range pending {
		jobs <- jobIndex
	}
	close(jobs)
	wg.Wait()

	a.productImageMu.Lock()
	if a.productImageCache == nil {
		a.productImageCache = make(map[string]productImageCacheEntry)
	}
	for jobIndex, code := range pending {
		result := fetched[jobIndex]
		ttl := productImageSuccessTTL
		if result.Error != "" || result.Thumbnail == nil {
			if result.Thumbnail == nil && result.Error == "" {
				// No image on the product record: cache the positive result.
				ttl = productImageSuccessTTL
			} else {
				ttl = productImageFailureTTL
			}
		}
		key := productImageCacheKey(profileID, storeID, code)
		a.productImageCache[key] = productImageCacheEntry{result: cloneProductImageResult(result), expires: time.Now().Add(ttl)}
		results[indexByCode[code]] = result
	}
	a.productImageMu.Unlock()
	return results, nil
}

func productImageCacheKey(profileID, storeID, code string) string {
	return profileID + "\x00" + storeID + "\x00" + code
}

func cloneProductImageResult(result ProductImageResult) ProductImageResult {
	if result.Thumbnail != nil {
		result.Thumbnail = append([]byte(nil), result.Thumbnail...)
	}
	return result
}

// productImageHTTPClient builds the CDN download client; tests replace it to
// serve images without network access.
var productImageHTTPClient = func() *http.Client {
	return &http.Client{Timeout: 12 * time.Second}
}

type productThumbnailFetcher struct {
	client *http.Client
}

func (f *productThumbnailFetcher) allowed(raw string) bool {
	return allowedProductImageURL(raw)
}

func allowedProductImageURL(raw string) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return false
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme != "https" || parsed.User != nil || parsed.Host == "" {
		return false
	}
	host := strings.ToLower(parsed.Hostname())
	for _, suffix := range []string{".rtacdn-os.com", ".dmallcdn.com"} {
		if strings.HasSuffix(host, suffix) && len(host) > len(suffix) {
			return true
		}
	}
	return false
}

func (f *productThumbnailFetcher) thumbnail(ctx context.Context, imageURL string) ([]byte, error) {
	if !allowedProductImageURL(imageURL) {
		return nil, errors.New("product image URL is not from an allowed CDN host")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, imageURL, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/118.0.0.0 Safari/537.36")
	request.Header.Set("Accept", "image/avif,image/webp,image/apng,image/*,*/*;q=0.8")
	request.Header.Set("Referer", "https://partner.rta-os.com/")
	response, err := f.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("download product image: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, fmt.Errorf("download product image: HTTP %d", response.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, productImageMaxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("download product image: %w", err)
	}
	if len(data) > productImageMaxBytes {
		return nil, errors.New("product image exceeds size limit")
	}
	return makeProductThumbnail(data)
}

func makeProductThumbnail(data []byte) ([]byte, error) {
	source, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decode product image: %w", err)
	}
	canvas := image.NewRGBA(image.Rect(0, 0, productImageThumbSize, productImageThumbSize))
	for index := range canvas.Pix {
		canvas.Pix[index] = 255
	}
	bounds := source.Bounds()
	srcW, srcH := bounds.Dx(), bounds.Dy()
	if srcW <= 0 || srcH <= 0 {
		return nil, errors.New("product image is empty")
	}
	scale := float64(productImageThumbSize) / float64(max(srcW, srcH))
	dstW := max(1, int(float64(srcW)*scale+0.5))
	dstH := max(1, int(float64(srcH)*scale+0.5))
	offsetX := (productImageThumbSize - dstW) / 2
	offsetY := (productImageThumbSize - dstH) / 2
	drawScaledBilinear(canvas, bounds.Min.X, bounds.Min.Y, srcW, srcH, source, offsetX, offsetY, dstW, dstH)
	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, canvas, &jpeg.Options{Quality: 82}); err != nil {
		return nil, fmt.Errorf("encode product thumbnail: %w", err)
	}
	return encoded.Bytes(), nil
}

// drawScaledBilinear resamples src into dst at the given destination rectangle.
func drawScaledBilinear(dst *image.RGBA, srcX0, srcY0, srcW, srcH int, src image.Image, dstX0, dstY0, dstW, dstH int) {
	for y := 0; y < dstH; y++ {
		sy := (float64(y)+0.5)*float64(srcH)/float64(dstH) - 0.5
		y0 := int(sy)
		if sy < 0 {
			y0 = 0
		}
		y1 := y0 + 1
		fy := sy - float64(y0)
		if y0 < 0 {
			y0, fy = 0, 0
		}
		if y1 >= srcH {
			y1 = srcH - 1
		}
		if y0 >= srcH {
			y0 = srcH - 1
		}
		for x := 0; x < dstW; x++ {
			sx := (float64(x)+0.5)*float64(srcW)/float64(dstW) - 0.5
			x0 := int(sx)
			if sx < 0 {
				x0 = 0
			}
			x1 := x0 + 1
			fx := sx - float64(x0)
			if x0 < 0 {
				x0, fx = 0, 0
			}
			if x1 >= srcW {
				x1 = srcW - 1
			}
			if x0 >= srcW {
				x0 = srcW - 1
			}
			c00 := color.NRGBAModel.Convert(src.At(srcX0+x0, srcY0+y0)).(color.NRGBA)
			c10 := color.NRGBAModel.Convert(src.At(srcX0+x1, srcY0+y0)).(color.NRGBA)
			c01 := color.NRGBAModel.Convert(src.At(srcX0+x0, srcY0+y1)).(color.NRGBA)
			c11 := color.NRGBAModel.Convert(src.At(srcX0+x1, srcY0+y1)).(color.NRGBA)
			mix := func(v00, v10, v01, v11 uint8) uint8 {
				top := float64(v00)*(1-fx) + float64(v10)*fx
				bottom := float64(v01)*(1-fx) + float64(v11)*fx
				value := top*(1-fy) + bottom*fy
				if value < 0 {
					return 0
				}
				if value > 255 {
					return 255
				}
				return uint8(value + 0.5)
			}
			alpha := mix(c00.A, c10.A, c01.A, c11.A)
			r := mix(c00.R, c10.R, c01.R, c11.R)
			g := mix(c00.G, c10.G, c01.G, c11.G)
			b := mix(c00.B, c10.B, c01.B, c11.B)
			if alpha < 255 {
				// Composite over the white canvas background.
				blend := func(channel uint8) uint8 {
					return uint8((float64(channel)*float64(alpha)+255*float64(255-alpha))/255 + 0.5)
				}
				r, g, b = blend(r), blend(g), blend(b)
			}
			dst.SetRGBA(dstX0+x, dstY0+y, color.RGBA{R: r, G: g, B: b, A: 255})
		}
	}
}
