package curation

import (
	"github.com/solobat/market-kit/identity"
	"strings"
)

// Reviewed native names, not a prefix/DEGEN heuristic. Neither certifies cross-venue units.
func isGTradeNamedCFD(exchange, marketType, symbol string) bool {
	if exchange != "gtrade" || marketType != "perpetual" {
		return false
	}
	s := strings.ToUpper(strings.TrimSpace(symbol))
	return s == "1000BONK/USD" || s == "POLDEGEN/USD"
}
func guardGTradeNamedCFD(o *identity.MarketOverride) {
	if !isGTradeNamedCFD(o.Exchange, o.MarketType, o.RawSymbol) {
		return
	}
	base := strings.Split(strings.ToUpper(o.RawSymbol), "/")[0]
	o.CanonicalSymbol = base + "/USD"
	o.AssetClass = "crypto"
	o.AssetID = "crypto:gtrade:unit-review:" + strings.ToLower(base)
	o.UnderlyingID = o.AssetID
	o.ComparisonKey = o.AssetID + "/USD"
	o.ComparisonStatus = identity.ComparisonAmbiguous
	o.InstrumentKind = "cfd"
	o.ContractType = "multi_collateral_cfd"
	o.SettlementAsset = ""
	o.UnitAlias = base
	o.UnitMultiplier = 1
}
