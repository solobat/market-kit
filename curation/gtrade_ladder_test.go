package curation

import (
	"github.com/solobat/market-kit/discovery"
	"github.com/solobat/market-kit/identity"
	"strings"
	"testing"
)

func TestGTradeLadderDoesNotCreateGlobalScaledTokens(t *testing.T) {
	rows := []discovery.ImportedMarket{}
	for _, base := range []string{"BTC", "ETH", "XRP", "BNB", "HYPE"} {
		rows = append(rows, discovery.ImportedMarket{PlatformID: "binance", VenueType: "cex", MarketType: "perp", Symbol: base + "USDT", BaseAsset: base, QuoteAsset: "USDT", AssetClass: "crypto"}, discovery.ImportedMarket{PlatformID: "gtrade", VenueType: "dex", MarketType: "perp", Symbol: base + "1000/USD", BaseAsset: base + "1000", QuoteAsset: "USD", Category: "crypto-top-ladder", AssetClass: "crypto"})
	}
	rows = append(rows, discovery.ImportedMarket{PlatformID: "bybit", VenueType: "cex", MarketType: "perp", Symbol: "1000PEPEUSDT", BaseAsset: "1000PEPE", QuoteAsset: "USDT", AssetClass: "crypto"}, discovery.ImportedMarket{PlatformID: "binance", VenueType: "cex", MarketType: "perp", Symbol: "PEPEUSDT", BaseAsset: "PEPE", QuoteAsset: "USDT", AssetClass: "crypto"})
	// A consumer may have already stripped the suffix from baseAsset.
	rows = append(rows, discovery.ImportedMarket{SourceID: "slipstream", PlatformID: "gtrade", VenueType: "dex", MarketType: "perp", Symbol: "BTC1000/USD", BaseAsset: "BTC", QuoteAsset: "USD", AssetClass: "crypto"})
	reg := BuildGeneratedRegistry(rows)
	for _, asset := range reg.AssetAliases {
		for _, unit := range asset.UnitAliases {
			if strings.HasSuffix(unit.Alias, "1000") {
				t.Fatalf("ladder emitted global bundle: %+v", unit)
			}
		}
	}
	resolver := identity.NewResolver(reg)
	for _, base := range []string{"BTC", "ETH", "XRP", "BNB", "HYPE"} {
		m := resolver.Resolve(identity.ResolveRequest{Exchange: "gtrade", Symbol: base + "1000/USD", MarketTypeHint: "perpetual"}).Market
		if m == nil || m.CanonicalSymbol != base+"1000/USD" || m.AssetID != "crypto:gtrade:ladder:"+strings.ToLower(base)+"1000" || m.ComparisonStatus != identity.ComparisonAmbiguous || m.UnitMultiplier != 1 || m.CanonicalPriceMultiplier != 1 || m.CanonicalQuantityMultiplier != 1 || m.SettlementAsset != "" || m.ContractType != "multi_collateral_cfd" {
			t.Fatalf("unsafe ladder: %+v", m)
		}
	}
	m := resolver.Resolve(identity.ResolveRequest{Exchange: "bybit", Symbol: "1000PEPEUSDT", MarketTypeHint: "perpetual"}).Market
	if m == nil || m.UnitMultiplier != 1000 || m.CanonicalPriceMultiplier != .001 {
		t.Fatalf("lost actual bundle: %+v", m)
	}
}
