package identity

import "testing"

func TestGMXPoolAgnosticQuoteDoesNotProveCollateral(t *testing.T) {
	if got := DefaultSettlementAsset("gmx_multi_pool_perpetual_unverified", "USD"); got != "" {
		t.Fatalf("reference USD was incorrectly used as collateral: %q", got)
	}
	reg, err := LoadDefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	r := NewResolver(reg)
	for _, symbol := range []string{"UNI/USD", "ENA/USD", "ADA/USD", "PUMP/USD", "AVAX/USD", "AAVE/USD", "ARB/USD", "VVV/USD"} {
		v := r.Resolve(ResolveRequest{Exchange: "gmx", Symbol: symbol, MarketTypeHint: "perpetual"})
		if v.Market == nil || v.Market.ComparisonStatus != ComparisonAmbiguous || v.Market.SettlementAsset != "" {
			t.Fatalf("pool-agnostic key lost collateral boundary: %s %+v", symbol, v.Market)
		}
	}
}
