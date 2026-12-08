package identity

import "testing"

func TestNumeraireExactPerpetualsSurviveStockTickerCollision(t *testing.T) {
	registry, err := LoadDefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	resolver := NewResolver(registry)
	for _, request := range []ResolveRequest{
		{Exchange: "variational", Symbol: "NMR", MarketTypeHint: "perpetual"},
		{Exchange: "bybit", Symbol: "NMRUSDT", MarketTypeHint: "perpetual"},
	} {
		got := resolver.Resolve(request).Market
		if got == nil || got.AssetClass != "crypto" || got.UnderlyingID != "crypto:ticker:nmr" || got.ComparisonStatus != ComparisonEligible {
			t.Fatalf("exact Numeraire contract lost identity: %s %+v", request.Exchange, got)
		}
		expectedSettlement := "USDT"
		if request.Exchange == "variational" {
			expectedSettlement = "USDC"
		}
		if got.VenueSymbol != request.Symbol || got.SettlementAsset != expectedSettlement {
			t.Fatalf("native contract changed: %+v", got)
		}
	}
	stock := resolver.Resolve(ResolveRequest{Exchange: "bitget", Symbol: "RNMRUSDT", MarketTypeHint: "spot"}).Market
	if stock == nil || stock.AssetClass != "rwa_stock" || stock.UnderlyingID == "crypto:ticker:nmr" || stock.ComparisonStatus == ComparisonEligible {
		t.Fatalf("stock collision must remain isolated: %+v", stock)
	}
}
