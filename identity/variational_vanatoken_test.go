package identity

import "testing"

func TestVariationalVanaTokenCanonicalIdentity(t *testing.T) {
	registry, err := LoadDefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	resolver := NewResolver(registry)
	v := resolver.Resolve(ResolveRequest{Exchange: "variational", Symbol: "VANATOKEN", MarketTypeHint: "perpetual"}).Market
	if v == nil {
		t.Fatal(v)
	}
	if v.BaseAsset != "VANA" || v.AssetID != "crypto:ticker:vana" || v.UnderlyingID != "crypto:ticker:vana" || v.ComparisonStatus != ComparisonEligible {
		t.Fatal(v)
	}
	if v.VenueSymbol != "VANATOKEN" || v.RawSymbol != "VANATOKEN" || v.QuoteAsset != "USDC" || v.SettlementAsset != "USDC" || v.ComparisonKey != "crypto:ticker:vana/USDC" {
		t.Fatal(v)
	}
	other := resolver.Resolve(ResolveRequest{Exchange: "bybit", Symbol: "VANATOKENUSDT", MarketTypeHint: "perpetual"}).Market
	if other != nil && other.AssetID == v.AssetID {
		t.Fatal("VAR alias leaked to another venue", other)
	}
}
