package server

import (
	"testing"

	"github.com/solobat/market-kit/curation"
	"github.com/solobat/market-kit/discovery"
	"github.com/solobat/market-kit/identity"
)

func TestReviewedQuackIdentitySurvivesWeakSyncAndStockCollision(t *testing.T) {
	checkTickerCollision(t, "Q", "crypto:ticker:q")
}

func TestReviewedO1ExchangeSurvivesWeakSyncAndStockCollision(t *testing.T) {
	checkTickerCollision(t, "O", "crypto:ticker:o")
}

func checkTickerCollision(t *testing.T, ticker, expected string) {
	t.Helper()
	app, err := New(Config{})
	if err != nil {
		t.Fatal(err)
	}
	rows := []discovery.ImportedMarket{
		{PlatformID: "variational", VenueType: "dex", MarketType: "perp", Symbol: ticker, BaseAsset: ticker, QuoteAsset: "USDC"},
		{PlatformID: "bybit", VenueType: "cex", MarketType: "perp", Symbol: ticker + "USDT", BaseAsset: ticker, QuoteAsset: "USDT"},
		{PlatformID: "binance", VenueType: "cex", MarketType: "perp", Symbol: ticker + "USDT", BaseAsset: ticker, QuoteAsset: "USDT", UnderlyingCategory: "coin"},
		{PlatformID: "bitget", VenueType: "cex", MarketType: "spot", Symbol: "R" + ticker + "USDT", BaseAsset: ticker, QuoteAsset: "USDT", AssetClassHint: "stock"},
	}
	for i := 0; i < 2; i++ {
		generated := curation.MergeGeneratedRegistry(app.generatedRegistrySnapshot(), curation.BuildGeneratedRegistry(rows), false)
		app.applyGeneratedRegistry(generated)
		var underlying string
		for _, req := range []identity.ResolveRequest{
			{Exchange: "variational", Symbol: ticker, MarketTypeHint: "perpetual"},
			{Exchange: "variational", Symbol: ticker + "/USDC", MarketTypeHint: "perpetual"},
			{Exchange: "bybit", Symbol: ticker + "USDT", MarketTypeHint: "perpetual"},
		} {
			got := app.runtimeResolver().Resolve(req)
			if got.Market == nil || got.Market.AssetClass != "crypto" || got.Market.UnderlyingID != expected || got.Market.ComparisonStatus != identity.ComparisonEligible {
				t.Fatalf("sync %d: %+v", i, got)
			}
			underlying = got.Market.UnderlyingID
		}
		stock := app.runtimeResolver().Resolve(identity.ResolveRequest{Exchange: "bitget", Symbol: "R" + ticker + "USDT", MarketTypeHint: "spot"})
		if stock.Market == nil || stock.Market.AssetClass != "rwa_stock" || stock.Market.UnderlyingID == underlying {
			t.Fatal(stock)
		}
		unknown := app.runtimeResolver().Resolve(identity.ResolveRequest{Exchange: "unverified", Symbol: ticker + "USDT", MarketTypeHint: "perpetual"})
		if unknown.Status == identity.ResolveResolved {
			t.Fatalf("unverified ticker joined reviewed market: %+v", unknown)
		}
	}
}
