package marketsource

import (
	"testing"
)

func TestNormalizeSymbol(t *testing.T) {
	tests := []struct {
		symbol string
		market string
		want   string
	}{
		// CN A-shares
		{"600519", "CN", "600519.SH"},
		{"000001", "CN", "000001.SZ"},
		{"sh600519", "CN", "600519.SH"},
		{"SH600519", "CN", "600519.SH"},
		{"sz000001", "CN", "000001.SZ"},
		{"SZ000001", "CN", "000001.SZ"},
		{"300750", "CN", "300750.SZ"},
		{"510300", "CN", "510300.SH"},
		{"600519.SH", "CN", "600519.SH"}, // already normalized
		{"600519.SS", "CN", "600519.SH"},
		{"830799.BJ", "CN", "830799.BJ"},
		{"bj830799", "CN", "830799.BJ"},
		{"920001", "CN", "920001.BJ"},
		{"430047", "CN", "430047.BJ"},

		// HK
		{"00700", "HK", "0700.HK"},
		{"2800", "HK", "2800.HK"},
		{"HK00700", "HK", "0700.HK"},
		{"00700.HK", "HK", "0700.HK"},
		{"80700", "HK", "80700.HK"},
		{"080700", "HK", "80700.HK"},

		// US
		{"AAPL", "US", "AAPL.US"},
		{"aapl", "US", "AAPL.US"},
		{"AAPL.US", "US", "AAPL.US"},
		{"SHOP", "US", "SHOP.US"},
		{"SZK", "US", "SZK.US"},
		{"HKD", "US", "HKD.US"},
		{"SHO", "US", "SHO.US"},

		// Crypto
		{"BTC", "CRYPTO", "BTC.CC"},
		{"btc", "CRYPTO", "BTC.CC"},
		{"BTC.CC", "CRYPTO", "BTC.CC"},
		{"BTC.USD", "CRYPTO", "BTC.CC"},
		{"BTC.USDT", "CRYPTO", "BTC.CC"},
		{"BTC-USD", "CRYPTO", "BTC.CC"},

		// Fund
		{"001811", "FUND", "001811.CNOF"},
		{"110011", "FUND", "110011.CNOF"},
		{"001811.CNOF", "FUND", "001811.CNOF"},

		// Commodity CN
		{"au9999", "COMMODITY_CN", "AU9999.CN"},
		{"AU9999", "COMMODITY_CN", "AU9999.CN"},
		{"au9999.CN", "COMMODITY_CN", "AU9999.CN"},

		// Commodity INTL
		{"GC", "COMMODITY_INTL", "GC.INTL"},
		{"gc", "COMMODITY_INTL", "GC.INTL"},
		{"GC.INTL", "COMMODITY_INTL", "GC.INTL"},
		{"GC=F", "COMMODITY_INTL", "GC.INTL"},
		{"SI=F", "COMMODITY_INTL", "SI.INTL"},
		{"GC=F.INTL", "COMMODITY_INTL", "GC.INTL"},
	}

	for _, tt := range tests {
		t.Run(tt.symbol+"_"+tt.market, func(t *testing.T) {
			got := NormalizeSymbol(tt.symbol, tt.market)
			if got != tt.want {
				t.Errorf("NormalizeSymbol(%q, %q) = %q, want %q", tt.symbol, tt.market, got, tt.want)
			}
		})
	}
}

func TestNormalizeForSource(t *testing.T) {
	tests := []struct {
		symbol string
		market string
		source string
		want   string
	}{
		// Yahoo
		{"600519.SH", "CN", "yahoo", "600519.SS"},
		{"000001.SZ", "CN", "yahoo", "000001.SZ"},
		{"00700.HK", "HK", "yahoo", "00700.HK"},
		{"AAPL.US", "US", "yahoo", "AAPL"},
		{"BTC.CC", "CRYPTO", "yahoo", "BTC-USD"},
		{"GC.INTL", "COMMODITY_INTL", "yahoo", "GC=F"},
		{"GC=F.INTL", "COMMODITY_INTL", "yahoo", "GC=F"},
		{"001811.CNOF", "FUND", "yahoo", "001811.SZ"},

		// Tencent
		{"600519.SH", "CN", "tencent", "sh600519"},
		{"000001.SZ", "CN", "tencent", "sz000001"},
		{"830799.BJ", "CN", "tencent", "bj830799"},
		{"0700.HK", "HK", "tencent", "hk00700"},
		{"2800.HK", "HK", "tencent", "hk02800"},

		// Sina
		{"600519.SH", "CN", "sina", "sh600519"},
		{"000001.SZ", "CN", "sina", "sz000001"},
		{"830799.BJ", "CN", "sina", "bj830799"},
		{"0700.HK", "HK", "sina", "hk00700"},
		{"AAPL.US", "US", "sina", "gb_aapl"},

		// Eastmoney
		{"600519.SH", "CN", "eastmoney", "1.600519"},
		{"000001.SZ", "CN", "eastmoney", "0.000001"},
		{"830799.BJ", "CN", "eastmoney", "0.830799"},
		{"au9999.CN", "COMMODITY_CN", "eastmoney", "au9999"},
		{"001811.CNOF", "FUND", "eastmoney", "001811"},
		{"AAPL.US", "US", "eastmoney", "105.AAPL"},
		{"0700.HK", "HK", "eastmoney", "116.00700"},

		// Tencent
		{"001811.CNOF", "FUND", "tencent", "jj001811"},

		// CoinGecko
		{"BTC.CC", "CRYPTO", "coingecko", "bitcoin"},
		{"ETH.CC", "CRYPTO", "coingecko", "ethereum"},
		{"BNB.CC", "CRYPTO", "coingecko", "binancecoin"},
		{"SOL.CC", "CRYPTO", "coingecko", "solana"},
	}

	for _, tt := range tests {
		t.Run(tt.symbol+"_"+tt.source, func(t *testing.T) {
			got := NormalizeForSource(tt.symbol, tt.market, tt.source)
			if got != tt.want {
				t.Errorf("NormalizeForSource(%q, %q, %q) = %q, want %q", tt.symbol, tt.market, tt.source, got, tt.want)
			}
		})
	}
}

func TestExtractBaseSymbol(t *testing.T) {
	tests := []struct {
		symbol string
		want   string
	}{
		{"600519.SH", "600519"},
		{"AAPL.US", "AAPL"},
		{"BTC.CC", "BTC"},
		{"AAPL", "AAPL"},
	}

	for _, tt := range tests {
		t.Run(tt.symbol, func(t *testing.T) {
			got := ExtractBaseSymbol(tt.symbol)
			if got != tt.want {
				t.Errorf("ExtractBaseSymbol(%q) = %q, want %q", tt.symbol, got, tt.want)
			}
		})
	}
}

func TestIsRawSymbolName(t *testing.T) {
	tests := []struct {
		name   string
		symbol string
		want   bool
	}{
		{"", "QQQM.US", true},
		{"   ", "QQQM.US", true},
		{"QQQM.US", "QQQM.US", true},
		{"qqqm.us", "QQQM.US", true},
		{"QQQM", "QQQM.US", true},
		{"qqqm", "QQQM.US", true},
		{"00700", "0700.HK", true},
		{"0700", "0700.HK", true},
		{"00700.HK", "0700.HK", true},
		{"Invesco NASDAQ 100 ETF", "QQQM.US", false},
		{"纳指100ETF-Invesco", "QQQM.US", false},
		{"腾讯控股", "0700.HK", false},
		{"Cash Wallet", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name+"|"+tt.symbol, func(t *testing.T) {
			if got := IsRawSymbolName(tt.name, tt.symbol); got != tt.want {
				t.Errorf("IsRawSymbolName(%q, %q) = %v, want %v", tt.name, tt.symbol, got, tt.want)
			}
		})
	}
}
