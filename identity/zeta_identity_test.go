package identity

import "testing"

func TestZetaChainAndQfexEquityHaveDistinctCanonicalBases(t *testing.T) {
	r, err := LoadDefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	resolver := NewResolver(r)
	for _, req := range []ResolveRequest{{Exchange: "variational", Symbol: "ZETA", MarketTypeHint: "perpetual"}, {Exchange: "bybit", Symbol: "ZETAUSDT", MarketTypeHint: "perpetual"}} {
		m := resolver.Resolve(req).Market
		if m == nil || m.BaseAsset != "ZETA" || m.AssetClass != "crypto" || m.UnderlyingID != "crypto:ticker:zeta" || m.ComparisonStatus != ComparisonEligible {
			t.Fatalf("crypto identity: %+v", m)
		}
	}
	m := resolver.Resolve(ResolveRequest{Exchange: "qfex", Symbol: "ZETA-USD", MarketTypeHint: "perpetual"}).Market
	if m == nil || m.BaseAsset != "ZETA_STOCK" || m.AssetClass != "rwa_stock" || m.UnderlyingID != "equity:qfex:perpetual:zeta-usd" || m.VenueSymbol != "ZETA-USD" || m.SettlementAsset != "USDC" || m.ComparisonStatus != ComparisonAmbiguous {
		t.Fatalf("equity isolation: %+v", m)
	}
}
