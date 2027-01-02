package nativeui

import (
	"sort"
	"strings"
	"time"

	"github.com/Miku0139oao/rta-sales-client-go/desktop"
	"github.com/egoist/mygo/ui"
)

// Product image state for the product details dialog.
//
// Thumbnails are fetched asynchronously through desktop.App.LoadProductImages
// (RTA appQuery/detail + CDN image) and kept for the lifetime of the window so
// reopening a product does not hit the network again. Errors are silent in the
// dialog: the tile simply falls back to a neutral placeholder icon.
type productImageEntry struct {
	loading     bool
	source      ui.ImageSource
	result      desktop.ProductImageResult
	err         string
	lastAttempt time.Time
}

type productImageSnapshot struct {
	loading bool
	source  ui.ImageSource
	result  desktop.ProductImageResult
	err     string
}

// productImageRetryAfter is how long a failed lookup waits before the dialog
// tries again on its own.
const productImageRetryAfter = 30 * time.Second

// productImageStoreID picks an authorized business store for the product
// detail lookup: a store selected in the current analysis first, then any
// listed store, then any selected store id.
func (s *State) productImageStoreID() string {
	for _, store := range s.analysisStores {
		if s.analysisSelected[store.BusinessID] {
			return store.BusinessID
		}
	}
	if len(s.analysisStores) > 0 {
		return s.analysisStores[0].BusinessID
	}
	if len(s.analysisSelected) > 0 {
		ids := make([]string, 0, len(s.analysisSelected))
		for id, on := range s.analysisSelected {
			if on {
				ids = append(ids, id)
			}
		}
		if len(ids) > 0 {
			sort.Strings(ids)
			return ids[0]
		}
	}
	return ""
}

func productImageCacheKey(profileID, storeID, code string) string {
	return profileID + "\x00" + storeID + "\x00" + code
}

// ensureProductImage starts loading the thumbnail and metadata for code when
// it is not cached yet.
func (s *State) ensureProductImage(code string) {
	code = strings.TrimSpace(code)
	profileID := strings.TrimSpace(s.analysisProfileID)
	storeID := s.productImageStoreID()
	if code == "" || profileID == "" || storeID == "" || s.app == nil {
		return
	}
	key := productImageCacheKey(profileID, storeID, code)
	now := time.Now()
	s.productImageMu.Lock()
	if s.productImages == nil {
		s.productImages = make(map[string]*productImageEntry)
	}
	entry := s.productImages[key]
	if entry != nil {
		if entry.loading {
			s.productImageMu.Unlock()
			return
		}
		if entry.err == "" || now.Sub(entry.lastAttempt) < productImageRetryAfter {
			s.productImageMu.Unlock()
			return
		}
	} else {
		entry = &productImageEntry{}
		s.productImages[key] = entry
	}
	entry.loading = true
	entry.err = ""
	entry.lastAttempt = now
	s.productImageMu.Unlock()

	s.runAsync(func() {
		results, err := s.app.LoadProductImages(desktop.ProductImageRequest{
			ProfileID: profileID,
			StoreID:   storeID,
			Codes:     []string{code},
		})
		var result desktop.ProductImageResult
		errMsg := ""
		switch {
		case err != nil:
			errMsg = err.Error()
		case len(results) == 0:
			errMsg = "no product image result"
		default:
			result = results[0]
			errMsg = result.Error
		}
		var source ui.ImageSource
		if errMsg == "" && len(result.Thumbnail) > 0 {
			decoded, decodeErr := ui.DecodeImage(result.Thumbnail)
			if decodeErr != nil {
				errMsg = decodeErr.Error()
			} else {
				source = decoded
			}
		}
		s.update(func() {
			s.productImageMu.Lock()
			defer s.productImageMu.Unlock()
			current := s.productImages[key]
			if current == nil {
				return
			}
			current.loading = false
			current.source = source
			current.result = result
			current.err = errMsg
		})
	})
}

func (s *State) productImageState(profileID, storeID, code string) productImageSnapshot {
	if s == nil {
		return productImageSnapshot{}
	}
	key := productImageCacheKey(profileID, storeID, code)
	s.productImageMu.Lock()
	defer s.productImageMu.Unlock()
	entry := s.productImages[key]
	if entry == nil {
		return productImageSnapshot{} // never asked for, so nothing to wait on
	}
	return productImageSnapshot{
		loading: entry.loading,
		source:  entry.source,
		result:  entry.result,
		err:     entry.err,
	}
}

// renderProductThumbnail draws the product tile used in the details dialog
// header: the thumbnail when available, a spinner while loading, or a quiet
// package placeholder when the product has no image.
func (s *State) renderProductThumbnail(c *ui.Context, p *palette, code string) {
	s.renderProductThumbnailSized(c, p, code, 76)
}

func (s *State) renderProductThumbnailSized(c *ui.Context, p *palette, code string, size float32) {
	profileID := strings.TrimSpace(s.analysisProfileID)
	storeID := s.productImageStoreID()
	snap := s.productImageState(profileID, storeID, code)
	radius := size * 0.16
	tile := ui.Box(c).
		Size(size, size).
		Radius(radius).
		Clip().
		Background(p.field).
		Border(1, p.line.Alpha(0.75)).
		Shrink(0)
	switch {
	case snap.source != nil:
		tile.Children(func() {
			ui.Image(c, snap.source).Size(size, size).Fit(ui.Contain)
		})
	case snap.loading:
		tile.Center().Children(func() {
			ui.Spinner(c).Size(size*0.26, size*0.26).TextColor(p.muted)
		})
	default:
		tile.Center().Children(func() {
			ui.Icon(c, iconPackage).Size(size*0.34, size*0.34).TextColor(p.muted.Alpha(0.55))
		})
	}
}

// productImageThumbnailOptional renders a small thumbnail only when the image
// is already loaded, so cards do not flash placeholders while images arrive.
func (s *State) productImageThumbnailOptional(c *ui.Context, p *palette, code string, size float32) {
	profileID := strings.TrimSpace(s.analysisProfileID)
	storeID := s.productImageStoreID()
	snap := s.productImageState(profileID, storeID, code)
	if snap.source == nil {
		return
	}
	ui.Box(c).
		Size(size, size).
		Radius(size*0.22).
		Clip().
		Background(p.field).
		Border(1, p.subtleLine).
		Shrink(0).
		Children(func() {
			ui.Image(c, snap.source).Size(size, size).Fit(ui.Contain)
		})
}
