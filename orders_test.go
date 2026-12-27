package walmart

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/eshaffer321/walmart-client-go/v2/internal/cookies"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	rateLimitedMsg  = "rate limited"
	accessDeniedMsg = "access denied"
	forbidden403    = "forbidden 403"
	teapot418       = "teapot 418"
	rateLimited429  = "rate limited 429"
)

// newMockClient builds a client whose HTTP traffic is redirected to serverURL
// and whose cookies are stored under a temp dir so tests stay hermetic.
func newMockClient(t *testing.T, serverURL string) *WalmartClient {
	t.Helper()
	client, err := NewWalmartClient(ClientConfig{
		RateLimit:  time.Millisecond,
		AutoSave:   false,
		CookieFile: filepath.Join(t.TempDir(), "cookies.json"),
	})
	require.NoError(t, err)
	client.httpClient = &http.Client{Transport: &testTransport{serverURL: serverURL}}
	return client
}

const inStoreOrderJSON = `{
	"data": {
		"order": {
			"id": "200013509224581",
			"displayId": "D-12345",
			"orderDate": "2025-01-02T10:00:00.000-0700",
			"groups_2101": [{
				"itemCount": 2,
				"fulfillmentType": "IN_STORE",
				"items": [
					{"id": "i1", "quantity": 1, "productInfo": {"name": "Milk", "usItemId": "u1"}, "priceInfo": {"linePrice": {"displayValue": "$3.00", "value": 3.0}}},
					{"id": "i2", "quantity": 1, "productInfo": {"name": "Bread", "usItemId": "u2"}, "priceInfo": {"linePrice": {"displayValue": "$2.50", "value": 2.5}}}
				]
			}],
			"priceDetails": {"grandTotal": {"displayValue": "$10.00", "value": 10.0}}
		}
	}
}`

func TestGetOrderSuccess(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "GET", r.Method)
		assert.Contains(t, r.URL.Path, "/orchestra/orders/graphql/getOrder/")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(inStoreOrderJSON))
	}))
	defer server.Close()

	client := newMockClient(t, server.URL)
	order, err := client.GetOrder(context.Background(), "200013509224581", true)

	require.NoError(t, err)
	require.NotNil(t, order)
	assert.Equal(t, "200013509224581", order.ID)
	assert.Equal(t, "D-12345", order.DisplayID)
	assert.Equal(t, 2, order.GetItemCount())
	require.NotNil(t, order.PriceDetails.GrandTotal)
	assert.Equal(t, 10.0, order.PriceDetails.GrandTotal.Value)
}

func TestOrder_GetRefundedItems_DeduplicatesCategoryAndSubgroupViews(t *testing.T) {
	const response = `{
  "data": {"order": {"id": "refund-1", "groups_2101": [{
    "categories": [{"items": [{"id": "i1", "returnId": "return-1", "quantity": 1, "productInfo": {"name": "Refunded creamer", "usItemId": "sku-1"}, "priceInfo": {"linePrice": {"value": 5.26}}}]}],
    "subGroups": [{"categories": [{"items": [{"id": "i1", "returnId": "return-1", "quantity": 1, "productInfo": {"name": "Refunded creamer", "usItemId": "sku-1"}, "priceInfo": {"linePrice": {"value": 5.26}}}]}]}]
  }]}}
}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, err := w.Write([]byte(response))
		require.NoError(t, err)
	}))
	defer server.Close()

	order, err := newMockClient(t, server.URL).GetOrder(context.Background(), "refund-1", false)
	require.NoError(t, err)
	items := order.GetRefundedItems()
	require.Len(t, items, 1)
	assert.Equal(t, "return-1", items[0].ReturnID)
	assert.Equal(t, "Refunded creamer", items[0].ProductInfo.Name)
}

func TestGetOrderDeliveryCalculatesTotalWithTip(t *testing.T) {
	const deliveryJSON = `{
		"data": {
			"order": {
				"id": "delivery-1",
				"groups_2101": [{"itemCount": 1, "fulfillmentType": "SC_DELIVERY", "items": []}],
				"priceDetails": {
					"grandTotal": {"displayValue": "$20.00", "value": 20.0},
					"driverTip": {"displayValue": "$5.00", "value": 5.0}
				}
			}
		}
	}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(deliveryJSON))
	}))
	defer server.Close()

	client := newMockClient(t, server.URL)
	order, err := client.GetOrder(context.Background(), "delivery-1", false)

	require.NoError(t, err)
	require.NotNil(t, order.PriceDetails.TotalWithTip)
	assert.Equal(t, 25.0, order.PriceDetails.TotalWithTip.Value)
}

type errorBodyTransport struct {
	statusCode int
	calls      int
}

func (t *errorBodyTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	t.calls++
	return &http.Response{
		StatusCode: t.statusCode,
		Header:     make(http.Header),
		Body:       io.NopCloser(errReader{}),
		Request:    req,
	}, nil
}

type errReader struct{}

func (errReader) Read([]byte) (int, error) {
	return 0, io.ErrUnexpectedEOF
}

func TestTruncatedStatusBodyPreservesSentinels(t *testing.T) {
	tests := []struct {
		name       string
		statusCode int
		wantErr    error
	}{
		{forbidden403, http.StatusForbidden, ErrAccessDenied},
		{teapot418, http.StatusTeapot, ErrAccessDenied},
		{rateLimited429, http.StatusTooManyRequests, ErrRateLimited},
		{"bot challenge 456", 456, ErrBotChallenge},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := newMockClient(t, "https://example.invalid")
			rt := &errorBodyTransport{statusCode: tt.statusCode}
			client.httpClient = &http.Client{Transport: rt}

			_, err := client.GetOrderAutoDetect(context.Background(), "x")
			require.Error(t, err)
			assert.ErrorIs(t, err, tt.wantErr)
			assert.Contains(t, err.Error(), fmt.Sprintf("HTTP %d", tt.statusCode))
			assert.Equal(t, 1, rt.calls)

			rt.calls = 0
			_, err = client.GetPurchaseHistory(context.Background(), PurchaseHistoryRequest{})
			require.Error(t, err)
			assert.ErrorIs(t, err, tt.wantErr)
			assert.Contains(t, err.Error(), fmt.Sprintf("HTTP %d", tt.statusCode))
			assert.Equal(t, 1, rt.calls)
		})
	}

	t.Run("server error 500 with unreadable body", func(t *testing.T) {
		client := newMockClient(t, "https://example.invalid")
		client.httpClient = &http.Client{Transport: &errorBodyTransport{statusCode: http.StatusInternalServerError}}

		_, err := client.GetOrder(context.Background(), "x", true)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "HTTP 500")
		assert.ErrorIs(t, err, io.ErrUnexpectedEOF)

		_, err = client.GetPurchaseHistory(context.Background(), PurchaseHistoryRequest{})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "HTTP 500")
		assert.ErrorIs(t, err, io.ErrUnexpectedEOF)
	})
}

func TestGetOrderStatusErrors(t *testing.T) {
	tests := []struct {
		name       string
		statusCode int
		wantErrMsg string
		wantErr    error
	}{
		{rateLimitedMsg, http.StatusTooManyRequests, rateLimitedMsg, ErrRateLimited},
		{"forbidden", http.StatusForbidden, accessDeniedMsg, ErrAccessDenied},
		{"teapot", http.StatusTeapot, accessDeniedMsg, ErrAccessDenied},
		{"server error", http.StatusInternalServerError, "HTTP 500", nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.statusCode)
				_, _ = w.Write([]byte(`{"error": "nope"}`))
			}))
			defer server.Close()

			client := newMockClient(t, server.URL)
			order, err := client.GetOrder(context.Background(), "x", true)

			require.Error(t, err)
			assert.Nil(t, order)
			assert.Contains(t, err.Error(), tt.wantErrMsg)
			assert.Contains(t, err.Error(), fmt.Sprintf("HTTP %d", tt.statusCode))
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
			} else {
				assert.NotErrorIs(t, err, ErrAccessDenied)
				assert.NotErrorIs(t, err, ErrRateLimited)
				assert.NotErrorIs(t, err, ErrBotChallenge)
			}
		})
	}
}

func TestGetOrderHTTP456IsBotChallenge(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(456)
		_, _ = w.Write([]byte("opaque-reference-id"))
	}))
	defer server.Close()

	client := newMockClient(t, server.URL)
	_, err := client.GetOrder(context.Background(), "x", true)

	require.Error(t, err)
	assert.ErrorIs(t, err, ErrBotChallenge)
	assert.Contains(t, err.Error(), "HTTP 456")
}

func TestGetOrderAutoDetectDoesNotRetryBotChallenge(t *testing.T) {
	requestCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requestCount++
		w.WriteHeader(456)
		_, _ = w.Write([]byte("opaque-reference-id"))
	}))
	defer server.Close()

	client := newMockClient(t, server.URL)
	_, err := client.GetOrderAutoDetect(context.Background(), "x")

	require.Error(t, err)
	assert.ErrorIs(t, err, ErrBotChallenge)
	assert.Equal(t, 1, requestCount)
}

func TestGetOrderWithGroupUsesCapturedBrowserProfile(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Contains(t, r.URL.Path, "/getOrder/0d0e73dcfbe4c7a4cb6c8ce929e5b9a8b3e731e4bac81969eed76dbdab28b0d2")

		var variables map[string]any
		require.NoError(t, json.Unmarshal([]byte(r.URL.Query().Get("variables")), &variables))
		assert.Equal(t, "group-123", variables["clickThroughGroupId"])
		assert.Equal(t, []any{"csc", "csat-northstar-v1"}, variables["enabledFeatures"])
		assert.NotContains(t, variables, "includeTipDetails")
		assert.NotContains(t, variables, "includeFeesDetails")

		assert.Equal(t, testCapturedUserAgent, r.Header.Get("User-Agent"))
		assert.Equal(t, `"Chromium";v="149"`, r.Header.Get("sec-ch-ua"))
		assert.Equal(t, testCapturedPlatform, r.Header.Get(headerPlatformVersion))
		assert.Equal(t, "tenant", r.Header.Get("tenant-id"))
		assert.Equal(t, "ccm-id", r.Header.Get("x-o-ccm"))
		assert.Equal(t, r.Header.Get("Referer"), r.Header.Get("wm_page_url"))
		assert.Contains(t, r.Header.Get("Referer"), "/orders/order-123?groupId=group-123")
		assert.Empty(t, r.Header.Get("dnt"))

		assert.Equal(t, r.Header.Get("x-o-correlation-id"), r.Header.Get("wm_qos.correlation_id"))
		assert.NotContains(t, r.Header.Get("x-o-correlation-id"), "walmart-go")
		assert.Len(t, r.Header.Get("wm-client-traceid"), 32)
		assert.True(t, strings.HasPrefix(r.Header.Get("traceparent"), "00-"))

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(inStoreOrderJSON))
	}))
	defer server.Close()

	client := newMockClient(t, server.URL)
	client.cookieStore.Replace(map[string]*cookies.Cookie{
		cookieNameCID: {Value: testSource},
	}, cookies.RequestProfile{
		GetOrderHash: "0d0e73dcfbe4c7a4cb6c8ce929e5b9a8b3e731e4bac81969eed76dbdab28b0d2",
		Headers: map[string]string{
			headerUserAgent:       testCapturedUserAgent,
			"sec-ch-ua":           `"Chromium";v="149"`,
			headerPlatformVersion: testCapturedPlatform,
			"tenant-id":           "tenant",
			"x-o-ccm":             "ccm-id",
		},
	})

	order, err := client.GetOrderWithGroup(context.Background(), "order-123", "group-123", true)
	require.NoError(t, err)
	require.NotNil(t, order)
	assert.Equal(t, "200013509224581", order.ID)
}

func TestBuildOrderPageURL(t *testing.T) {
	pageURL := buildOrderPageURL("order/with spaces", "group&value")
	parsed, err := url.Parse(pageURL)
	require.NoError(t, err)
	assert.Equal(t, "/orders/order%2Fwith%20spaces", parsed.EscapedPath())
	assert.Equal(t, "group&value", parsed.Query().Get("groupId"))
}

func TestGetOrderMalformedJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{not valid json`))
	}))
	defer server.Close()

	client := newMockClient(t, server.URL)
	_, err := client.GetOrder(context.Background(), "x", true)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to parse response")
}

func TestGetOrderNoOrderData(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data": {"order": null}}`))
	}))
	defer server.Close()

	client := newMockClient(t, server.URL)
	_, err := client.GetOrder(context.Background(), "x", true)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "no order data in response")
}

func TestGetOrderAutoDetectSucceedsOnFirstTry(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(inStoreOrderJSON))
	}))
	defer server.Close()

	client := newMockClient(t, server.URL)
	order, err := client.GetOrderAutoDetect(context.Background(), "200013509224581")

	require.NoError(t, err)
	assert.Equal(t, "200013509224581", order.ID)
}

func TestGetOrderAutoDetectDoesNotRetryAuthOrRateLimit(t *testing.T) {
	tests := []struct {
		name       string
		statusCode int
		wantErr    error
	}{
		{forbidden403, http.StatusForbidden, ErrAccessDenied},
		{teapot418, http.StatusTeapot, ErrAccessDenied},
		{rateLimited429, http.StatusTooManyRequests, ErrRateLimited},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requestCount := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				requestCount++
				w.WriteHeader(tt.statusCode)
			}))
			defer server.Close()

			client := newMockClient(t, server.URL)
			_, err := client.GetOrderAutoDetect(context.Background(), "x")

			require.Error(t, err)
			assert.ErrorIs(t, err, tt.wantErr)
			assert.Contains(t, err.Error(), fmt.Sprintf("HTTP %d", tt.statusCode))
			assert.Equal(t, 1, requestCount)
		})
	}
}

func TestGetOrderAutoDetectFailsBothModes(t *testing.T) {
	requestCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requestCount++
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	client := newMockClient(t, server.URL)
	_, err := client.GetOrderAutoDetect(context.Background(), "x")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "as either in-store or delivery")
	assert.Equal(t, 2, requestCount)
}

func TestGetOrderAsJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(inStoreOrderJSON))
	}))
	defer server.Close()

	client := newMockClient(t, server.URL)
	out, err := client.GetOrderAsJSON(context.Background(), "200013509224581", true)
	require.NoError(t, err)

	// Output must be valid, re-parseable JSON for the order.
	var parsed Order
	require.NoError(t, json.Unmarshal([]byte(out), &parsed))
	assert.Equal(t, "200013509224581", parsed.ID)
}
