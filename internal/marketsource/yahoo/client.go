package yahoo

import (
	"fmt"
	"log/slog"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"resty.dev/v3"

	"portfolio-management/internal/marketsource"
)

var httpClient *resty.Client

func Init() {
	httpClient = resty.New().
		SetHeader("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36").
		SetHeader("Accept", "application/json").
		SetTimeout(10 * time.Second).
		SetRetryCount(3).
		SetRetryWaitTime(1 * time.Second).
		SetRetryMaxWaitTime(5 * time.Second)
}

type Client struct{}

func (c *Client) Name() string { return "雅虎财经" }

func (c *Client) SupportedMarkets() []string {
	return []string{"US", "HK", "COMMODITY_INTL", "CRYPTO", "CN", "EXCHANGE"}
}

func (c *Client) FetchQuote(symbol, market string) (*marketsource.Quote, error) {
	return fetchQuote(symbol, market)
}

func (c *Client) FetchExchangeRate(pair string) (decimal.Decimal, error) {
	return fetchExchangeRate(pair)
}

func (c *Client) FetchHistory(symbol, market string, start, end time.Time) ([]marketsource.HistoricalPoint, error) {
	return fetchHistory(symbol, market, start, end)
}

type yahooChartResponse struct {
	Chart struct {
		Result []struct {
			Meta struct {
				Symbol             string  `json:"symbol"`
				Currency           string  `json:"currency"`
				RegularMarketPrice float64 `json:"regularMarketPrice"`
				ShortName          string  `json:"shortName"`
				LongName           string  `json:"longName"`
			} `json:"meta"`
		} `json:"result"`
	} `json:"chart"`
}

type yahooHistoryResponse struct {
	Chart struct {
		Result []struct {
			Timestamp  []int64 `json:"timestamp"`
			Indicators struct {
				Quote []struct {
					Close []*float64 `json:"close"`
				} `json:"quote"`
				AdjClose []struct {
					AdjClose []*float64 `json:"adjclose"`
				} `json:"adjclose"`
			} `json:"indicators"`
		} `json:"result"`
	} `json:"chart"`
}

func resolveHistorySymbol(symbol, market string) string {
	trimmed := strings.TrimSpace(symbol)
	if before, ok := strings.CutSuffix(strings.ToUpper(trimmed), ".SH"); ok {
		return before + ".SS"
	}
	if strings.HasPrefix(trimmed, "^") {
		return trimmed
	}
	return marketsource.NormalizeForSource(trimmed, market, "yahoo")
}

func parseHistoryResponse(resp *yahooHistoryResponse) ([]marketsource.HistoricalPoint, error) {
	if resp == nil || len(resp.Chart.Result) == 0 {
		return nil, fmt.Errorf("yahoo history returned empty result")
	}
	res := resp.Chart.Result[0]
	n := len(res.Timestamp)
	if n == 0 {
		return nil, fmt.Errorf("yahoo history returned no timestamps")
	}

	var closes []*float64
	if len(res.Indicators.AdjClose) > 0 && len(res.Indicators.AdjClose[0].AdjClose) == n {
		closes = res.Indicators.AdjClose[0].AdjClose
	} else if len(res.Indicators.Quote) > 0 && len(res.Indicators.Quote[0].Close) == n {
		closes = res.Indicators.Quote[0].Close
	}
	if len(closes) == 0 {
		return nil, fmt.Errorf("yahoo history returned no close prices")
	}

	byDate := make(map[string]decimal.Decimal, n)
	for i := range n {
		c := closes[i]
		if c == nil || math.IsNaN(*c) || math.IsInf(*c, 0) || *c <= 0 {
			continue
		}
		date := time.Unix(res.Timestamp[i], 0).UTC().Format("2006-01-02")
		byDate[date] = decimal.NewFromFloat(*c)
	}
	if len(byDate) == 0 {
		return nil, fmt.Errorf("yahoo history contained no valid positive close prices")
	}

	points := make([]marketsource.HistoricalPoint, 0, len(byDate))
	for date, closeVal := range byDate {
		points = append(points, marketsource.HistoricalPoint{Date: date, Close: closeVal})
	}
	slices.SortFunc(points, func(a, b marketsource.HistoricalPoint) int {
		return strings.Compare(a.Date, b.Date)
	})
	return points, nil
}

func fetchHistory(symbol, market string, start, end time.Time) ([]marketsource.HistoricalPoint, error) {
	if httpClient == nil {
		return nil, fmt.Errorf("yahoo client not initialized, call yahoo.Init() first")
	}
	querySymbol := resolveHistorySymbol(symbol, market)
	var result yahooHistoryResponse
	resp, err := httpClient.R().
		SetQueryParam("period1", strconv.FormatInt(start.UTC().Unix(), 10)).
		SetQueryParam("period2", strconv.FormatInt(end.UTC().Add(24*time.Hour).Unix(), 10)).
		SetQueryParam("interval", "1d").
		SetResult(&result).
		Get(fmt.Sprintf("https://query1.finance.yahoo.com/v8/finance/chart/%s", url.PathEscape(querySymbol)))
	if resp != nil {
		defer marketsource.CloseBody(resp.Body)
	}
	if err != nil {
		return nil, fmt.Errorf("yahoo history request failed: %w", err)
	}
	if resp.IsStatusFailure() {
		return nil, fmt.Errorf("yahoo history returned status %d", resp.StatusCode())
	}
	return parseHistoryResponse(&result)
}

func fetchQuote(symbol, market string) (*marketsource.Quote, error) {
	if httpClient == nil {
		return nil, fmt.Errorf("yahoo client not initialized, call yahoo.Init() first")
	}
	querySymbol := marketsource.NormalizeForSource(symbol, market, "yahoo")

	var result yahooChartResponse
	resp, err := httpClient.R().
		SetQueryParam("range", "1d").
		SetQueryParam("interval", "1d").
		SetResult(&result).
		Get(fmt.Sprintf("https://query1.finance.yahoo.com/v8/finance/chart/%s", url.PathEscape(querySymbol)))
	if resp != nil {
		defer marketsource.CloseBody(resp.Body)
	}
	if err != nil {
		return nil, fmt.Errorf("yahoo finance request failed: %w", err)
	}
	if resp.IsStatusFailure() {
		return nil, fmt.Errorf("yahoo finance returned status %d", resp.StatusCode())
	}

	if len(result.Chart.Result) == 0 {
		return nil, fmt.Errorf("no result for symbol %s", symbol)
	}

	meta := result.Chart.Result[0].Meta
	price := decimal.NewFromFloat(meta.RegularMarketPrice)
	if !price.IsPositive() {
		return nil, fmt.Errorf("invalid non-positive price for symbol %s", symbol)
	}

	name := meta.ShortName
	if name == "" {
		name = meta.LongName
	}
	if name == "" {
		name = meta.Symbol
	}

	slog.Info("price fetched from API", "symbol", symbol, "querySymbol", querySymbol)
	return &marketsource.Quote{
		Symbol:           symbol,
		Name:             name,
		Price:            price,
		OriginalPrice:    price,
		Currency:         meta.Currency,
		OriginalCurrency: meta.Currency,
	}, nil
}

func fetchExchangeRate(pair string) (decimal.Decimal, error) {
	if httpClient == nil {
		return decimal.Zero, fmt.Errorf("yahoo client not initialized, call yahoo.Init() first")
	}
	fxSymbol := pair + "=X"
	var result yahooChartResponse
	resp, err := httpClient.R().
		SetQueryParam("range", "1d").
		SetQueryParam("interval", "1d").
		SetResult(&result).
		Get(fmt.Sprintf("https://query1.finance.yahoo.com/v8/finance/chart/%s", url.PathEscape(fxSymbol)))
	if resp != nil {
		defer marketsource.CloseBody(resp.Body)
	}
	if err != nil {
		return decimal.Zero, fmt.Errorf("exchange rate request failed: %w", err)
	}
	if resp.IsStatusFailure() {
		return decimal.Zero, fmt.Errorf("exchange rate returned status %d", resp.StatusCode())
	}

	if len(result.Chart.Result) == 0 {
		return decimal.Zero, fmt.Errorf("no exchange rate for %s", pair)
	}

	rate := decimal.NewFromFloat(result.Chart.Result[0].Meta.RegularMarketPrice)
	if !rate.IsPositive() {
		return decimal.Zero, fmt.Errorf("invalid non-positive exchange rate for %s", pair)
	}

	slog.Info("exchange rate fetched from API", "pair", pair)
	return rate, nil
}
