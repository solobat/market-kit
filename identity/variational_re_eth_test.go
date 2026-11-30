package identity

import "testing"

func TestVariationalReEthCanonicalIdentity(t *testing.T) {
	registry, err := LoadDefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	resolver := NewResolver(registry)
	v := resolver.Resolve(ResolveRequest{Exchange: "variational", Symbol: "RE_ETH", MarketTypeHint: "perpetual"}).Market
	if v == nil {
		t.Fatal(v)
	}
	if v.BaseAsset != "RE" || v.AssetID != "crypto:ticker:re" || v.UnderlyingID != "crypto:ticker:re" || v.ComparisonStatus != ComparisonEligible {
		t.Fatal(v)
	}
	if v.VenueSymbol != "RE_ETH" || v.RawSymbol != "RE_ETH" || v.QuoteAsset != "USDC" || v.SettlementAsset != "USDC" || v.ComparisonKey != "crypto:ticker:re/USDC" {
		t.Fatal(v)
	}
	other := resolver.Resolve(ResolveRequest{Exchange: "bybit", Symbol: "RE_ETHUSDT", MarketTypeHint: "perpetual"}).Market
	if other != nil && other.AssetID == v.AssetID {
		t.Fatal("VAR alias leaked to another venue", other)
	}
}
