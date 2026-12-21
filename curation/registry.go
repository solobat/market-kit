package curation

import (
	"sort"
	"strings"

	"github.com/solobat/market-kit/discovery"
	"github.com/solobat/market-kit/identity"
)

const GeneratedRegistryVersion = 23

var (
	stableAssets = map[string]bool{
		"USDT": true, "USDC": true, "USD": true, "FDUSD": true, "USDE": true, "USDS": true,
		"DAI": true, "BUSD": true, "USDB": true, "USD1": true, "USDY": true, "RLUSD": true,
		"EURC": true, "EURT": true, "AEUR": true, "EURI": true, "PYUSD": true, "TUSD": true,
		"USDG": true, "USDGO": true, "USDTB": true, "WUSD": true, "XUSD": true,
	}
	rwaStockAssets = map[string]bool{
		"AAPL": true, "AAPLX": true, "AAOI": true, "ACN": true, "AMAT": true, "AMD": true, "AMZN": true,
		"ANTHROPIC": true,
		"APLD":      true, "APP": true, "ARM": true, "ASML": true, "AVGO": true, "BA": true,
		"BABA": true, "BILL": true, "BMNR": true, "COHR": true, "COIN": true, "COST": true, "CRCL": true,
		"CRWV": true, "CSCO": true, "D": true, "DAR": true, "DIA": true,
		"DIS": true, "DRAM": true, "EAT": true, "EWH": true, "EWJ": true, "EWT": true,
		"EWY": true, "F": true, "FIS": true, "FUTU": true, "GE": true, "GOOGL": true,
		"GME": true,
		"HD":  true, "HEI": true, "HIMS": true, "HOOD": true, "IAG": true, "IAU": true,
		"IBM": true, "INDA": true, "INTC": true, "IONQ": true, "ITOT": true, "IVV": true, "IWM": true,
		"JD": true, "KLAC": true, "KOPN": true, "KWEB": true, "LLY": true, "LWLG": true,
		"KORU": true, "MA": true, "MAS": true, "MCD": true, "META": true, "MP": true, "MPLX": true, "MRVL": true,
		"MSFT": true, "MSTR": true, "MU": true, "NBIS": true, "NFLX": true, "NIO": true,
		"NVDA": true, "OKLO": true, "ORCL": true, "OXY": true, "PAYP": true, "PLTR": true,
		"OPENAI": true, "PEP": true, "QCOM": true, "QQQ": true, "RDDT": true, "RIOT": true,
		"RKLB": true, "RTX": true, "SLV": true, "SNDK": true,
		"SKHYNIX": true, "SOXL": true, "SOXS": true, "SPACEX": true, "SPCX": true, "SPY": true, "SQQQ": true,
		"STXSTOCK": true, "TCOM": true, "TQQQ": true, "TSLA": true, "TSM": true, "UBER": true,
		"US100": true, "US500": true,
		"UNH": true, "USAR": true, "USO": true, "WDC": true, "WMT": true, "XLE": true, "XOM": true,
	}
	rwaCommodityAssets = map[string]bool{
		"BRENT": true, "BRENTOIL": true, "CL": true, "GOLD": true, "NATGAS": true, "NG": true,
		"XPD": true, "XPT": true, "PALLADIUM": true, "PLATINUM": true, "BZ": true, "XCU": true,
		"PAXG": true, "SILVER": true, "WTI": true, "WTIOIL": true, "XAG": true, "XAGT": true,
		"XAU": true, "XAUT": true,
	}
)

type SuspiciousCryptoCandidate struct {
	Asset      string `json:"asset"`
	Exchange   string `json:"exchange,omitempty"`
	Symbol     string `json:"symbol,omitempty"`
	MarketType string `json:"marketType,omitempty"`
	Reason     string `json:"reason"`
}

func BuildGeneratedRegistry(items []discovery.ImportedMarket) identity.Registry {
	items, conflicts := selectMarketIdentityEvidence(items)
	type generatedMarketCandidate struct {
		metadata      *discovery.InstrumentMetadata
		exchange      string
		base          string
		quote         string
		symbol        string
		marketType    string
		directClass   string
		classEvidence string
		forex         bool
		gateIndex     bool
		venueStock    bool
	}

	assets := map[string]identity.AssetAliasRule{}
	candidates := make([]generatedMarketCandidate, 0, len(items))
	hyperliquidAliases := inferHyperliquidHIP3AliasTargets(items)
	assetClassSets := generatedAssetClassSets(items)
	collisions := generatedAssetCollisions(assetClassSets)
	collisionSet := map[string]bool{}
	for _, item := range collisions {
		collisionSet[item.Symbol] = true
	}

	for _, item := range items {
		if !shouldInclude(item) {
			continue
		}

		exchange := strings.ToLower(strings.TrimSpace(item.PlatformID))
		base := strings.ToUpper(strings.TrimSpace(item.BaseAsset))
		if issuer, ok := discovery.OfficialPreIPOIssuer(item); ok {
			base = issuer
			item.AssetClass = "rwa_stock"
		}
		quote := strings.ToUpper(strings.TrimSpace(item.QuoteAsset))
		symbol := strings.TrimSpace(item.Symbol)
		marketType := normalizeGeneratedMarketType(item.MarketType)
		delisted := (exchange == "hyperliquid" && item.InstrumentMetadata != nil && item.InstrumentMetadata.Source == "hyperliquid" && item.InstrumentMetadata.IsDelisted) || gateInactivePhase(exchange, marketType, item.InstrumentMetadata) != "" || binanceInactivePhase(exchange, item.InstrumentMetadata) != "" || popdexPhase(exchange, item.InstrumentMetadata) != "" || popdexUnclassified(exchange, item.InstrumentMetadata)

		if exchange == "" || base == "" || quote == "" || symbol == "" || marketType == "" {
			continue
		}

		if exchange == "hyperliquid" && marketType == "perpetual" {
			if target, ok := hyperliquidAliases[strings.ToUpper(strings.TrimSpace(symbol))]; ok {
				base = target.Base
				if !delisted {
					ensureAsset(assets, base, target.AssetClass)
				}
			}
		}

		forex := isForexMarket(item)
		bitgetRWA := isBitgetRWAPerpetual(item)
		gateIndex := isGateIndexMarket(item)
		baseClass := classifyGeneratedAsset(item, base)
		if forex || bitgetRWA {
			baseClass = "unknown"
		}
		if collisionSet[base] && !hasExplicitCryptoIdentityHint(item) && !hasExplicitRWAHint(item) {
			baseClass = "unknown"
		}
		if !forex && !gateIndex && !bitgetRWA {
			if !collisionSet[base] && !delisted && !isGTradeLadder(exchange, marketType, symbol) && !isGTradeNamedCFD(exchange, marketType, symbol) {
				ensureAsset(assets, base, baseClass)
			}
			ensureAsset(assets, quote, classifyGeneratedAsset(item, quote))
		}
		classEvidence := ""
		if baseClass == "crypto" && hasExplicitCryptoIdentityHint(item) {
			classEvidence = "explicit_crypto"
		} else if hasExplicitRWAHint(item) {
			classEvidence = "explicit_rwa"
		}
		candidates = append(candidates, generatedMarketCandidate{
			exchange: exchange, base: base, quote: quote, symbol: symbol, marketType: marketType, directClass: baseClass, classEvidence: classEvidence, forex: forex, gateIndex: gateIndex, venueStock: isVenueStockPerpetual(item), metadata: item.InstrumentMetadata,
		})
	}

	overrides := map[string]identity.MarketOverride{}
	for _, candidate := range candidates {
		baseClass := candidate.directClass
		if !candidate.forex && !candidate.gateIndex && !collisionSet[candidate.base] && (baseClass == "" || baseClass == "unknown") {
			if asset, ok := assets[candidate.base]; ok {
				baseClass = asset.AssetClass
			}
		}
		assetID := identity.CanonicalAssetID(baseClass, candidate.base)
		comparisonKey := identity.DefaultComparisonKey(assetID, candidate.quote)
		comparisonStatus := identity.ComparisonEligible
		if comparisonKey == "" {
			comparisonStatus = identity.ComparisonAmbiguous
		}

		override := identity.MarketOverride{
			ClassificationEvidence: candidate.classEvidence,
			Exchange:               candidate.exchange,
			RawSymbol:              candidate.symbol,
			MarketType:             candidate.marketType,
			CanonicalSymbol:        candidate.base + "/" + candidate.quote,
			AssetClass:             baseClass,
			AssetID:                assetID,
			UnderlyingID:           assetID,
			ComparisonKey:          comparisonKey,
			ComparisonStatus:       comparisonStatus,
			InstrumentKind:         identity.DefaultInstrumentKind(identity.MarketType(candidate.marketType), baseClass),
			SettlementAsset:        candidate.quote,
		}
		if issuer, ok := discovery.OfficialPreIPOIssuer(discovery.ImportedMarket{PlatformID: candidate.exchange, Symbol: candidate.symbol, InstrumentMetadata: candidate.metadata}); ok {
			override.UnderlyingID = "equity:private:" + strings.ToLower(issuer)
			override.AssetID = override.UnderlyingID + ":" + candidate.exchange + ":" + strings.ToLower(candidate.symbol)
			override.ComparisonKey = override.AssetID + "/" + candidate.quote
			override.ComparisonStatus = identity.ComparisonAmbiguous
		}

		// Native stock/ETF category proves a venue product, not cross-venue units.
		if candidate.venueStock {
			override.AssetClass = "rwa_stock"
			override.AssetID = "equity:" + candidate.exchange + ":perpetual:" + strings.ToLower(candidate.symbol)
			override.UnderlyingID = override.AssetID
			override.ComparisonKey = override.AssetID + "/" + candidate.quote
			override.ComparisonStatus = identity.ComparisonAmbiguous
			override.InstrumentKind = "equity_perpetual"
			override.ContractType = "linear_perpetual"
			if candidate.exchange == "okx" {
				override.ContractType = candidate.metadata.ContractType
				override.SettlementAsset = candidate.metadata.SettlementAsset
				if override.SettlementAsset == "" {
					override.ContractType += "_unverified"
				}
			}
			if candidate.exchange == "gate" {
				override.ContractType = "stocks"
			}
		}
		if isBitgetRealitySpot(discovery.ImportedMarket{PlatformID: candidate.exchange, MarketType: candidate.marketType, InstrumentMetadata: candidate.metadata}) {
			override.AssetClass = "rwa_stock"
			override.AssetID = "equity:bitget:reality:" + strings.ToLower(candidate.symbol)
			override.UnderlyingID = override.AssetID
			override.ComparisonKey = override.AssetID + "/" + candidate.quote
			override.ComparisonStatus = identity.ComparisonAmbiguous
			override.InstrumentKind = "tokenized_equity"
			override.ContractType = "reality_stock_token"
		}
		if isBitgetRWAPerpetual(discovery.ImportedMarket{PlatformID: candidate.exchange, MarketType: candidate.marketType, InstrumentMetadata: candidate.metadata}) {
			override.AssetClass = "unknown"
			override.AssetID = "rwa:bitget:perpetual:" + strings.ToLower(candidate.symbol)
			override.UnderlyingID = override.AssetID
			override.ComparisonKey = override.AssetID + "/" + candidate.quote
			override.ComparisonStatus = identity.ComparisonAmbiguous
			override.InstrumentKind = "perpetual"
			override.ContractType = "perpetual"
			// Multiple supported collateral assets do not prove a selected settlement asset.
			override.SettlementAsset = candidate.metadata.SettlementAsset
			if override.SettlementAsset == "" {
				override.ContractType = "rwa_perpetual_unverified"
			}
		}
		guardDatedFuture(&override, candidate.metadata)
		guardHyperliquidDelisted(&override, candidate.metadata)
		if candidate.forex {
			pair := strings.ToLower(candidate.base + "-" + candidate.quote)
			override.AssetClass = "unknown" // No FX asset-class enum exists yet.
			override.AssetID = "fx:" + candidate.exchange + ":" + pair
			override.UnderlyingID = "fx:" + pair
			override.ComparisonKey = override.AssetID
			override.ComparisonStatus = identity.ComparisonProhibited
			override.InstrumentKind = "fx_cfd"
			override.ContractType = "multi_collateral_cfd"
			override.SettlementAsset = "" // Depends on the selected collateral, not quote.
			if candidate.exchange != "gtrade" {
				// Extended exposes an FX reference inside a USD-collateral product
				// (e.g. USDJPY-USD). Do not infer reference units from base/quote.
				override.UnderlyingID = override.AssetID
				override.InstrumentKind = "fx_perpetual"
				override.ContractType = "perpetual"
				override.SettlementAsset = candidate.quote
			}
		}
		if candidate.gateIndex {
			override.AssetClass = "unknown"
			override.AssetID = "index:gate:" + strings.ToLower(candidate.base)
			override.UnderlyingID = override.AssetID
			override.ComparisonKey = override.AssetID + "/" + candidate.quote
			override.ComparisonStatus = identity.ComparisonAmbiguous
			override.InstrumentKind = "index_perpetual"
			override.ContractType = "indices"
		}
		// QFEX reference currency and margin currency are independent.
		if candidate.exchange == "qfex" && candidate.metadata != nil && candidate.metadata.Source == "qfex" && strings.TrimSpace(candidate.metadata.SettlementAsset) != "" {
			override.SettlementAsset = strings.ToUpper(strings.TrimSpace(candidate.metadata.SettlementAsset))
		}
		if conflicts[overrideKey(override)] {
			override.ClassificationEvidence = "conflict"
			override.AssetClass = "unknown"
			override.AssetID = identity.CanonicalAssetID("unknown", candidate.base)
			override.UnderlyingID = override.AssetID
			override.ComparisonKey = ""
			override.ComparisonStatus = identity.ComparisonAmbiguous
			if isBitgetRWAPerpetual(discovery.ImportedMarket{PlatformID: candidate.exchange, MarketType: candidate.marketType, InstrumentMetadata: candidate.metadata}) {
				override.ContractType = "rwa_perpetual_unverified"
				override.SettlementAsset = ""
			}
			if candidate.exchange == "okx" && candidate.venueStock {
				override.ContractType = "stock_swap_unverified"
				override.SettlementAsset = ""
			}
			if override.InstrumentKind == "future" {
				override.ComparisonStatus = identity.ComparisonProhibited
				override.ContractType = "dated_future_unverified"
				override.ExpiryAtMs = 0
				override.SettlementAsset = ""
			}
		}
		guardPopdexProduct(&override, candidate.metadata, conflicts[overrideKey(override)])
		guardGateInactive(&override, candidate.metadata, conflicts[overrideKey(override)])
		guardBinanceInactive(&override, candidate.metadata)
		if conflicts[overrideKey(override)] && binanceInactivePhase(candidate.exchange, candidate.metadata) != "" {
			override.SettlementAsset = ""
			override.ContractType += "_unverified"
		}
		guardOKXNativeProduct(&override, candidate.metadata)
		guardGTradeLadder(&override)
		guardGTradeNamedCFD(&override)
		overrides[overrideKey(override)] = override
	}

	assetList := make([]identity.AssetAliasRule, 0, len(assets))
	for _, item := range assets {
		assetList = append(assetList, item)
	}
	sort.Slice(assetList, func(i, j int) bool {
		return assetList[i].Canonical < assetList[j].Canonical
	})

	overrideList := make([]identity.MarketOverride, 0, len(overrides))
	for _, item := range overrides {
		overrideList = append(overrideList, item)
	}
	sort.Slice(overrideList, func(i, j int) bool {
		if overrideList[i].Exchange == overrideList[j].Exchange {
			if overrideList[i].RawSymbol == overrideList[j].RawSymbol {
				return overrideList[i].MarketType < overrideList[j].MarketType
			}
			return overrideList[i].RawSymbol < overrideList[j].RawSymbol
		}
		return overrideList[i].Exchange < overrideList[j].Exchange
	})

	registry := identity.Registry{
		GeneratedVersion: GeneratedRegistryVersion,
		ExchangeAliases:  map[string]string{},
		AssetAliases:     assetList,
		MarketOverrides:  overrideList,
		AssetCollisions:  collisions,
	}
	registry.Normalize()
	return registry
}

func SuspiciousCryptoCandidates(items []discovery.ImportedMarket, registry identity.Registry, limit int) []SuspiciousCryptoCandidate {
	if limit <= 0 {
		limit = 25
	}
	registry.Normalize()
	assetClasses := map[string]string{}
	for _, item := range registry.AssetAliases {
		assetClasses[strings.ToUpper(strings.TrimSpace(item.Canonical))] = strings.TrimSpace(item.AssetClass)
	}

	seen := map[string]bool{}
	out := make([]SuspiciousCryptoCandidate, 0)
	for _, item := range items {
		base := strings.ToUpper(strings.TrimSpace(item.BaseAsset))
		if base == "" || stableAssets[base] || assetClasses[base] != "crypto" {
			continue
		}
		reason := suspiciousCryptoReason(item, base)
		if reason == "" {
			continue
		}
		key := base + "|" + strings.ToLower(strings.TrimSpace(item.PlatformID)) + "|" + strings.TrimSpace(item.Symbol)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, SuspiciousCryptoCandidate{
			Asset:      base,
			Exchange:   strings.ToLower(strings.TrimSpace(item.PlatformID)),
			Symbol:     strings.TrimSpace(item.Symbol),
			MarketType: normalizeGeneratedMarketType(item.MarketType),
			Reason:     reason,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Asset == out[j].Asset {
			if out[i].Exchange == out[j].Exchange {
				return out[i].Symbol < out[j].Symbol
			}
			return out[i].Exchange < out[j].Exchange
		}
		return out[i].Asset < out[j].Asset
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

func suspiciousCryptoReason(item discovery.ImportedMarket, asset string) string {
	if hasExplicitRWAHint(item) {
		return "crypto asset has explicit RWA/stock metadata"
	}
	if wrapped, base := wrappedKnownStockAsset(asset); wrapped {
		return "crypto asset looks like wrapped stock ticker " + base
	}
	if strings.Contains(normalizedHintText(item.Symbol), "stock") {
		return "crypto market symbol contains stock marker"
	}
	return ""
}

func hasExplicitRWAHint(item discovery.ImportedMarket) bool {
	hints := []string{
		item.AssetClass,
		item.AssetClassHint,
		item.Category,
		item.UnderlyingCategory,
	}
	hints = append(hints, item.Tags...)
	for _, hint := range hints {
		class := normalizeAssetClassHint(hint)
		if class == "rwa_stock" || class == "rwa_commodity" {
			return true
		}
	}
	return false
}

func wrappedKnownStockAsset(asset string) (bool, string) {
	asset = strings.ToUpper(strings.TrimSpace(asset))
	wrappers := []string{"STOCK", "ON", "G", "B", "X"}
	for _, suffix := range wrappers {
		if strings.HasSuffix(asset, suffix) && len(asset) > len(suffix) {
			base := strings.TrimSuffix(asset, suffix)
			if rwaStockAssets[base] {
				return true, base
			}
		}
	}
	if strings.HasPrefix(asset, "X") && len(asset) > 1 {
		base := strings.TrimPrefix(asset, "X")
		if rwaStockAssets[base] {
			return true, base
		}
	}
	return false, ""
}

type hyperliquidHIP3AliasTarget struct {
	Base       string
	Quote      string
	AssetClass string
}

func inferHyperliquidHIP3AliasTargets(items []discovery.ImportedMarket) map[string]hyperliquidHIP3AliasTarget {
	anchors := map[string]hyperliquidHIP3AliasTarget{}
	for _, item := range items {
		if !shouldInclude(item) {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(item.PlatformID), "hyperliquid") {
			continue
		}
		if !strings.EqualFold(strings.TrimSpace(item.VenueType), "cex") {
			continue
		}
		base := strings.ToUpper(strings.TrimSpace(item.BaseAsset))
		quote := strings.ToUpper(strings.TrimSpace(item.QuoteAsset))
		if base == "" || quote == "" {
			continue
		}
		assetClass := classifyGeneratedAsset(item, base)
		if assetClass != "rwa_stock" && assetClass != "rwa_commodity" {
			continue
		}
		if existing, ok := anchors[base]; ok && preferredStableQuote(existing.Quote, quote) != quote {
			continue
		}
		anchors[base] = hyperliquidHIP3AliasTarget{Base: base, Quote: quote, AssetClass: assetClass}
	}

	reviewed, _ := identity.LoadReviewedRegistry()
	exact := map[string]identity.MarketOverride{}
	for _, v := range reviewed.MarketOverrides {
		if v.Exchange == "hyperliquid" && v.MarketType == "perpetual" {
			exact[strings.ToUpper(v.RawSymbol)] = v
		}
	}
	out := map[string]hyperliquidHIP3AliasTarget{}
	for _, item := range items {
		if !shouldInclude(item) {
			continue
		}
		if !strings.EqualFold(strings.TrimSpace(item.PlatformID), "hyperliquid") {
			continue
		}
		if normalizeGeneratedMarketType(item.MarketType) != "perpetual" {
			continue
		}
		venueBase := hyperliquidHIP3Base(item.Symbol, item.BaseAsset)
		if venueBase == "" || !strings.Contains(strings.TrimSpace(item.Symbol), ":") {
			continue
		}
		key := strings.ToUpper(strings.TrimSpace(item.Symbol))
		if reviewed, ok := exact[key]; ok {
			base, quote, found := strings.Cut(reviewed.CanonicalSymbol, "/")
			if found {
				out[key] = hyperliquidHIP3AliasTarget{Base: base, Quote: quote, AssetClass: reviewed.AssetClass}
				continue
			}
		}
		if target, ok := anchors[venueBase]; ok {
			out[key] = target
		}

	}
	return out
}

func hyperliquidHIP3Base(symbol string, fallback string) string {
	symbol = strings.TrimSpace(symbol)
	if _, suffix, ok := strings.Cut(symbol, ":"); ok {
		return strings.ToUpper(strings.TrimSpace(suffix))
	}
	return strings.ToUpper(strings.TrimSpace(fallback))
}

func preferredStableQuote(left string, right string) string {
	left = strings.ToUpper(strings.TrimSpace(left))
	right = strings.ToUpper(strings.TrimSpace(right))
	if left == "" {
		return right
	}
	if right == "" {
		return left
	}
	order := map[string]int{"USDT": 0, "USDC": 1, "USD": 2, "FDUSD": 3}
	leftRank, leftOK := order[left]
	rightRank, rightOK := order[right]
	if leftOK && rightOK {
		if rightRank < leftRank {
			return right
		}
		return left
	}
	if rightOK && !leftOK {
		return right
	}
	return left
}

func MergeGeneratedRegistry(existing identity.Registry, generated identity.Registry, prune bool) identity.Registry {
	if prune {
		generated = backfillGeneratedRegistryIdentities(generated, generated)
		generated.GeneratedVersion = GeneratedRegistryVersion
		return generated
	}
	generated = reconcileGeneratedClassification(existing, generated)
	existing = sanitizeExistingGeneratedRegistry(existing, generated)
	generated = backfillGeneratedRegistryIdentities(generated, existing.Merge(generated))
	merged := existing.Merge(generated)
	merged.MarketOverrides = replaceCurrentGeneratedMarketOverrides(merged.MarketOverrides, generated.MarketOverrides)
	merged.GeneratedVersion = GeneratedRegistryVersion
	merged.Normalize()
	return merged
}

func backfillGeneratedRegistryIdentities(generated identity.Registry, reference identity.Registry) identity.Registry {
	generated.Normalize()
	reference.Normalize()

	aliases := make(map[string]identity.AssetAliasRule, len(reference.AssetAliases))
	for _, item := range reference.AssetAliases {
		aliases[item.Canonical] = item
	}
	collisions := map[string]bool{}
	for _, item := range reference.AssetCollisions {
		collisions[item.Symbol] = true
	}

	for idx := range generated.MarketOverrides {
		override := &generated.MarketOverrides[idx]
		// Dated-product boundaries must never be filled from a generic token alias.
		if override.ClassificationEvidence == "conflict" || ((override.Exchange == "bybit" || override.Exchange == "binance") && override.InstrumentKind == "future") {
			continue
		}
		base, quote := splitGeneratedCanonicalSymbol(override.CanonicalSymbol)
		if base == "" || quote == "" {
			continue
		}

		originalAssetIDInvalid := generatedIdentityMissing(override.AssetID)
		originalComparisonKeyInvalid := generatedIdentityMissing(override.ComparisonKey)
		assetClass := strings.ToLower(strings.TrimSpace(override.AssetClass))
		alias := aliases[base]
		if (assetClass == "" || assetClass == "unknown") && !collisions[base] {
			assetClass = alias.AssetClass
		}
		if assetClass == "" || assetClass == "unknown" {
			continue
		}

		assetID := identity.CanonicalAssetID(assetClass, base)
		underlyingID := assetID
		if !collisions[base] && alias.AssetClass == assetClass {
			if !generatedIdentityMissing(alias.AssetID) {
				assetID = alias.AssetID
			}
			if !generatedIdentityMissing(alias.UnderlyingID) {
				underlyingID = alias.UnderlyingID
			} else {
				underlyingID = assetID
			}
		}

		override.AssetClass = assetClass
		if originalAssetIDInvalid {
			override.AssetID = assetID
		}
		if generatedIdentityMissing(override.UnderlyingID) {
			override.UnderlyingID = underlyingID
		}
		if originalComparisonKeyInvalid {
			override.ComparisonKey = identity.DefaultComparisonKey(override.UnderlyingID, quote)
		}
		if override.InstrumentKind == "" || override.InstrumentKind == "unknown" {
			override.InstrumentKind = identity.DefaultInstrumentKind(identity.MarketType(override.MarketType), assetClass)
		}
		if override.SettlementAsset == "" {
			override.SettlementAsset = quote
		}
		if originalAssetIDInvalid && originalComparisonKeyInvalid && override.ComparisonKey != "" &&
			(override.ComparisonStatus == "" || override.ComparisonStatus == identity.ComparisonAmbiguous) {
			override.ComparisonStatus = identity.ComparisonEligible
		}
	}
	generated.GeneratedVersion = GeneratedRegistryVersion
	generated.Normalize()
	return generated
}

func generatedIdentityMissing(value string) bool {
	value = strings.ToLower(strings.TrimSpace(value))
	return value == "" || strings.HasPrefix(value, "unknown:")
}

func splitGeneratedCanonicalSymbol(value string) (string, string) {
	parts := strings.SplitN(strings.ToUpper(strings.TrimSpace(value)), "/", 2)
	if len(parts) != 2 {
		return "", ""
	}
	return strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])
}

func replaceCurrentGeneratedMarketOverrides(merged []identity.MarketOverride, current []identity.MarketOverride) []identity.MarketOverride {
	replacements := map[string]identity.MarketOverride{}
	for _, item := range current {
		key := overrideKey(item)
		if key == "||" {
			continue
		}
		replacements[key] = item
	}
	if len(replacements) == 0 {
		return merged
	}
	for idx, item := range merged {
		if replacement, ok := replacements[overrideKey(item)]; ok {
			merged[idx] = replacement
		}
	}
	return merged
}

func sanitizeExistingGeneratedRegistry(existing identity.Registry, current identity.Registry) identity.Registry {
	existing.Normalize()
	current.Normalize()
	collisionRegistry := identity.Registry{AssetCollisions: append(append([]identity.AssetCollision(nil), existing.AssetCollisions...), current.AssetCollisions...)}
	collisionRegistry.Normalize()
	supportedRWA := map[string]string{}
	collisions := map[string]bool{}
	for _, item := range collisionRegistry.AssetCollisions {
		collisions[item.Symbol] = true
	}
	for _, item := range current.AssetAliases {
		if item.AssetClass == "rwa_stock" || item.AssetClass == "rwa_commodity" {
			supportedRWA[item.Canonical] = item.AssetClass
		}
	}

	out := identity.Registry{
		GeneratedVersion: existing.GeneratedVersion,
		ExchangeAliases:  existing.ExchangeAliases,
		MarketOverrides:  append([]identity.MarketOverride(nil), existing.MarketOverrides...),
		AssetAliases:     make([]identity.AssetAliasRule, 0, len(existing.AssetAliases)),
		AssetCollisions:  collisionRegistry.AssetCollisions,
	}
	// Non-pruning syncs retain historical overrides. Quarantine stale dated
	// contracts even when the current catalog no longer includes them.
	for i := range out.MarketOverrides {
		rule := &out.MarketOverrides[i]
		if datedSymbolForExchange(rule.Exchange, rule.RawSymbol) && (rule.InstrumentKind != "future" || rule.ComparisonStatus == identity.ComparisonEligible) {
			guardDatedFuture(rule, nil)
		}
	}

	for _, item := range existing.AssetAliases {
		if collisions[item.Canonical] {
			continue
		}
		if currentClass, ok := supportedRWA[item.Canonical]; ok {
			item.AssetClass = currentClass
			out.AssetAliases = append(out.AssetAliases, item)
			continue
		}
		switch item.AssetClass {
		case "rwa_stock", "rwa_commodity":
			if preciseGeneratedAssetClass(item.Canonical) == item.AssetClass || supportedRWA[item.Canonical] == item.AssetClass {
				out.AssetAliases = append(out.AssetAliases, item)
			}
		default:
			out.AssetAliases = append(out.AssetAliases, item)
		}
	}
	out.Normalize()
	return out
}

func preciseGeneratedAssetClass(asset string) string {
	asset = strings.ToUpper(strings.TrimSpace(asset))
	switch {
	case stableAssets[asset]:
		return "fiat_stable"
	case rwaStockAssets[asset]:
		return "rwa_stock"
	case rwaCommodityAssets[asset]:
		return "rwa_commodity"
	default:
		return ""
	}
}

func shouldInclude(item discovery.ImportedMarket) bool {
	venueType := strings.ToLower(strings.TrimSpace(item.VenueType))
	if venueType != "cex" && venueType != "dex" {
		return false
	}
	if discovery.IsExcludedLeveragedToken(item.PlatformID, item.BaseAsset, item.Symbol) {
		return false
	}
	quote := strings.ToUpper(strings.TrimSpace(item.QuoteAsset))
	if !stableAssets[quote] && !isForexMarket(item) && !isOKXPreopenSpot(item) {
		return false
	}
	marketType := strings.ToLower(strings.TrimSpace(item.MarketType))
	return marketType == "spot" || marketType == "perp" || marketType == "perpetual" ||
		(marketType == "future" && (strings.EqualFold(item.PlatformID, "bybit") || strings.EqualFold(item.PlatformID, "binance")))
}

func normalizeGeneratedMarketType(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "spot":
		return "spot"
	case "perp", "perpetual", "swap", "linear":
		return "perpetual"
	case "future", "futures", "delivery":
		return "future"
	default:
		return ""
	}
}

func ensureAsset(target map[string]identity.AssetAliasRule, canonical string, assetClass string) {
	canonical = strings.ToUpper(strings.TrimSpace(canonical))
	assetClass = strings.TrimSpace(assetClass)
	if canonical == "" || assetClass == "" {
		return
	}
	if existing, exists := target[canonical]; exists {
		if shouldPromoteGeneratedAssetClass(existing.AssetClass, assetClass) {
			existing.AssetClass = assetClass
			existing.AssetID = identity.CanonicalAssetID(assetClass, canonical)
			existing.UnderlyingID = existing.AssetID
			target[canonical] = existing
		}
		return
	}
	target[canonical] = identity.AssetAliasRule{
		Canonical:    canonical,
		AssetClass:   assetClass,
		AssetID:      identity.CanonicalAssetID(assetClass, canonical),
		UnderlyingID: identity.CanonicalAssetID(assetClass, canonical),
		Aliases:      []string{},
	}
}

func generatedAssetClassSets(items []discovery.ImportedMarket) map[string]map[string]bool {
	out := map[string]map[string]bool{}
	for _, item := range items {
		if !shouldInclude(item) {
			continue
		}
		base := strings.ToUpper(strings.TrimSpace(item.BaseAsset))
		class := classifyGeneratedAsset(item, base)
		if base == "" || class == "" || class == "unknown" {
			continue
		}
		if class == "crypto" && !hasExplicitCryptoIdentityHint(item) {
			continue
		}
		if out[base] == nil {
			out[base] = map[string]bool{}
		}
		out[base][class] = true
	}
	return out
}

func hasExplicitCryptoIdentityHint(item discovery.ImportedMarket) bool {
	if strings.EqualFold(strings.TrimSpace(item.UnderlyingCategory), "coin") {
		return true
	}
	for _, tag := range item.Tags {
		tag = strings.ToLower(strings.TrimSpace(tag))
		if tag == "underlying-type:coin" || tag == "asset-class:crypto" {
			return true
		}
	}
	return false
}

func generatedAssetCollisions(classSets map[string]map[string]bool) []identity.AssetCollision {
	keys := make([]string, 0)
	for symbol, classes := range classSets {
		if len(classes) > 1 {
			keys = append(keys, symbol)
		}
	}
	sort.Strings(keys)
	out := make([]identity.AssetCollision, 0, len(keys))
	for _, symbol := range keys {
		classes := make([]string, 0, len(classSets[symbol]))
		for class := range classSets[symbol] {
			classes = append(classes, class)
		}
		sort.Strings(classes)
		out = append(out, identity.AssetCollision{
			Symbol:       symbol,
			AssetClasses: classes,
			Reason:       "same ticker discovered in multiple asset classes",
		})
	}
	return out
}

func shouldPromoteGeneratedAssetClass(current string, next string) bool {
	return generatedAssetClassRank(next) > generatedAssetClassRank(current)
}

func generatedAssetClassRank(assetClass string) int {
	switch strings.TrimSpace(assetClass) {
	case "fiat_stable":
		return 4
	case "rwa_stock", "rwa_commodity":
		return 3
	case "crypto":
		return 2
	case "unknown":
		return 1
	default:
		return 0
	}
}

func classifyGeneratedAsset(item discovery.ImportedMarket, asset string) string {
	if isForexMarket(item) || isGateIndexMarket(item) {
		return "unknown"
	}
	asset = strings.ToUpper(strings.TrimSpace(asset))
	if asset == "" {
		return ""
	}
	if stableAssets[asset] {
		return "fiat_stable"
	}
	// Exact native commodity identity outranks the generic TradFi equity tag.
	if strings.EqualFold(item.PlatformID, "binance") && item.InstrumentMetadata != nil {
		m := item.InstrumentMetadata
		if m.Source == "binance" && strings.SplitN(m.SourceURL, "?", 2)[0] == "https://fapi.binance.com/fapi/v1/exchangeInfo" && m.ContractType == "TRADIFI_PERPETUAL" && m.SymbolType == "COMMODITY" {
			return "rwa_commodity"
		}
	}
	// Explicit venue identity must beat ticker-only fallback lists. Generic crypto
	// labels remain weaker than known RWA tickers (some venues label every perp crypto).
	// Commodity-backed tokens such as PAXG/XAUT still carry commodity exposure.
	if hasExplicitCryptoIdentityHint(item) && !hasExplicitRWAHint(item) && asset != "PAXG" && asset != "XAUT" && asset != "XAGT" {
		return "crypto"
	}
	if fallback := inferAssetClassFallback(asset); fallback == "rwa_stock" || fallback == "rwa_commodity" {
		return fallback
	}
	if fromExchange := inferAssetClassFromExchangeMetadata(item); fromExchange != "" {
		return fromExchange
	}
	return inferAssetClassFallback(asset)
}

func inferAssetClassFromExchangeMetadata(item discovery.ImportedMarket) string {
	hints := []string{
		item.AssetClass,
		item.AssetClassHint,
		item.Category,
		item.UnderlyingCategory,
	}
	hints = append(hints, item.Tags...)

	seen := map[string]bool{}
	for _, hint := range hints {
		if assetClass := normalizeAssetClassHint(hint); assetClass != "" {
			seen[assetClass] = true
		}
	}
	for _, assetClass := range []string{"fiat_stable", "rwa_stock", "rwa_commodity", "crypto"} {
		if seen[assetClass] {
			return assetClass
		}
	}
	return ""
}

func normalizeAssetClassHint(value string) string {
	raw := normalizedHintText(value)

	switch {
	case raw == "":
		return ""
	case strings.Contains(raw, "stable"):
		return "fiat_stable"
	case strings.Contains(raw, "stock"),
		strings.Contains(raw, "equity"),
		strings.Contains(raw, "tradfi"),
		strings.Contains(raw, "share"),
		strings.Contains(raw, "security"),
		strings.Contains(raw, "etf"),
		strings.Contains(raw, "index"):
		return "rwa_stock"
	case strings.Contains(raw, "commodity"),
		strings.Contains(raw, "metal"),
		strings.Contains(raw, "gold"),
		strings.Contains(raw, "silver"),
		strings.Contains(raw, "oil"),
		strings.Contains(raw, "crude"),
		strings.Contains(raw, "gas"),
		strings.Contains(raw, "energy"):
		return "rwa_commodity"
	case strings.Contains(raw, "crypto"),
		strings.Contains(raw, "blockchain"),
		strings.Contains(raw, "defi"),
		strings.Contains(raw, "meme"),
		strings.Contains(raw, "layer 1"),
		strings.Contains(raw, "layer1"),
		strings.Contains(raw, "token"),
		strings.Contains(raw, "coin"):
		return "crypto"
	default:
		return ""
	}
}

func normalizedHintText(value string) string {
	raw := strings.ToLower(strings.TrimSpace(value))
	raw = strings.ReplaceAll(raw, "_", " ")
	raw = strings.ReplaceAll(raw, "-", " ")
	return strings.Join(strings.Fields(raw), " ")
}

func inferAssetClassFallback(asset string) string {
	switch {
	case stableAssets[asset]:
		return "fiat_stable"
	case rwaStockAssets[asset]:
		return "rwa_stock"
	case rwaCommodityAssets[asset]:
		return "rwa_commodity"
	default:
		return ""
	}
}

func overrideKey(item identity.MarketOverride) string {
	return item.Exchange + "|" + item.RawSymbol + "|" + item.MarketType
}
