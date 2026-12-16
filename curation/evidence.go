package curation

import (
	"strings"

	"github.com/solobat/market-kit/discovery"
)

// Select once at discovery cadence; row ordering must not choose an identity.
// Generic downstream classifications are weaker than explicit venue metadata.
func selectMarketIdentityEvidence(items []discovery.ImportedMarket) ([]discovery.ImportedMarket, map[string]bool) {
	selected := map[string]discovery.ImportedMarket{}
	conflicts := map[string]bool{}
	order := make([]string, 0, len(items))
	for _, row := range items {
		if !shouldInclude(row) {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(row.PlatformID)) + "|" + strings.TrimSpace(row.Symbol) + "|" + normalizeGeneratedMarketType(row.MarketType)
		old, exists := selected[key]
		if !exists {
			selected[key] = row
			order = append(order, key)
			continue
		}
		oldRank, newRank := marketEvidenceRank(old), marketEvidenceRank(row)
		if newRank > oldRank {
			selected[key] = row
			delete(conflicts, key)
			continue
		}
		if newRank < oldRank {
			continue
		}
		same := sameGateStateEvidence(old, row) && samePopdexEvidence(old, row) && sameBinanceStateEvidence(old, row) && sameOKXStockEvidence(old, row) && sameBitgetRWAEvidence(old, row) && sameDatedProductEvidence(old, row) && strings.EqualFold(strings.TrimSpace(old.BaseAsset), strings.TrimSpace(row.BaseAsset)) && strings.EqualFold(strings.TrimSpace(old.QuoteAsset), strings.TrimSpace(row.QuoteAsset)) && inferAssetClassFromExchangeMetadata(old) == inferAssetClassFromExchangeMetadata(row)
		if !same {
			conflicts[key] = true
		}
		// Stable source tie-break only applies to equally supported identities.
		if same && strings.Compare(row.SourceID, old.SourceID) < 0 {
			selected[key] = row
		}
	}
	out := make([]discovery.ImportedMarket, 0, len(order))
	for _, key := range order {
		out = append(out, selected[key])
	}
	return out, conflicts
}
func marketEvidenceRank(row discovery.ImportedMarket) int {
	if gateInactivePhase(row.PlatformID, normalizeGeneratedMarketType(row.MarketType), row.InstrumentMetadata) != "" {
		return 7
	}
	if popdexPhase(row.PlatformID, row.InstrumentMetadata) != "" {
		return 7
	}
	if popdexUnclassified(row.PlatformID, row.InstrumentMetadata) {
		return 6
	}
	if binanceInactivePhase(row.PlatformID, row.InstrumentMetadata) != "" {
		return 7
	}

	if _, ok := discovery.OfficialPreIPOIssuer(row); ok {
		return 6
	}
	if strings.EqualFold(row.PlatformID, "hyperliquid") && row.InstrumentMetadata != nil && row.InstrumentMetadata.Source == "hyperliquid" && row.InstrumentMetadata.IsDelisted {
		return 7
	}
	if isNativeFutureMetadata(row.PlatformID, row.InstrumentMetadata) {
		return 6
	}
	if strings.EqualFold(row.PlatformID, "bybit") && isForexMarket(row) {
		return 6
	}
	if (strings.EqualFold(row.PlatformID, "okx") && isVenueStockPerpetual(row)) || isBitgetRWAPerpetual(row) || isBitgetRealitySpot(row) {
		return 6
	}
	if isForexMarket(row) || isGateIndexMarket(row) || hasExplicitRWAHint(row) {
		return 5
	}
	if hasExplicitCryptoIdentityHint(row) {
		return 4
	}
	if inferAssetClassFromExchangeMetadata(row) != "" {
		return 1
	}
	return 0
}

// These are currency-pair CFDs, not crypto tokens or stablecoin balances.
// Keep this venue/metadata scoped; an EUR ticker alone is not sufficient.
func isForexMarket(row discovery.ImportedMarket) bool {
	group := strings.ToLower(strings.TrimSpace(row.Category))
	switch strings.ToLower(strings.TrimSpace(row.PlatformID)) {
	case "gtrade":
		return group == "forex" || group == "forex-minor" || group == "forex-exotic"
	case "binance":
		m := row.InstrumentMetadata
		return normalizeGeneratedMarketType(row.MarketType) == "perpetual" && m != nil && m.Source == "binance" && strings.SplitN(m.SourceURL, "?", 2)[0] == "https://fapi.binance.com/fapi/v1/exchangeInfo" && strings.EqualFold(m.ContractType, "TRADIFI_PERPETUAL") && strings.EqualFold(m.SymbolType, "FX")
	case "bybit":
		m := row.InstrumentMetadata
		return normalizeGeneratedMarketType(row.MarketType) == "perpetual" && m != nil && m.Source == "bybit" && strings.EqualFold(m.ContractType, "LinearPerpetual") && strings.EqualFold(m.SymbolType, "forex")
	case "extended":
		return group == "fx"
	case "gate":
		return group == "forex"
	default:
		return false
	}
}

// Gate's indices include volatility benchmarks; do not label every index a stock.
func isGateIndexMarket(row discovery.ImportedMarket) bool {
	return strings.EqualFold(strings.TrimSpace(row.PlatformID), "gate") && strings.EqualFold(strings.TrimSpace(row.Category), "indices")
}

// Only native venue categories qualify; a downstream stock hint is insufficient.
func isVenueStockPerpetual(row discovery.ImportedMarket) bool {
	if normalizeGeneratedMarketType(row.MarketType) != "perpetual" {
		return false
	}
	if strings.EqualFold(row.PlatformID, "gate") {
		return strings.EqualFold(strings.TrimSpace(row.Category), "stocks")
	}
	m := row.InstrumentMetadata
	if strings.EqualFold(row.PlatformID, "okx") {
		return m != nil && m.Source == "okx" && m.SymbolType == "3" && (m.ContractType == "linear_swap" || m.ContractType == "inverse_swap")
	}
	return strings.EqualFold(row.PlatformID, "bybit") && m != nil && m.Source == "bybit" && m.ContractType == "LinearPerpetual" && (strings.EqualFold(m.SymbolType, "stock") || strings.EqualFold(m.SymbolType, "ETF"))
}

// Native wrapper evidence scopes the product; a ticker prefix alone is insufficient.
func isBitgetRealitySpot(row discovery.ImportedMarket) bool {
	m := row.InstrumentMetadata
	return strings.EqualFold(row.PlatformID, "bitget") && normalizeGeneratedMarketType(row.MarketType) == "spot" && m != nil && m.Source == "bitget" && strings.EqualFold(m.SymbolType, "stock") && m.IsReality
}

// The RWA flag alone does not identify equity, commodity, index, or share units.
func isBitgetRWAPerpetual(row discovery.ImportedMarket) bool {
	m := row.InstrumentMetadata
	return strings.EqualFold(row.PlatformID, "bitget") && normalizeGeneratedMarketType(row.MarketType) == "perpetual" && m != nil && m.Source == "bitget" && m.IsRWA && strings.EqualFold(m.ContractType, "perpetual")
}

func sameBitgetRWAEvidence(a, b discovery.ImportedMarket) bool {
	if !isBitgetRWAPerpetual(a) && !isBitgetRWAPerpetual(b) {
		return true
	}
	return isBitgetRWAPerpetual(a) && isBitgetRWAPerpetual(b) && strings.EqualFold(a.InstrumentMetadata.SettlementAsset, b.InstrumentMetadata.SettlementAsset)
}

func sameOKXStockEvidence(a, b discovery.ImportedMarket) bool {
	nativeA := strings.EqualFold(a.PlatformID, "okx") && isVenueStockPerpetual(a)
	nativeB := strings.EqualFold(b.PlatformID, "okx") && isVenueStockPerpetual(b)
	if !nativeA && !nativeB {
		return true
	}
	if !nativeA || !nativeB {
		return false
	}
	x, y := a.InstrumentMetadata, b.InstrumentMetadata
	return x.ContractType == y.ContractType && x.SettlementAsset == y.SettlementAsset && x.ContractValue == y.ContractValue && x.ContractValueCurrency == y.ContractValueCurrency && x.ContractMultiplier == y.ContractMultiplier
}
