package identity

import "testing"

func TestVariationalEspressoCanonicalIdentity(t *testing.T) {
	registry, err := LoadDefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	resolver := NewResolver(registry)
	v := resolver.Resolve(ResolveRequest{Exchange: "variational", Symbol: "ESPRESSO", MarketTypeHint: "perpetual"}).Market
	b := resolver.Resolve(ResolveRequest{Exchange: "bybit", Symbol: "ESPUSDT", MarketTypeHint: "perpetual"}).Market
	if v == nil || b == nil {
		t.Fatal(v, b)
	}
	if v.BaseAsset != "ESP" || v.AssetID != b.AssetID || v.UnderlyingID != b.UnderlyingID || v.ComparisonStatus != ComparisonEligible {
		t.Fatal(v, b)
	}
	if v.VenueSymbol != "ESPRESSO" || v.RawSymbol != "ESPRESSO" || v.QuoteAsset != "USDC" || v.SettlementAsset != "USDC" || v.ComparisonKey != "crypto:ticker:esp/USDC" {
		t.Fatal(v)
	}
	other := resolver.Resolve(ResolveRequest{Exchange: "bybit", Symbol: "ESPRESSOUSDT", MarketTypeHint: "perpetual"}).Market
	if other != nil && other.AssetID == b.AssetID {
		t.Fatal("VAR alias leaked to another venue", other)
	}
}
