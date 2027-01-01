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

func derivedValue[T any](s *State, key string, build func() T) T {
	signature := s.analysisDerivedSignature()
	cache := &s.analysisDerived
	if cache.signature != signature {
		cache.signature = signature
		cache.entries = make(map[string]any, 16)
	}
	if cached, ok := cache.entries[key]; ok {
		if typed, ok := cached.(T); ok {
			return typed
		}
	}
	value := build()
	if cache.entries == nil {
		cache.entries = make(map[string]any, 16)
	}
	cache.entries[key] = value
	return value
}

func (s *State) analysisDerivedSignature() string {
	var b strings.Builder
	b.Grow(256)
	b.WriteString(s.settings.Locale)
	b.WriteByte('|')
	b.WriteString(s.activeAnalysisTabID())
	b.WriteByte('|')
	fmt.Fprintf(&b, "%p|%p|", s.analysisResult, s.analysisMemo)
	b.WriteString(s.analysisPeriodItemsOp)
	b.WriteByte('|')
	b.WriteString(strconv.Itoa(s.analysisItemsEpoch))
	b.WriteByte('|')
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
	b.WriteByte('|')
	appendFilterSignature(&b, s.currentFilterSpec())
	return b.String()
}

// clearAnalysisDerived drops memoized view derivations, releasing rows and
// export tables that are only needed while the analysis view is on screen.
func (s *State) clearAnalysisDerived() {
	s.analysisDerived = derivedSignatureCache{}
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
		// Order-independent fingerprint of the active promoter group's codes.
		var sum, xor uint64
		for code := range f.GroupCodes {
			hash := fnv1a64(code)
			sum += hash
			xor ^= hash
		}
		b.WriteByte('g')
		b.WriteString(strconv.Itoa(len(f.GroupCodes)))
		b.WriteByte(':')
		b.WriteString(strconv.FormatUint(sum, 16))
		b.WriteByte(':')
		b.WriteString(strconv.FormatUint(xor, 16))
	}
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
