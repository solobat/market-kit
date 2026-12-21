package curation

import (
	"github.com/solobat/market-kit/discovery"
	"github.com/solobat/market-kit/identity"
	"testing"
)

func TestGTradeNamedCFDDoesNotInheritGlobalBundle(t *testing.T) {
	rows := []discovery.ImportedMarket{{PlatformID: "gtrade", VenueType: "dex", MarketType: "perp", Symbol: "1000BONK/USD", BaseAsset: "BONK", QuoteAsset: "USD", Category: "altcoins"}, {PlatformID: "gtrade", VenueType: "dex", MarketType: "perp", Symbol: "POLDEGEN/USD", BaseAsset: "POLDEGEN", QuoteAsset: "USD", Category: "crypto-degen"}, {PlatformID: "bybit", VenueType: "cex", MarketType: "perp", Symbol: "1000BONKUSDT", BaseAsset: "1000BONK", QuoteAsset: "USDT", AssetClass: "crypto"}, {PlatformID: "binance", VenueType: "cex", MarketType: "perp", Symbol: "BONKUSDT", BaseAsset: "BONK", QuoteAsset: "USDT", AssetClass: "crypto"}}
	reg := BuildGeneratedRegistry(rows)
	res := identity.NewResolver(reg)
	for _, raw := range []string{"1000BONK/USD", "POLDEGEN/USD"} {
		m := res.Resolve(identity.ResolveRequest{Exchange: "gtrade", Symbol: raw, MarketTypeHint: "perpetual"}).Market
		if m == nil || m.CanonicalSymbol != raw || m.InstrumentKind != "cfd" || m.ComparisonStatus != identity.ComparisonAmbiguous || m.SettlementAsset != "" || m.UnitMultiplier != 1 || m.CanonicalPriceMultiplier != 1 || m.CanonicalQuantityMultiplier != 1 {
			t.Fatalf("CFD boundary: %+v", m)
		}
	}
	m := res.Resolve(identity.ResolveRequest{Exchange: "bybit", Symbol: "1000BONKUSDT", MarketTypeHint: "perpetual"}).Market
	if m == nil || m.UnitMultiplier != 1000 || m.CanonicalPriceMultiplier != .001 {
		t.Fatalf("bundle lost: %+v", m)
	}
	if isGTradeNamedCFD("bybit", "perpetual", "1000BONK/USD") {
		t.Fatal("guard escaped venue")
	}
}
