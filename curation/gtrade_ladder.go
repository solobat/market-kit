package curation

import (
	"github.com/solobat/market-kit/identity"
	"strings"
)

// These raw symbols identify separate top-ladder CFD products, not token bundles.
func isGTradeLadder(exchange, marketType, symbol string) bool {
	if exchange != "gtrade" || marketType != "perpetual" {
		return false
	}
	switch strings.ToUpper(strings.TrimSpace(symbol)) {
	case "BTC1000/USD", "ETH1000/USD", "XRP1000/USD", "BNB1000/USD", "HYPE1000/USD":
		return true
	}
	return false
}

func guardGTradeLadder(o *identity.MarketOverride) {
	if !isGTradeLadder(o.Exchange, o.MarketType, o.RawSymbol) {
		return
	}
	base := strings.Split(strings.ToUpper(o.RawSymbol), "/")[0]
	o.CanonicalSymbol = base + "/USD"
	o.AssetClass = "crypto"
	o.AssetID = "crypto:gtrade:ladder:" + strings.ToLower(base)
	o.UnderlyingID = o.AssetID
	o.ComparisonKey = o.AssetID + "/USD"
	o.ComparisonStatus = identity.ComparisonAmbiguous
	o.InstrumentKind = "cfd"
	o.ContractType = "multi_collateral_cfd"
	o.SettlementAsset = ""
	o.UnitAlias = base
	o.UnitMultiplier = 1
}
