package nativeui

import (
	"testing"

	"github.com/Miku0139oao/rta-sales-client-go/desktop"
)

func TestProductImageStoreIDPrefersSelectedStores(t *testing.T) {
	st := &State{
		analysisStores: []desktop.SalesAnalysisStore{
			{BusinessID: "101", Label: "A"},
			{BusinessID: "107", Label: "B"},
			{BusinessID: "204", Label: "C"},
		},
		analysisSelected: map[string]bool{"204": true, "107": true},
	}
	if got := st.productImageStoreID(); got != "107" {
		t.Fatalf("productImageStoreID = %q, want 107", got)
	}
	st.analysisSelected = map[string]bool{"999": true}
	if got := st.productImageStoreID(); got != "101" {
		t.Fatalf("productImageStoreID fallback = %q, want first listed store 101", got)
	}
	st.analysisStores = nil
	st.analysisSelected = map[string]bool{"999": true}
	if got := st.productImageStoreID(); got != "999" {
		t.Fatalf("productImageStoreID selected-only = %q, want 999", got)
	}
	st.analysisSelected = nil
	if got := st.productImageStoreID(); got != "" {
		t.Fatalf("productImageStoreID empty = %q, want empty", got)
	}
}

func TestProductImageStateDefaultsAndMissingProfile(t *testing.T) {
	st := &State{}
	snap := st.productImageState("p1", "107", "230987")
	if snap.loading || snap.source != nil {
		t.Fatalf("missing entry = %+v, want the quiet placeholder, not a spinner that never ends", snap)
	}
	// No profile/store/app: ensure is a silent no-op and does not create entries.
	st.ensureProductImage("230987")
	st.analysisProfileID = "p1"
	st.ensureProductImage("230987")
	if st.productImages != nil {
		t.Fatalf("unexpected product image entries: %+v", st.productImages)
	}
}
