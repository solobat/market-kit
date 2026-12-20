package curation

import (
	"github.com/solobat/market-kit/discovery"
	"github.com/solobat/market-kit/identity"
	"strings"
)

// Low-frequency registry generation only. Native collateral is not reference quote.
func guardOKXNativeProduct(rule *identity.MarketOverride, m *discovery.InstrumentMetadata) {
	if rule.Exchange != "okx" || m == nil || m.Source != "okx" {
		return
	}
	url := strings.SplitN(m.SourceURL, "?", 2)[0]
	if url != "https://www.okx.com/api/v5/public/instruments" {
		return
	}
	prefix := strings.SplitN(rule.AssetID, ":", 2)[0]
	if rule.MarketType == "perpetual" && m.ContractType == "inverse_swap" {
		rule.AssetID = prefix + ":okx:inverse:" + strings.ToLower(rule.RawSymbol)
		rule.UnderlyingID = rule.AssetID
		_, quote, _ := strings.Cut(rule.CanonicalSymbol, "/")
		rule.ComparisonKey = rule.AssetID + "/" + quote
		rule.ComparisonStatus = identity.ComparisonAmbiguous
		rule.ContractType = "inverse_swap"
		rule.SettlementAsset = m.SettlementAsset
	}
	if rule.MarketType == "spot" && strings.EqualFold(m.NativeTradingStatus, "preopen") {
		rule.AssetID = prefix + ":okx:preopen:" + strings.ToLower(rule.RawSymbol)
		rule.UnderlyingID = rule.AssetID
		_, quote, _ := strings.Cut(rule.CanonicalSymbol, "/")
		rule.ComparisonKey = rule.AssetID + "/" + quote
		rule.ComparisonStatus = identity.ComparisonProhibited
		rule.ContractType = "preopen_spot"
	}
}

func isOKXPreopenSpot(row discovery.ImportedMarket) bool {
	m := row.InstrumentMetadata
	return strings.EqualFold(row.PlatformID, "okx") && normalizeGeneratedMarketType(row.MarketType) == "spot" && m != nil && m.Source == "okx" && strings.SplitN(m.SourceURL, "?", 2)[0] == "https://www.okx.com/api/v5/public/instruments" && strings.EqualFold(m.NativeTradingStatus, "preopen")
}
