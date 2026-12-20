package bootstrap

import (
	"context"
	"github.com/solobat/market-kit/curation"
	"github.com/solobat/market-kit/identity"
	"net/http"
	"testing"
)

func TestOKXNativeInverseCollateralAndPreopen(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Query().Get("instType") == "SPOT" {
			return jsonResponse(`{"code":"0","data":[{"instId":"USDT-BRL1","baseCcy":"USDT","quoteCcy":"BRL1","state":"preopen"}]}`), nil
		}
		return jsonResponse(`{"code":"0","data":[{"instId":"BTC-USD-SWAP","ctType":"inverse","instCategory":"1","settleCcy":"BTC","ctVal":"100","ctValCcy":"USD","ctMult":"1","state":"live"},{"instId":"BTC-USDT-SWAP","ctType":"linear","instCategory":"1","settleCcy":"USDT","state":"live"}]}`), nil
	})}
	rows, err := fetchOKX(context.Background(), client)
	if err != nil {
		t.Fatal(err)
	}
	res := identity.NewResolver(curation.BuildGeneratedRegistry(rows))
	inv := res.Resolve(identity.ResolveRequest{Exchange: "okx", Symbol: "BTC-USD-SWAP", MarketTypeHint: "perpetual"}).Market
	lin := res.Resolve(identity.ResolveRequest{Exchange: "okx", Symbol: "BTC-USDT-SWAP", MarketTypeHint: "perpetual"}).Market
	pre := res.Resolve(identity.ResolveRequest{Exchange: "okx", Symbol: "USDT-BRL1", MarketTypeHint: "spot"}).Market
	if inv == nil || inv.SettlementAsset != "BTC" || inv.ContractType != "inverse_swap" || inv.ComparisonStatus != identity.ComparisonAmbiguous || inv.UnitMultiplier != 0 {
		t.Fatalf("inverse: %+v", inv)
	}
	if lin == nil || lin.SettlementAsset != "USDT" || lin.UnderlyingID == inv.UnderlyingID {
		t.Fatalf("linear: %+v", lin)
	}
	if pre == nil || pre.ComparisonStatus != identity.ComparisonProhibited || pre.ContractType != "preopen_spot" || pre.QuoteAsset != "BRL1" {
		t.Fatalf("preopen: %+v", pre)
	}
}
