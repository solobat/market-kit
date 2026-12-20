package bootstrap

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/solobat/market-kit/discovery"
)

const (
	BuiltInSourceID    = "market-kit-bootstrap"
	BuiltInSourceLabel = "交易所直连启动数据"
	BuiltInSourceURL   = "builtin:bootstrap"

	binanceSpotExchangeInfoURL = "https://api.binance.com/api/v3/exchangeInfo?permissions=SPOT&symbolStatus=TRADING"
	binanceWeb3OndoStockURL    = "https://www.binance.com/bapi/defi/v1/public/wallet-direct/buw/wallet/market/token/rwa/stock/detail/list/ai"
	backpackMarketsURL         = "https://api.backpack.exchange/api/v1/markets"
)

type collector struct {
	id      string
	label   string
	fetch   func(context.Context, *http.Client) ([]discovery.ImportedMarket, error)
	enabled bool
}

type binanceWeb3StockToken struct {
	Ticker             string `json:"ticker"`
	UnderlyingSymbol   string `json:"underlyingSymbol"`
	StockSymbol        string `json:"stockSymbol"`
	AssetSymbol        string `json:"assetSymbol"`
	Symbol             string `json:"symbol"`
	TokenSymbol        string `json:"tokenSymbol"`
	Name               string `json:"name"`
	TokenName          string `json:"tokenName"`
	QuoteAsset         string `json:"quoteAsset"`
	QuoteSymbol        string `json:"quoteSymbol"`
	ChainID            string `json:"chainId"`
	ChainName          string `json:"chainName"`
	ContractAddress    string `json:"contractAddress"`
	Contract           string `json:"contract"`
	Type               any    `json:"type"`
	Status             string `json:"status"`
	TradingStatus      string `json:"tradingStatus"`
	ST                 any    `json:"st"`
	IsST               any    `json:"isST"`
	PreDelisting       any    `json:"preDelisting"`
	InDelisting        any    `json:"in_delisting"`
	ExternalURL        string `json:"externalUrl"`
	URL                string `json:"url"`
	Provider           string `json:"provider"`
	UnderlyingCategory string `json:"underlyingCategory"`
	Category           string `json:"category"`
}

func FetchDefault(ctx context.Context, client *http.Client) (discovery.ImportEnvelope, error) {
	return Fetch(ctx, client, nil)
}

func Fetch(ctx context.Context, client *http.Client, sourceIDs []string) (discovery.ImportEnvelope, error) {
	selected := map[string]bool{}
	for _, sourceID := range sourceIDs {
		sourceID = strings.ToLower(strings.TrimSpace(sourceID))
		if sourceID != "" {
			selected[sourceID] = true
		}
	}

	items := make([]discovery.ImportedMarket, 0, 2048)
	var failed []string
	var failedSources []string
	for _, source := range collectors() {
		if !source.enabled {
			continue
		}
		if len(selected) > 0 && !selected[source.id] {
			continue
		}
		fetched, err := source.fetch(ctx, client)
		if err != nil {
			if len(selected) > 0 {
				return discovery.ImportEnvelope{}, fmt.Errorf("%s: %w", source.id, err)
			}
			failedSources = append(failedSources, source.id)
			failed = append(failed, fmt.Sprintf("%s: %v", source.id, err))
			continue
		}
		items = append(items, fetched...)
	}
	if len(items) == 0 && len(failed) > 0 {
		return discovery.ImportEnvelope{}, fmt.Errorf("all bootstrap collectors failed: %s", strings.Join(failed, "; "))
	}

	sort.SliceStable(items, func(i, j int) bool {
		if items[i].PlatformID == items[j].PlatformID {
			if items[i].MarketType == items[j].MarketType {
				return items[i].Symbol < items[j].Symbol
			}
			return items[i].MarketType < items[j].MarketType
		}
		return items[i].PlatformID < items[j].PlatformID
	})

	return discovery.ImportEnvelope{
		FailedSources: failedSources,
		Source:        discovery.SourceKindBootstrap,
		GeneratedAt:   time.Now().UTC(),
		Items:         items,
	}, nil
}

func collectors() []collector {
	return []collector{
		{id: "grvt", label: "GRVT", fetch: fetchGRVTReference, enabled: true},
		{id: "extended", label: "Extended", fetch: fetchExtendedReference, enabled: true},
		{id: "gtrade", label: "gTrade", fetch: fetchGTradeReference, enabled: true},
		{id: "popdex", label: "Popdex", fetch: fetchPopdex, enabled: true},
		{id: "arcus", label: "Arcus", fetch: fetchArcus, enabled: true},
		{id: "qfex", label: "QFEX", fetch: fetchQfex, enabled: true},
		{id: "binance", label: "Binance", fetch: fetchBinance, enabled: true},
		{id: "binance-web3", label: "Binance Web3", fetch: fetchBinanceWeb3OndoStocks, enabled: true},
		{id: "bybit", label: "Bybit", fetch: fetchBybit, enabled: true},
		{id: "okx", label: "OKX", fetch: fetchOKX, enabled: true},
		{id: "bitget", label: "Bitget", fetch: fetchBitget, enabled: true},
		{id: "gate", label: "Gate", fetch: fetchGate, enabled: true},
		{id: "hyperliquid", label: "Hyperliquid", fetch: fetchHyperliquid, enabled: true},
		{id: "backpack", label: "Backpack", fetch: fetchBackpack, enabled: true},
	}
}

func fetchBackpack(ctx context.Context, client *http.Client) ([]discovery.ImportedMarket, error) {
	type market struct {
		Symbol         string `json:"symbol"`
		BaseSymbol     string `json:"baseSymbol"`
		QuoteSymbol    string `json:"quoteSymbol"`
		MarketType     string `json:"marketType"`
		OrderBookState string `json:"orderBookState"`
		Visible        *bool  `json:"visible"`
		RWAMarketType  string `json:"rwaMarketType"`
	}

	var payload []market
	if err := fetchJSON(ctx, client, http.MethodGet, backpackMarketsURL, nil, &payload); err != nil {
		return nil, err
	}

	seenAt := time.Now().UTC()
	out := make([]discovery.ImportedMarket, 0, len(payload))
	for _, item := range payload {
		marketType, supported := normalizeBackpackMarketType(item.MarketType)
		if !supported {
			continue
		}
		symbol := strings.TrimSpace(item.Symbol)
		base := normalizeBackpackBaseAsset(item.BaseSymbol, item.RWAMarketType)
		quote := strings.ToUpper(strings.TrimSpace(item.QuoteSymbol))
		if symbol == "" || base == "" || quote == "" {
			continue
		}
		assetClassHint, tags := backpackAssetClassification(item.RWAMarketType)
		status := normalizeBackpackOrderBookState(item.OrderBookState)
		if item.Visible != nil && !*item.Visible {
			status = "paused"
		}
		out = append(out, discovery.ImportedMarket{
			SourceID:           BuiltInSourceID,
			PlatformID:         "backpack",
			Platform:           "Backpack",
			VenueType:          "cex",
			MarketType:         marketType,
			Symbol:             symbol,
			BaseAsset:          base,
			QuoteAsset:         quote,
			AssetClassHint:     assetClassHint,
			Category:           strings.ToLower(strings.TrimSpace(item.MarketType)),
			UnderlyingCategory: strings.ToLower(strings.TrimSpace(item.RWAMarketType)),
			Tags:               tags,
			Status:             status,
			ExternalURL:        "https://backpack.exchange/trade/" + symbol,
			FirstSeenAt:        seenAt,
			LastSeenAt:         seenAt,
		})
	}
	return out, nil
}

func normalizeBackpackMarketType(value string) (string, bool) {
	switch strings.ToUpper(strings.TrimSpace(value)) {
	case "SPOT":
		return "spot", true
	case "PERP", "IPERP":
		return "perp", true
	case "DATED":
		return "future", true
	default:
		return "", false
	}
}

func normalizeBackpackBaseAsset(value string, rwaMarketType string) string {
	base := strings.ToUpper(strings.TrimSpace(value))
	if strings.TrimSpace(rwaMarketType) != "" {
		base = strings.TrimSuffix(base, ".US")
	}
	return base
}

func backpackAssetClassification(rwaMarketType string) (assetClassHint string, tags []string) {
	rwaMarketType = strings.ToUpper(strings.TrimSpace(rwaMarketType))
	switch rwaMarketType {
	case "STOCK":
		return "stock", []string{"backpack-rwa", "tokenized-stock", "rwa-market-type:stock"}
	case "INDEX":
		return "index", []string{"backpack-rwa", "tokenized-index", "rwa-market-type:index"}
	default:
		return "crypto", []string{"backpack-crypto"}
	}
}

func normalizeBackpackOrderBookState(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "open":
		return "live"
	case "closed":
		return "paused"
	default:
		return "unknown"
	}
}

func fetchBinance(ctx context.Context, client *http.Client) ([]discovery.ImportedMarket, error) {
	type symbol struct {
		Symbol            string         `json:"symbol"`
		Status            string         `json:"status"`
		BaseAsset         string         `json:"baseAsset"`
		QuoteAsset        string         `json:"quoteAsset"`
		Permissions       []string       `json:"permissions"`
		PermissionSets    permissionList `json:"permissionSets"`
		DeliveryDate      int64          `json:"deliveryDate"`
		MarginAsset       string         `json:"marginAsset"`
		ContractType      string         `json:"contractType"`
		UnderlyingType    string         `json:"underlyingType"`
		UnderlyingSubType []string       `json:"underlyingSubType"`
		ST                any            `json:"st"`
		IsST              any            `json:"isST"`
		PreDelisting      any            `json:"preDelisting"`
		InDelisting       any            `json:"in_delisting"`
	}
	type response struct {
		Symbols []symbol `json:"symbols"`
	}

	var spot response
	if err := fetchJSON(ctx, client, http.MethodGet, binanceSpotExchangeInfoURL, nil, &spot); err != nil {
		return nil, err
	}

	var perp response
	if err := fetchJSON(ctx, client, http.MethodGet, "https://fapi.binance.com/fapi/v1/exchangeInfo", nil, &perp); err != nil {
		return nil, err
	}

	seenAt := time.Now().UTC()
	out := make([]discovery.ImportedMarket, 0, len(spot.Symbols)+len(perp.Symbols))
	for _, item := range spot.Symbols {
		if !isBinanceTradableSpotSymbol(item.Status, item.Permissions, item.PermissionSets) {
			continue
		}
		st := sourceBool(item.ST, item.IsST)
		preDelisting := sourceBool(item.PreDelisting, item.InDelisting)
		out = append(out, discovery.ImportedMarket{
			SourceID:     BuiltInSourceID,
			PlatformID:   "binance",
			Platform:     "Binance",
			VenueType:    "cex",
			MarketType:   "spot",
			Symbol:       strings.TrimSpace(item.Symbol),
			BaseAsset:    strings.TrimSpace(item.BaseAsset),
			QuoteAsset:   strings.TrimSpace(item.QuoteAsset),
			Status:       normalizeBinanceStatus(item.Status),
			ST:           st,
			PreDelisting: preDelisting,
			Flags:        discovery.NormalizeMarketFlags(nil, st, preDelisting),
			ExternalURL:  "https://www.binance.com/en/trade/" + strings.ToUpper(item.BaseAsset) + "_" + strings.ToUpper(item.QuoteAsset),
			FirstSeenAt:  seenAt,
			LastSeenAt:   seenAt,
		})
	}
	for _, item := range perp.Symbols {
		marketType := "perp"
		metadata := binanceDescriptionMetadata(item.UnderlyingType, item.BaseAsset, seenAt)
		if metadata == nil {
			metadata = &discovery.InstrumentMetadata{}
		}
		metadata.Source = "binance"
		metadata.SourceURL = "https://fapi.binance.com/fapi/v1/exchangeInfo"
		metadata.ObservedAt = seenAt
		metadata.NativeTradingStatus = item.Status
		metadata.ContractType = item.ContractType
		metadata.SymbolType = item.UnderlyingType
		metadata.SettlementAsset = item.MarginAsset
		quarter := strings.TrimSuffix(strings.ToUpper(item.ContractType), "_DELIVERING")
		if quarter == "CURRENT_QUARTER" || quarter == "NEXT_QUARTER" {
			marketType = "future"
			metadata.ExpiryAtMs = item.DeliveryDate
		}
		assetClassHint, underlyingCategory, tags := binanceFuturesClassification(item.ContractType, item.UnderlyingType, item.UnderlyingSubType)
		st := sourceBool(item.ST, item.IsST)
		preDelisting := sourceBool(item.PreDelisting, item.InDelisting)
		out = append(out, discovery.ImportedMarket{
			InstrumentMetadata: metadata,
			SourceID:           BuiltInSourceID,
			PlatformID:         "binance",
			Platform:           "Binance",
			VenueType:          "cex",
			MarketType:         marketType,
			Symbol:             strings.TrimSpace(item.Symbol),
			BaseAsset:          strings.TrimSpace(item.BaseAsset),
			QuoteAsset:         strings.TrimSpace(item.QuoteAsset),
			AssetClassHint:     assetClassHint,
			Category:           strings.ToLower(strings.TrimSpace(item.ContractType)),
			UnderlyingCategory: underlyingCategory,
			Tags:               tags,
			Status:             normalizeBinanceStatus(item.Status),
			ST:                 st,
			PreDelisting:       preDelisting,
			Flags:              discovery.NormalizeMarketFlags(nil, st, preDelisting),
			ExternalURL:        "https://www.binance.com/en/futures/" + strings.ToUpper(item.Symbol),
			FirstSeenAt:        seenAt,
			LastSeenAt:         seenAt,
		})
	}
	return out, nil
}

func isBinanceTradableSpotSymbol(status string, permissions []string, permissionSets []string) bool {
	if normalizeBinanceStatus(status) != "live" {
		return false
	}
	if len(permissionSets) > 0 {
		return containsFold(permissionSets, "SPOT")
	}
	if len(permissions) > 0 {
		return containsFold(permissions, "SPOT")
	}
	return true
}

type permissionList []string

func (permissions *permissionList) UnmarshalJSON(payload []byte) error {
	var nested [][]string
	if err := json.Unmarshal(payload, &nested); err == nil {
		flattened := make([]string, 0)
		for _, set := range nested {
			flattened = append(flattened, set...)
		}
		*permissions = flattened
		return nil
	}

	var flat []string
	if err := json.Unmarshal(payload, &flat); err == nil {
		*permissions = flat
		return nil
	}

	var single string
	if err := json.Unmarshal(payload, &single); err == nil {
		if strings.TrimSpace(single) == "" {
			*permissions = nil
		} else {
			*permissions = []string{single}
		}
		return nil
	}

	if string(bytes.TrimSpace(payload)) == "null" {
		*permissions = nil
		return nil
	}
	return fmt.Errorf("unsupported permission list shape")
}

func binanceFuturesClassification(contractType string, underlyingType string, underlyingSubTypes []string) (assetClassHint string, underlyingCategory string, tags []string) {
	contractType = strings.ToUpper(strings.TrimSpace(contractType))
	underlyingType = strings.ToUpper(strings.TrimSpace(underlyingType))
	subTypes := make([]string, 0, len(underlyingSubTypes))
	for _, item := range underlyingSubTypes {
		item = strings.TrimSpace(item)
		if item != "" {
			subTypes = append(subTypes, item)
		}
	}

	switch {
	case underlyingType == "COMMODITY":
		assetClassHint = "commodity"
		underlyingCategory = "commodity"
	case underlyingType == "FX":
		assetClassHint = "unknown"
		underlyingCategory = "fx"
	case strings.Contains(contractType, "TRADIFI"), underlyingType == "EQUITY", containsFold(subTypes, "TradFi"):
		assetClassHint = "equity"
		underlyingCategory = "equity"
	case underlyingType == "COIN":
		assetClassHint = "crypto"
		underlyingCategory = "coin"
	default:
		return "", "", nil
	}

	tags = append(tags, "binance-futures")
	if contractType != "" {
		tags = append(tags, "contract-type:"+contractType)
	}
	if underlyingType != "" {
		tags = append(tags, "underlying-type:"+underlyingType)
	}
	for _, item := range subTypes {
		tags = append(tags, "underlying-subtype:"+item)
	}
	return assetClassHint, underlyingCategory, tags
}

func containsFold(items []string, target string) bool {
	for _, item := range items {
		if strings.EqualFold(strings.TrimSpace(item), target) {
			return true
		}
	}
	return false
}

func sourceBool(values ...any) bool {
	for _, value := range values {
		switch typed := value.(type) {
		case nil:
			continue
		case bool:
			if typed {
				return true
			}
		case float64:
			if typed != 0 {
				return true
			}
		case string:
			raw := strings.ToLower(strings.TrimSpace(typed))
			switch raw {
			case "1", "true", "t", "yes", "y", "on", "enabled", "st", "special_treatment", "special treatment", "pre_delisting", "pre-delisting", "in_delisting":
				return true
			}
		default:
			if sourceBool(fmt.Sprint(typed)) {
				return true
			}
		}
	}
	return false
}

func fetchBinanceWeb3OndoStocks(ctx context.Context, client *http.Client) ([]discovery.ImportedMarket, error) {
	type response struct {
		Data json.RawMessage `json:"data"`
	}

	var payload response
	if err := fetchJSONWithHeaders(ctx, client, http.MethodGet, binanceWeb3OndoStockURL, nil, binanceWeb3Headers(), &payload); err != nil {
		return nil, err
	}

	tokens := decodeBinanceWeb3StockTokens(payload.Data)
	seenAt := time.Now().UTC()
	out := make([]discovery.ImportedMarket, 0, len(tokens))
	for _, item := range tokens {
		if !isOndoProviderType(item.Type) {
			continue
		}

		base := strings.ToUpper(strings.TrimSpace(firstNonEmpty(
			item.Ticker,
			item.UnderlyingSymbol,
			item.StockSymbol,
			item.AssetSymbol,
		)))
		symbol := strings.TrimSpace(firstNonEmpty(item.Symbol, item.TokenSymbol, base))
		if base == "" && symbol != "" {
			base = strings.ToUpper(symbol)
		}
		if base == "" || symbol == "" {
			continue
		}

		chain := strings.TrimSpace(firstNonEmpty(item.ChainName, item.ChainID))
		contract := strings.TrimSpace(firstNonEmpty(item.ContractAddress, item.Contract))
		tags := []string{"binance-web3", "ondo", "tokenized-stock"}
		if contract != "" {
			tags = append(tags, "contract:"+contract)
		}
		st := sourceBool(item.ST, item.IsST)
		preDelisting := sourceBool(item.PreDelisting, item.InDelisting)

		out = append(out, discovery.ImportedMarket{
			SourceID:           BuiltInSourceID,
			PlatformID:         "binance-web3",
			Platform:           "Binance Web3",
			VenueType:          "web3",
			MarketType:         "spot",
			Symbol:             symbol,
			BaseAsset:          base,
			QuoteAsset:         strings.ToUpper(strings.TrimSpace(firstNonEmpty(item.QuoteAsset, item.QuoteSymbol, "USD"))),
			AssetClassHint:     "stock",
			Category:           firstNonEmpty(item.Category, "tokenized_stock"),
			UnderlyingCategory: firstNonEmpty(item.UnderlyingCategory, "stock"),
			Tags:               tags,
			Chain:              chain,
			Status:             normalizeBinanceWeb3Status(firstNonEmpty(item.TradingStatus, item.Status)),
			ST:                 st,
			PreDelisting:       preDelisting,
			Flags:              discovery.NormalizeMarketFlags(nil, st, preDelisting),
			ExternalURL:        firstNonEmpty(item.ExternalURL, item.URL, "https://www.binance.com/en/web3"),
			FirstSeenAt:        seenAt,
			LastSeenAt:         seenAt,
		})
	}
	return out, nil
}

func decodeBinanceWeb3StockTokens(raw json.RawMessage) []binanceWeb3StockToken {
	var direct []binanceWeb3StockToken
	if err := json.Unmarshal(raw, &direct); err == nil && len(direct) > 0 {
		return direct
	}

	var wrapped struct {
		List      []binanceWeb3StockToken `json:"list"`
		Items     []binanceWeb3StockToken `json:"items"`
		Rows      []binanceWeb3StockToken `json:"rows"`
		TokenList []binanceWeb3StockToken `json:"tokenList"`
		StockList []binanceWeb3StockToken `json:"stockList"`
	}
	if err := json.Unmarshal(raw, &wrapped); err == nil {
		out := make(
			[]binanceWeb3StockToken,
			0,
			len(wrapped.List)+len(wrapped.Items)+len(wrapped.Rows)+len(wrapped.TokenList)+len(wrapped.StockList),
		)
		out = append(out, wrapped.List...)
		out = append(out, wrapped.Items...)
		out = append(out, wrapped.Rows...)
		out = append(out, wrapped.TokenList...)
		out = append(out, wrapped.StockList...)
		if len(out) > 0 {
			return out
		}
	}

	var decoded any
	if err := json.Unmarshal(raw, &decoded); err == nil {
		var out []binanceWeb3StockToken
		collectBinanceWeb3StockTokens(decoded, &out)
		return out
	}

	return nil
}

func collectBinanceWeb3StockTokens(value any, out *[]binanceWeb3StockToken) {
	switch typed := value.(type) {
	case []any:
		for _, item := range typed {
			collectBinanceWeb3StockTokens(item, out)
		}
	case map[string]any:
		if looksLikeBinanceWeb3StockToken(typed) {
			payload, err := json.Marshal(typed)
			if err == nil {
				var token binanceWeb3StockToken
				if json.Unmarshal(payload, &token) == nil {
					*out = append(*out, token)
					return
				}
			}
		}
		for _, item := range typed {
			collectBinanceWeb3StockTokens(item, out)
		}
	}
}

func looksLikeBinanceWeb3StockToken(item map[string]any) bool {
	for _, key := range []string{
		"ticker",
		"underlyingSymbol",
		"stockSymbol",
		"assetSymbol",
		"tokenSymbol",
		"contractAddress",
	} {
		if strings.TrimSpace(fmt.Sprint(item[key])) != "" && fmt.Sprint(item[key]) != "<nil>" {
			return true
		}
	}
	return false
}

func fetchBybit(ctx context.Context, client *http.Client) ([]discovery.ImportedMarket, error) {
	spot, err := fetchBybitCategory(ctx, client, "spot", "spot")
	if err != nil {
		return nil, err
	}
	perp, err := fetchBybitCategory(ctx, client, "linear", "perp")
	if err != nil {
		return nil, err
	}
	return append(spot, perp...), nil
}

func fetchBybitCategory(ctx context.Context, client *http.Client, category, marketType string) ([]discovery.ImportedMarket, error) {
	type item struct {
		ContractType     string `json:"contractType"`
		DeliveryTime     string `json:"deliveryTime"`
		SettleCoin       string `json:"settleCoin"`
		FullName         string `json:"fullName"`
		DisplayName      string `json:"displayName"`
		MarketRegion     string `json:"marketRegion"`
		UnderlyingTicker string `json:"underlyingTicker"`
		Symbol           string `json:"symbol"`
		Status           string `json:"status"`
		BaseCoin         string `json:"baseCoin"`
		QuoteCoin        string `json:"quoteCoin"`
		SymbolType       string `json:"symbolType"`
		ST               any    `json:"st"`
		IsST             any    `json:"isST"`
		PreDelisting     any    `json:"preDelisting"`
		InDelisting      any    `json:"in_delisting"`
	}
	type response struct {
		Result struct {
			List           []item `json:"list"`
			NextPageCursor string `json:"nextPageCursor"`
		} `json:"result"`
	}

	endpoint := fmt.Sprintf("https://api.bybit.com/v5/market/instruments-info?category=%s&limit=1000", category)
	var payload response
	seenCursors := map[string]bool{}
	nextURL := endpoint
	for {
		var page response
		if err := fetchJSON(ctx, client, http.MethodGet, nextURL, nil, &page); err != nil {
			return nil, err
		}
		payload.Result.List = append(payload.Result.List, page.Result.List...)
		cursor := page.Result.NextPageCursor
		if cursor == "" {
			break
		}
		if seenCursors[cursor] || len(seenCursors) >= 20 {
			return nil, fmt.Errorf("Bybit repeated or excessive metadata pagination")
		}
		seenCursors[cursor] = true
		nextURL = endpoint + "&cursor=" + url.QueryEscape(cursor)
	}

	seenAt := time.Now().UTC()
	out := make([]discovery.ImportedMarket, 0, len(payload.Result.List))
	for _, item := range payload.Result.List {
		base := strings.TrimSpace(item.BaseCoin)
		quote := strings.TrimSpace(item.QuoteCoin)
		if base == "" || quote == "" {
			base, quote = splitSymbol(item.Symbol)
		}
		assetClassHint, tags := bybitAssetClassification(item.SymbolType)
		actualMarketType := marketType
		expiry, _ := strconv.ParseInt(item.DeliveryTime, 10, 64)
		if strings.EqualFold(item.ContractType, "LinearFutures") || strings.EqualFold(item.ContractType, "InverseFutures") {
			actualMarketType = "future"
		}

		st := sourceBool(item.ST, item.IsST)
		preDelisting := sourceBool(item.PreDelisting, item.InDelisting)
		out = append(out, discovery.ImportedMarket{
			InstrumentMetadata: &discovery.InstrumentMetadata{
				ContractType: strings.TrimSpace(item.ContractType), SettlementAsset: strings.TrimSpace(item.SettleCoin), ExpiryAtMs: expiry,
				FullName: strings.TrimSpace(item.FullName), DisplayName: strings.TrimSpace(item.DisplayName),
				MarketRegion: strings.TrimSpace(item.MarketRegion), UnderlyingTicker: strings.TrimSpace(item.UnderlyingTicker),
				SymbolType: strings.TrimSpace(item.SymbolType), Source: "bybit", SourceURL: endpoint, ObservedAt: seenAt,
			},
			SourceID:       BuiltInSourceID,
			PlatformID:     "bybit",
			Platform:       "Bybit",
			VenueType:      "cex",
			MarketType:     actualMarketType,
			Symbol:         strings.TrimSpace(item.Symbol),
			BaseAsset:      base,
			QuoteAsset:     quote,
			AssetClassHint: assetClassHint,
			Category:       category,
			Tags:           tags,
			Status:         normalizeBybitStatus(item.Status),
			ST:             st,
			PreDelisting:   preDelisting,
			Flags:          discovery.NormalizeMarketFlags(nil, st, preDelisting),
			ExternalURL:    "https://www.bybit.com/trade/usdt/" + strings.ToUpper(item.Symbol),
			FirstSeenAt:    seenAt,
			LastSeenAt:     seenAt,
		})
	}
	return out, nil
}

func bybitAssetClassification(symbolType string) (assetClassHint string, tags []string) {
	symbolType = strings.ToLower(strings.TrimSpace(symbolType))
	switch symbolType {
	case "stock", "etf":
		return "stock", []string{"bybit-stock"}
	default:
		return "", nil
	}
}

func fetchOKX(ctx context.Context, client *http.Client) ([]discovery.ImportedMarket, error) {
	spot, err := fetchOKXType(ctx, client, "SPOT", "spot")
	if err != nil {
		return nil, err
	}
	perp, err := fetchOKXType(ctx, client, "SWAP", "perp")
	if err != nil {
		return nil, err
	}
	return append(spot, perp...), nil
}

func fetchOKXType(ctx context.Context, client *http.Client, instType, marketType string) ([]discovery.ImportedMarket, error) {
	type item struct {
		CTValCcy     string `json:"ctValCcy"`
		InstCategory string `json:"instCategory"`
		CTType       string `json:"ctType"`
		CTVal        string `json:"ctVal"`
		CTMult       string `json:"ctMult"`
		SettleCcy    string `json:"settleCcy"`
		InstID       string `json:"instId"`
		BaseCcy      string `json:"baseCcy"`
		QuoteCcy     string `json:"quoteCcy"`
		State        string `json:"state"`
		ST           any    `json:"st"`
		IsST         any    `json:"isST"`
		PreDelisting any    `json:"preDelisting"`
		InDelisting  any    `json:"in_delisting"`
	}
	type response struct {
		Data []item `json:"data"`
	}

	url := fmt.Sprintf("https://www.okx.com/api/v5/public/instruments?instType=%s", instType)
	var payload response
	if err := fetchJSON(ctx, client, http.MethodGet, url, nil, &payload); err != nil {
		return nil, err
	}

	seenAt := time.Now().UTC()
	out := make([]discovery.ImportedMarket, 0, len(payload.Data))
	for _, item := range payload.Data {
		base := strings.TrimSpace(item.BaseCcy)
		quote := strings.TrimSpace(item.QuoteCcy)
		if base == "" || quote == "" {
			base, quote = splitDelimitedSymbol(item.InstID)
		}
		var metadata *discovery.InstrumentMetadata
		classHint := ""
		if instType == "SWAP" && (item.CTType == "linear" || item.CTType == "inverse") {
			if item.InstCategory == "3" {
				classHint = "stock"
			}
			metadata = &discovery.InstrumentMetadata{Source: "okx", SourceURL: url, ObservedAt: seenAt, SymbolType: item.InstCategory, ContractType: item.CTType + "_swap", SettlementAsset: strings.TrimSpace(item.SettleCcy), ContractValue: item.CTVal, ContractValueCurrency: item.CTValCcy, ContractMultiplier: item.CTMult}
		}
		if metadata == nil {
			metadata = &discovery.InstrumentMetadata{Source: "okx", SourceURL: url, ObservedAt: seenAt}
		}
		metadata.NativeTradingStatus = item.State
		st := sourceBool(item.ST, item.IsST)
		preDelisting := sourceBool(item.PreDelisting, item.InDelisting)
		out = append(out, discovery.ImportedMarket{
			InstrumentMetadata: metadata,
			AssetClassHint:     classHint,
			SourceID:           BuiltInSourceID,
			PlatformID:         "okx",
			Platform:           "OKX",
			VenueType:          "cex",
			MarketType:         marketType,
			Symbol:             strings.TrimSpace(item.InstID),
			BaseAsset:          base,
			QuoteAsset:         quote,
			Category:           strings.ToLower(instType),
			Status:             normalizeSimpleLiveState(item.State),
			ST:                 st,
			PreDelisting:       preDelisting,
			Flags:              discovery.NormalizeMarketFlags(nil, st, preDelisting),
			ExternalURL:        "https://www.okx.com/trade-swap/" + strings.ToLower(item.InstID),
			FirstSeenAt:        seenAt,
			LastSeenAt:         seenAt,
		})
	}
	return out, nil
}

func fetchBitget(ctx context.Context, client *http.Client) ([]discovery.ImportedMarket, error) {
	type spotSymbol struct {
		Symbol       string `json:"symbol"`
		Category     string `json:"category"`
		BaseCoin     string `json:"baseCoin"`
		QuoteCoin    string `json:"quoteCoin"`
		SymbolType   string `json:"symbolType"`
		Status       string `json:"status"`
		IsRWA        string `json:"isRwa"`
		IsReality    string `json:"isReality"`
		ST           any    `json:"st"`
		IsST         any    `json:"isST"`
		PreDelisting any    `json:"preDelisting"`
		InDelisting  any    `json:"in_delisting"`
	}
	type spotResponse struct {
		Data []spotSymbol `json:"data"`
	}

	var spot spotResponse
	if err := fetchJSON(ctx, client, http.MethodGet, "https://api.bitget.com/api/v3/market/instruments?category=SPOT", nil, &spot); err != nil {
		return nil, err
	}

	type contract struct {
		IsRWA              string   `json:"isRwa"`
		SymbolType         string   `json:"symbolType"`
		SupportMarginCoins []string `json:"supportMarginCoins"`
		Symbol             string   `json:"symbol"`
		BaseCoin           string   `json:"baseCoin"`
		QuoteCoin          string   `json:"quoteCoin"`
		SymbolStatus       string   `json:"symbolStatus"`
		ST                 any      `json:"st"`
		IsST               any      `json:"isST"`
		PreDelisting       any      `json:"preDelisting"`
		InDelisting        any      `json:"in_delisting"`
	}
	type contractResponse struct {
		Data []contract `json:"data"`
	}

	var perp contractResponse
	if err := fetchJSON(ctx, client, http.MethodGet, "https://api.bitget.com/api/v2/mix/market/contracts?productType=USDT-FUTURES", nil, &perp); err != nil {
		return nil, err
	}

	seenAt := time.Now().UTC()
	out := make([]discovery.ImportedMarket, 0, len(spot.Data)+len(perp.Data))
	for _, item := range spot.Data {
		base := strings.TrimSpace(item.BaseCoin)
		assetClassHint := ""
		category := strings.ToLower(strings.TrimSpace(item.Category))
		tags := []string(nil)
		// IPO Prime stock tokens are not Reality rTokens. Preserve their native
		// bases while retaining the official stock category.
		if strings.EqualFold(strings.TrimSpace(item.SymbolType), "stock") {
			assetClassHint = "stock"
			category = "stock"
			tags = []string{"bitget-stock"}
		}
		if isBitgetRealityStock(item.IsReality, item.SymbolType) {
			base = bitgetRealityUnderlying(base)
			assetClassHint = "stock"
			tags = []string{"bitget-reality", "rtoken", "tokenized-stock"}
			category = "stock"
		}
		var metadata *discovery.InstrumentMetadata
		if strings.EqualFold(strings.TrimSpace(item.SymbolType), "stock") {
			metadata = &discovery.InstrumentMetadata{Source: "bitget", SourceURL: "https://api.bitget.com/api/v3/market/instruments?category=SPOT", ObservedAt: seenAt, SymbolType: strings.TrimSpace(item.SymbolType), IsReality: isBitgetRealityStock(item.IsReality, item.SymbolType)}
		}
		st := sourceBool(item.ST, item.IsST)
		preDelisting := sourceBool(item.PreDelisting, item.InDelisting)
		out = append(out, discovery.ImportedMarket{
			SourceID:           BuiltInSourceID,
			PlatformID:         "bitget",
			InstrumentMetadata: metadata,
			Platform:           "Bitget",
			VenueType:          "cex",
			MarketType:         "spot",
			Symbol:             strings.TrimSpace(item.Symbol),
			BaseAsset:          base,
			QuoteAsset:         strings.TrimSpace(item.QuoteCoin),
			AssetClassHint:     assetClassHint,
			Category:           category,
			Tags:               tags,
			Status:             normalizeBitgetInstrumentStatus(item.Status),
			ST:                 st,
			PreDelisting:       preDelisting,
			Flags:              discovery.NormalizeMarketFlags(nil, st, preDelisting),
			ExternalURL:        "https://www.bitget.com/spot/" + strings.ToUpper(item.Symbol),
			FirstSeenAt:        seenAt,
			LastSeenAt:         seenAt,
		})
	}
	for _, item := range perp.Data {
		var metadata *discovery.InstrumentMetadata
		if strings.EqualFold(strings.TrimSpace(item.IsRWA), "yes") {
			settle := ""
			if len(item.SupportMarginCoins) == 1 {
				settle = strings.ToUpper(strings.TrimSpace(item.SupportMarginCoins[0]))
			}
			metadata = &discovery.InstrumentMetadata{Source: "bitget", SourceURL: "https://api.bitget.com/api/v2/mix/market/contracts?productType=USDT-FUTURES", ObservedAt: seenAt, IsRWA: true, ContractType: strings.TrimSpace(item.SymbolType), SettlementAsset: settle}
		}
		st := sourceBool(item.ST, item.IsST)
		preDelisting := sourceBool(item.PreDelisting, item.InDelisting)
		out = append(out, discovery.ImportedMarket{
			InstrumentMetadata: metadata,
			SourceID:           BuiltInSourceID,
			PlatformID:         "bitget",
			Platform:           "Bitget",
			VenueType:          "cex",
			MarketType:         "perp",
			Symbol:             strings.TrimSpace(item.Symbol),
			BaseAsset:          strings.TrimSpace(item.BaseCoin),
			QuoteAsset:         strings.TrimSpace(item.QuoteCoin),
			Category:           "usdt-futures",
			Status:             normalizeSimpleLiveState(item.SymbolStatus),
			ST:                 st,
			PreDelisting:       preDelisting,
			Flags:              discovery.NormalizeMarketFlags(nil, st, preDelisting),
			ExternalURL:        "https://www.bitget.com/futures/usdt/" + strings.ToUpper(item.Symbol),
			FirstSeenAt:        seenAt,
			LastSeenAt:         seenAt,
		})
	}
	return out, nil
}

func isBitgetRealityStock(isReality string, symbolType string) bool {
	return strings.EqualFold(strings.TrimSpace(isReality), "yes") &&
		strings.EqualFold(strings.TrimSpace(symbolType), "stock")
}

func bitgetRealityUnderlying(baseCoin string) string {
	baseCoin = strings.TrimSpace(baseCoin)
	if len(baseCoin) > 1 && baseCoin[0] == 'r' {
		return strings.ToUpper(baseCoin[1:])
	}
	return strings.ToUpper(baseCoin)
}

func fetchGate(ctx context.Context, client *http.Client) ([]discovery.ImportedMarket, error) {
	type pair struct {
		ID           string `json:"id"`
		Base         string `json:"base"`
		Quote        string `json:"quote"`
		TradeStatus  string `json:"trade_status"`
		ST           any    `json:"st"`
		IsST         any    `json:"isST"`
		PreDelisting any    `json:"preDelisting"`
		InDelisting  any    `json:"in_delisting"`
	}
	var spot []pair
	if err := fetchJSON(ctx, client, http.MethodGet, "https://api.gateio.ws/api/v4/spot/currency_pairs", nil, &spot); err != nil {
		return nil, err
	}

	type contract struct {
		Name         string `json:"name"`
		ContractType string `json:"contract_type"`
		QuantoBase   string `json:"quanto_base"`
		Settle       string `json:"settle"`
		InDelisting  bool   `json:"in_delisting"`
		ST           any    `json:"st"`
		IsST         any    `json:"isST"`
		PreDelisting any    `json:"preDelisting"`
	}
	var perp []contract
	if err := fetchJSON(ctx, client, http.MethodGet, "https://api.gateio.ws/api/v4/futures/usdt/contracts", nil, &perp); err != nil {
		return nil, err
	}

	seenAt := time.Now().UTC()
	out := make([]discovery.ImportedMarket, 0, len(spot)+len(perp))
	for _, item := range spot {
		st := sourceBool(item.ST, item.IsST)
		preDelisting := sourceBool(item.PreDelisting, item.InDelisting)
		market := discovery.ImportedMarket{
			SourceID:     BuiltInSourceID,
			PlatformID:   "gate",
			Platform:     "Gate",
			VenueType:    "cex",
			MarketType:   "spot",
			Symbol:       strings.TrimSpace(item.ID),
			BaseAsset:    strings.TrimSpace(item.Base),
			QuoteAsset:   strings.TrimSpace(item.Quote),
			Status:       normalizeGateTradeStatus(item.TradeStatus),
			ST:           st,
			PreDelisting: preDelisting,
			Flags:        discovery.NormalizeMarketFlags(nil, st, preDelisting),
			ExternalURL:  "https://www.gate.com/trade/" + strings.ToUpper(item.ID),
			FirstSeenAt:  seenAt,
			LastSeenAt:   seenAt,
		}
		if strings.EqualFold(strings.TrimSpace(item.TradeStatus), "untradable") {
			market.InstrumentMetadata = &discovery.InstrumentMetadata{Source: "gate", SourceURL: "https://api.gateio.ws/api/v4/spot/currency_pairs", ObservedAt: seenAt, NativeTradingStatus: "UNTRADABLE", SettlementAsset: market.QuoteAsset}
		}
		if discovery.ShouldIgnoreImportedMarket(market) {
			continue
		}
		out = append(out, market)
	}
	for _, item := range perp {
		status := "live"
		if item.InDelisting {
			status = "paused"
		}
		st := sourceBool(item.ST, item.IsST)
		preDelisting := item.InDelisting || sourceBool(item.PreDelisting)
		market := discovery.ImportedMarket{
			SourceID:     BuiltInSourceID,
			PlatformID:   "gate",
			Platform:     "Gate",
			VenueType:    "cex",
			MarketType:   "perp",
			Symbol:       strings.TrimSpace(item.Name),
			BaseAsset:    strings.TrimSpace(item.QuantoBase),
			QuoteAsset:   strings.TrimSpace(item.Settle),
			Category:     "usdt-futures",
			Status:       status,
			ST:           st,
			PreDelisting: preDelisting,
			Flags:        discovery.NormalizeMarketFlags(nil, st, preDelisting),
			ExternalURL:  "https://www.gate.com/futures/" + strings.ToUpper(item.Name),
			FirstSeenAt:  seenAt,
			LastSeenAt:   seenAt,
		}
		// Gate's stock/index/FX classifications are explicit identity metadata.
		// Those contracts often omit quanto_base/settle; recover the native pair
		// only for these typed products. Empty type is not evidence of crypto.
		switch strings.ToLower(strings.TrimSpace(item.ContractType)) {
		case "stocks", "indices", "metals", "commodities", "forex":
			market.Category = strings.ToLower(strings.TrimSpace(item.ContractType))
			market.Tags = []string{"gate-contract-type:" + market.Category}
			if split := strings.LastIndex(market.Symbol, "_"); split > 0 {
				market.BaseAsset = market.Symbol[:split]
				market.QuoteAsset = market.Symbol[split+1:]
			}
			switch market.Category {
			case "stocks":
				market.AssetClassHint = "stock"
			case "metals":
				// IAU/SLV are ETF contracts, not raw gold/silver units.
				if market.BaseAsset == "IAU" || market.BaseAsset == "SLV" {
					market.AssetClassHint = "stock"
				} else {
					market.AssetClassHint = "commodity"
				}
			case "commodities":
				market.AssetClassHint = "commodity"
			}
		}
		if item.InDelisting {
			// The USDT endpoint and exact native pair supply exclusion identity,
			// not evidence that a missing contract_type is a crypto product.
			if split := strings.LastIndex(market.Symbol, "_"); split > 0 && strings.EqualFold(market.Symbol[split+1:], "USDT") {
				if market.BaseAsset == "" {
					market.BaseAsset = market.Symbol[:split]
				}
				if market.QuoteAsset == "" {
					market.QuoteAsset = "USDT"
				}
			}
			market.InstrumentMetadata = &discovery.InstrumentMetadata{Source: "gate", SourceURL: "https://api.gateio.ws/api/v4/futures/usdt/contracts", ObservedAt: seenAt, NativeTradingStatus: "DELISTING", ContractType: item.ContractType, SettlementAsset: "USDT"}
		}
		if discovery.ShouldIgnoreImportedMarket(market) {
			continue
		}
		out = append(out, market)
	}
	return out, nil
}

func fetchHyperliquid(ctx context.Context, client *http.Client) ([]discovery.ImportedMarket, error) {
	type market struct {
		Name       string `json:"name"`
		IsDelisted bool   `json:"isDelisted"`
	}
	type response struct {
		Universe []market `json:"universe"`
	}
	type dexEntry struct {
		Name string `json:"name"`
	}

	var payload response
	if err := fetchJSON(ctx, client, http.MethodPost, "https://api.hyperliquid.xyz/info", map[string]any{"type": "meta"}, &payload); err != nil {
		return nil, err
	}

	seenAt := time.Now().UTC()
	out := make([]discovery.ImportedMarket, 0, len(payload.Universe))
	seen := map[string]bool{}
	for _, item := range payload.Universe {
		symbol := strings.TrimSpace(item.Name)
		if symbol == "" || seen[symbol] {
			continue
		}
		seen[symbol] = true
		out = append(out, discovery.ImportedMarket{
			InstrumentMetadata: &discovery.InstrumentMetadata{Source: "hyperliquid", SourceURL: "https://api.hyperliquid.xyz/info", ObservedAt: seenAt, IsDelisted: item.IsDelisted},
			SourceID:           BuiltInSourceID,
			PlatformID:         "hyperliquid",
			Platform:           "Hyperliquid",
			VenueType:          "dex",
			MarketType:         "perp",
			Symbol:             symbol,
			BaseAsset:          symbol,
			QuoteAsset:         "USDC",
			Chain:              "Hyperliquid L1",
			Status:             hyperliquidMarketStatus(item.IsDelisted),
			ExternalURL:        "https://app.hyperliquid.xyz/trade/" + symbol,
			FirstSeenAt:        seenAt,
			LastSeenAt:         seenAt,
		})
	}

	var dexes []dexEntry
	if err := fetchJSON(ctx, client, http.MethodPost, "https://api.hyperliquid.xyz/info", map[string]any{"type": "perpDexs"}, &dexes); err != nil {
		return nil, err
	}
	for _, dex := range dexes {
		dexName := strings.TrimSpace(dex.Name)
		if dexName == "" {
			continue
		}
		var payload []json.RawMessage
		if err := fetchJSON(ctx, client, http.MethodPost, "https://api.hyperliquid.xyz/info", map[string]any{"type": "metaAndAssetCtxs", "dex": dexName}, &payload); err != nil {
			return nil, err
		}
		if len(payload) == 0 {
			continue
		}

		var meta response
		if err := json.Unmarshal(payload[0], &meta); err != nil {
			continue
		}
		for _, item := range meta.Universe {
			base := strings.TrimSpace(item.Name)
			if base == "" {
				continue
			}
			symbol := dexName + ":" + base
			if strings.Contains(base, ":") {
				symbol = base
			}
			if seen[symbol] {
				continue
			}
			seen[symbol] = true
			out = append(out, discovery.ImportedMarket{
				InstrumentMetadata: &discovery.InstrumentMetadata{Source: "hyperliquid", SourceURL: "https://api.hyperliquid.xyz/info", ObservedAt: seenAt, IsDelisted: item.IsDelisted},
				SourceID:           BuiltInSourceID,
				PlatformID:         "hyperliquid",
				Platform:           "Hyperliquid",
				VenueType:          "dex",
				MarketType:         "perp",
				Symbol:             symbol,
				BaseAsset:          base,
				QuoteAsset:         "USDC",
				Chain:              "Hyperliquid L1",
				Status:             hyperliquidMarketStatus(item.IsDelisted),
				ExternalURL:        "https://app.hyperliquid.xyz/trade/" + symbol,
				FirstSeenAt:        seenAt,
				LastSeenAt:         seenAt,
			})
		}
	}
	enrichXYZPreIPO(ctx, client, out)
	return out, nil
}

func fetchJSON[T any](ctx context.Context, client *http.Client, method, url string, body any, target *T) error {
	return fetchJSONWithHeaders(ctx, client, method, url, body, nil, target)
}

func fetchJSONWithHeaders[T any](ctx context.Context, client *http.Client, method, url string, body any, headers map[string]string, target *T) error {
	var reader io.Reader
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(payload)
	}

	req, err := http.NewRequestWithContext(ctx, method, url, reader)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if req.Header.Get("Accept") == "" {
		req.Header.Set("Accept", "application/json")
	}
	if req.Header.Get("User-Agent") == "" {
		req.Header.Set("User-Agent", "market-kit/0.1")
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		content, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return fmt.Errorf("%s %s failed: %s - %s", method, url, resp.Status, strings.TrimSpace(string(content)))
	}
	return json.NewDecoder(resp.Body).Decode(target)
}

func binanceWeb3Headers() map[string]string {
	return map[string]string{
		"Accept":          "application/json, text/plain, */*",
		"Accept-Language": "en-US,en;q=0.9",
		"Origin":          "https://www.binance.com",
		"Referer":         "https://www.binance.com/en/web3",
		"User-Agent":      "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/121.0.0.0 Safari/537.36",
	}
}

func splitSymbol(symbol string) (string, string) {
	symbol = strings.TrimSpace(symbol)
	for _, quote := range []string{"USDT", "USDC", "USD", "BTC", "ETH"} {
		if strings.HasSuffix(symbol, quote) && len(symbol) > len(quote) {
			return strings.TrimSuffix(symbol, quote), quote
		}
	}
	return symbol, ""
}

func splitDelimitedSymbol(symbol string) (string, string) {
	parts := strings.Split(strings.TrimSpace(symbol), "-")
	if len(parts) >= 2 {
		return parts[0], parts[1]
	}
	return symbol, ""
}

func normalizeBinanceStatus(status string) string {
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case "TRADING":
		return "live"
	case "PRE_TRADING", "PENDING_TRADING":
		return "prelaunch"
	case "BREAK", "HALT":
		return "paused"
	default:
		return "unknown"
	}
}

func normalizeBinanceWeb3Status(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "", "trading", "live", "listed", "online", "enabled", "active":
		return "live"
	case "prelaunch", "pre_launch", "pre trading", "pre_trading", "pending":
		return "prelaunch"
	case "paused", "halt", "halted", "disabled", "offline", "delisted":
		return "paused"
	default:
		return "unknown"
	}
}

func isOndoProviderType(value any) bool {
	switch typed := value.(type) {
	case nil:
		return true
	case float64:
		return typed == 1
	case int:
		return typed == 1
	case string:
		typed = strings.ToLower(strings.TrimSpace(typed))
		return typed == "" || typed == "1" || typed == "ondo" || strings.Contains(typed, "ondo")
	default:
		return false
	}
}

func normalizeBybitStatus(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "trading":
		return "live"
	case "prelaunch", "settling":
		return "prelaunch"
	case "closed", "suspend":
		return "paused"
	default:
		return "unknown"
	}
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func normalizeSimpleLiveState(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "live", "online", "listed", "normal":
		return "live"
	case "prelaunch", "pre_market":
		return "prelaunch"
	case "offline", "suspend", "paused":
		return "paused"
	default:
		return "unknown"
	}
}

func normalizeBitgetInstrumentStatus(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "online":
		return "live"
	case "listed":
		return "prelaunch"
	case "offline", "restrictedapi":
		return "paused"
	case "limit_open", "limit_close":
		return "paused"
	default:
		return "unknown"
	}
}

func normalizeGateTradeStatus(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "tradable", "buyable", "sellable":
		return "live"
	case "untradable":
		return "paused"
	default:
		return "unknown"
	}
}

func binanceDescriptionMetadata(underlyingType, base string, observed time.Time) *discovery.InstrumentMetadata {
	region := map[string]string{"CN_EQUITY": "CN", "HK_EQUITY": "HK", "KR_EQUITY": "KR", "US_EQUITY": "US"}[strings.ToUpper(strings.TrimSpace(underlyingType))]
	if region == "" {
		return nil
	}
	ticker := ""
	// Native numeric venue symbols carry an explicit market prefix. Named
	// tickers rely on an already reviewed underlying ID instead.
	if discovery.SecurityDescriptionKey(region, base) != "" {
		ticker = base
	}
	return &discovery.InstrumentMetadata{MarketRegion: region, UnderlyingTicker: ticker, Source: "binance", SourceURL: "https://fapi.binance.com/fapi/v1/exchangeInfo", ObservedAt: observed}
}

func hyperliquidMarketStatus(isDelisted bool) string {
	if isDelisted {
		return "delisted"
	}
	return "live"
}
