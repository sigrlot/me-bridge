package price

import (
	"context"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/st-chain/me-bridge/common"
)

func TestBinanceExchange_GetPrice(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v3/ticker/price":
			if r.URL.Query().Get("symbol") != "TRXUSDT" {
				t.Fatalf("unexpected symbol: %s", r.URL.Query().Get("symbol"))
			}
			_, _ = w.Write([]byte(`{"symbol":"TRXUSDT","price":"100.00"}`))
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	e := NewBinanceExchange(1)
	e.baseURL = srv.URL
	e.client = srv.Client()

	ctx := context.Background()
	price, err := e.GetPrice(ctx, common.TokenTRON)
	if err != nil {
		t.Fatalf("BinanceExchange GetPrice failed: %v", err)
	}

	if price.Price.Cmp(mustParseFloat(t, "100")) != 0 {
		t.Fatalf("expected price 100, got %s", price.Price.String())
	}

	if price.Exchange != e.name {
		t.Fatalf("expected exchange name %s, got %s", e.name, price.Exchange)
	}
}

func TestBinanceExchange_IsHealthy(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v3/ping" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	e := NewBinanceExchange(1)
	e.baseURL = srv.URL
	e.client = srv.Client()

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if !e.IsHealthy(ctx) {
		t.Fatal("BinanceExchange IsHealthy returned false")
	}
}

func TestOKXExchange_GetPrice(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v5/market/ticker":
			resp := map[string]any{
				"code": "0",
				"data": []map[string]string{{"last": "12.34"}},
			}
			_ = json.NewEncoder(w).Encode(resp)
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	e := NewOKXExchange(1)
	e.baseURL = srv.URL
	e.client = srv.Client()

	ctx := context.Background()
	price, err := e.GetPrice(ctx, common.TokenTRON)
	if err != nil {
		t.Fatalf("OKXExchange GetPrice failed: %v", err)
	}

	if price.Price.Cmp(mustParseFloat(t, "12.34")) != 0 {
		t.Fatalf("expected price 12.34, got %s", price.Price.String())
	}
}

func TestOKXExchange_IsHealthy(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v5/public/time" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	e := NewOKXExchange(1)
	e.baseURL = srv.URL
	e.client = srv.Client()

	ctx := context.Background()
	if !e.IsHealthy(ctx) {
		t.Fatal("OKXExchange IsHealthy returned false")
	}
}

func TestHuobiExchange_GetPrice(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/market/detail/merged":
			_, _ = w.Write([]byte(`{"status":"ok","tick":{"close":88.8}}`))
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	e := NewHuobiExchange(1)
	e.baseURL = srv.URL
	e.client = srv.Client()

	ctx := context.Background()
	price, err := e.GetPrice(ctx, common.TokenTRON)
	if err != nil {
		t.Fatalf("HuobiExchange GetPrice failed: %v", err)
	}

	if price.Price.Cmp(big.NewFloat(88.8)) != 0 {
		t.Fatalf("expected price 88.8, got %s", price.Price.String())
	}
}

func TestHuobiExchange_IsHealthy(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/common/timestamp" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	e := NewHuobiExchange(1)
	e.baseURL = srv.URL
	e.client = srv.Client()

	ctx := context.Background()
	if !e.IsHealthy(ctx) {
		t.Fatal("HuobiExchange IsHealthy returned false")
	}
}

func TestUniswapExchange_GetPrice(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("unexpected method: %s", r.Method)
		}
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), "0x1234") {
			t.Fatalf("expected body to contain token address, got %s", string(body))
		}
		_, _ = w.Write([]byte(`{"data":{"pools":[{"token0Price":"1.23","token1Price":"0.81"}]}}`))
	}))
	defer srv.Close()

	e := NewUniswapExchange(1)
	e.baseURL = srv.URL
	e.client = srv.Client()
	e.coinPairs[common.TokenTRON] = "0x1234"

	ctx := context.Background()
	price, err := e.GetPrice(ctx, common.TokenTRON)
	if err != nil {
		t.Fatalf("UniswapExchange GetPrice failed: %v", err)
	}

	if price.Price.Cmp(mustParseFloat(t, "1.23")) != 0 {
		t.Fatalf("expected price 1.23, got %s", price.Price.String())
	}
}

func TestUniswapExchange_IsHealthy(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("unexpected method: %s", r.Method)
		}
		_, _ = w.Write([]byte(`{"data":{"_meta":{"block":{"number":123}}}}`))
	}))
	defer srv.Close()

	e := NewUniswapExchange(1)
	e.baseURL = srv.URL
	e.client = srv.Client()

	ctx := context.Background()
	if !e.IsHealthy(ctx) {
		t.Fatal("UniswapExchange IsHealthy returned false")
	}
}

func mustParseFloat(t *testing.T, value string) *big.Float {
	t.Helper()
	f, ok := new(big.Float).SetString(value)
	if !ok {
		t.Fatalf("invalid float literal: %s", value)
	}
	return f
}
