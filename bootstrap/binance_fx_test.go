package bootstrap

import "testing"

func TestBinanceFXClassificationBeforeGenericTradfi(t *testing.T) {
	cls, category, _ := binanceFuturesClassification("TRADIFI_PERPETUAL", "FX", []string{"TradFi"})
	if cls != "unknown" || category != "fx" {
		t.Fatal(cls, category)
	}
	cls, category, _ = binanceFuturesClassification("TRADIFI_PERPETUAL", "EQUITY", nil)
	if cls != "equity" || category != "equity" {
		t.Fatal(cls, category)
	}
}
