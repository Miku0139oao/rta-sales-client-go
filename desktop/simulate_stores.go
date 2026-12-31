package desktop

import (
	core "github.com/Miku0139oao/rta-sales-client-go/internal/analysiscore"
	rtasales "github.com/Miku0139oao/rta-sales-client-go/rtasales"
)

// Store simulation lives in the shared core so the desktop and browser apps
// expand and scale stores identically. These aliases keep the desktop package
// surface unchanged.
const (
	simulatedStoreMarker  = core.SimulatedStoreMarker
	maximumSimulateStores = core.MaximumSimulatedStores
)

type simulatingClient = core.SimulatingClient

func maybeSimulateClient(client accountClient, count int) accountClient {
	return core.MaybeSimulate(client, count)
}

func normalizeSimulateStoreCount(value int) int {
	return core.NormalizeSimulateStoreCount(value)
}

func expandSimulatedStores(stores []rtasales.Store, count int) []rtasales.Store {
	return core.ExpandSimulatedStores(stores, count)
}

// simulatedStoreScale keeps the desktop test helper name available.
func simulatedStoreScale(serial int) float64 { return core.SimulatedStoreScale(serial) }

func resolveSimulatedStore(businessID string) (sourceID string, scale float64, simulated bool) {
	return core.ResolveSimulatedStore(businessID)
}

// Compile-time check that the desktop client interface still matches.
var _ core.StoreClient = (accountClient)(nil)
