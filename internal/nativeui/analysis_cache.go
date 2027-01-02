package nativeui

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// derivedSignatureCache memoizes expensive analysis derivations (insights,
// period totals, top rankings, category/store comparisons, product rows and
// per-view export tables) between frames.
//
// MyGo rebuilds the whole view on every frame, including frames triggered by
// hover and other short animations. Recomputing these derivations from up to
// ~200k hydrated article rows on each of those frames made hover stutter.
// Entries stay valid while the signature below is unchanged; any change to the
// report, filter, sort, period or hydrated-items epoch invalidates everything.
type derivedSignatureCache struct {
	signature string
	entries   map[string]any
}

func (cache *derivedSignatureCache) sync(signature string) {
	if cache.signature != signature || cache.entries == nil {
		cache.signature = signature
		cache.entries = make(map[string]any, 16)
	}
}

func cachedValue[T any](cache *derivedSignatureCache, key string, build func() T) T {
	if cached, ok := cache.entries[key]; ok {
		if typed, ok := cached.(T); ok {
			return typed
		}
	}
	value := build()
	cache.entries[key] = value
	return value
}

// derivedValue memoizes what depends on anything the analysis page shows.
func derivedValue[T any](s *State, key string, build func() T) T {
	s.analysisDerived.sync(s.analysisDerivedSignature())
	return cachedValue(&s.analysisDerived, key, build)
}

// rowsValue memoizes what depends only on the item rows and the filter, so
// sorting, searching a table or a late report memo never adds the rows up again.
func rowsValue[T any](s *State, key string, build func() T) T {
	s.analysisRowsDerived.sync(s.analysisRowsSignature())
	return cachedValue(&s.analysisRowsDerived, key, build)
}

func (s *State) analysisRowsSignature() string {
	var b strings.Builder
	b.Grow(160)
	b.WriteString(s.settings.Locale)
	fmt.Fprintf(&b, "|%p|", s.analysisResult)
	b.WriteString(s.analysisPeriodItemsOp)
	b.WriteByte('|')
	b.WriteString(strconv.Itoa(s.analysisItemsEpoch))
	b.WriteByte('|')
	appendFilterSignature(&b, s.currentFilterSpec())
	return b.String()
}

func (s *State) analysisDerivedSignature() string {
	var b strings.Builder
	b.Grow(256)
	b.WriteString(s.analysisRowsSignature())
	b.WriteByte('|')
	b.WriteString(s.activeAnalysisTabID())
	b.WriteByte('|')
	fmt.Fprintf(&b, "%p|", s.analysisMemo)
	if s.analysisExpired {
		b.WriteByte('1')
	} else {
		b.WriteByte('0')
	}
	b.WriteByte('|')
	b.WriteString(strconv.Itoa(normalizeRankingLimit(s.settings.RankingLimit)))
	b.WriteByte('|')
	b.WriteString(strconv.Itoa(s.analysisCatLevel))
	b.WriteByte('|')
	b.WriteString(s.analysisCatSalesPeriod)
	b.WriteByte('|')
	b.WriteString(s.analysisCatQtyPeriod)
	b.WriteByte('|')
	b.WriteString(s.analysisStoreSearchTab)
	b.WriteByte('|')
	b.WriteString(sortOrderSignature(s.analysisStoreSort.Column, s.analysisStoreSort.Descending))
	b.WriteByte('|')
	b.WriteString(strconv.Itoa(s.analysisWeekIdx))
	b.WriteByte('|')
	b.WriteString(s.analysisWeekSearch)
	b.WriteByte('|')
	b.WriteString(sortOrderSignature(s.analysisWeekSort.Column, s.analysisWeekSort.Descending))
	b.WriteByte('|')
	b.WriteString(s.analysisItemPeriod)
	b.WriteByte('|')
	b.WriteString(s.analysisItemStore)
	b.WriteByte('|')
	b.WriteString(s.analysisItemSearch)
	b.WriteByte('|')
	b.WriteString(sortOrderSignature(s.analysisItemSortSt.Column, s.analysisItemSortSt.Descending))
	b.WriteByte('|')
	if len(s.analysisTableSearch) > 0 {
		keys := make([]string, 0, len(s.analysisTableSearch))
		for key := range s.analysisTableSearch {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			b.WriteString(strconv.Quote(key))
			b.WriteByte('=')
			b.WriteString(strconv.Quote(s.analysisTableSearch[key]))
			b.WriteByte(';')
		}
	}
	return b.String()
}

// clearAnalysisDerived drops memoized view derivations, releasing rows and
// export tables that are only needed while the analysis view is on screen.
func (s *State) clearAnalysisDerived() {
	s.analysisDerived = derivedSignatureCache{}
	s.analysisRowsDerived = derivedSignatureCache{}
}

func sortOrderSignature(column string, descending bool) string {
	if descending {
		return column + ":d"
	}
	return column + ":a"
}

func appendFilterSignature(b *strings.Builder, f itemFilterSpec) {
	b.WriteString(strconv.Quote(f.Search))
	b.WriteByte('|')
	b.WriteString(strconv.Quote(f.Uncategorized))
	b.WriteByte('|')
	if f.ExcludeZeroGifts {
		b.WriteByte('1')
	} else {
		b.WriteByte('0')
	}
	if f.ExcludeStamps {
		b.WriteByte('1')
	} else {
		b.WriteByte('0')
	}
	b.WriteByte('|')
	for level := range 5 {
		selected := f.Facets[level]
		if len(selected) == 0 {
			continue
		}
		values := make([]string, 0, len(selected))
		for value, on := range selected {
			if on {
				values = append(values, value)
			}
		}
		sort.Strings(values)
		b.WriteByte('f')
		b.WriteString(strconv.Itoa(level))
		b.WriteByte(':')
		for _, value := range values {
			b.WriteString(strconv.Quote(value))
			b.WriteByte(',')
		}
		b.WriteByte(';')
	}
	if f.GroupCodes != nil {
		b.WriteByte('g')
		b.WriteString(f.GroupSignature)
	}
}

// groupCodesSignature is an order-independent fingerprint of a set of codes.
func groupCodesSignature(codes map[string]struct{}) string {
	var sum, xor uint64
	for code := range codes {
		hash := fnv1a64(code)
		sum += hash
		xor ^= hash
	}
	return strconv.Itoa(len(codes)) + ":" + strconv.FormatUint(sum, 16) + ":" + strconv.FormatUint(xor, 16)
}

func fnv1a64(value string) uint64 {
	const (
		offset = 14695981039346656037
		prime  = 1099511628211
	)
	hash := uint64(offset)
	for index := 0; index < len(value); index++ {
		hash ^= uint64(value[index])
		hash *= prime
	}
	return hash
}
