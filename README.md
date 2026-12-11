# Walmart API Client

[![CI](https://github.com/eshaffer321/walmart-client-go/actions/workflows/ci.yml/badge.svg)](https://github.com/eshaffer321/walmart-client-go/actions/workflows/ci.yml)
[![codecov](https://codecov.io/gh/eshaffer321/walmart-client-go/branch/main/graph/badge.svg)](https://codecov.io/gh/eshaffer321/walmart-client-go)
[![Go Report Card](https://goreportcard.com/badge/github.com/eshaffer321/walmart-client-go)](https://goreportcard.com/report/github.com/eshaffer321/walmart-client-go)
[![Go Reference](https://pkg.go.dev/badge/github.com/eshaffer321/walmart-client-go/v2.svg)](https://pkg.go.dev/github.com/eshaffer321/walmart-client-go/v2)
[![License](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

A robust Go library and CLI for accessing Walmart order history and purchase data through their GraphQL API.

Available as both a **Go library** for programmatic access and a **CLI tool** for command-line usage.

## Features

- 🛒 Fetch complete order history (both in-store and delivery orders)
- 📦 Get detailed order information including items, prices, tax, and totals
- 💰 Driver tip tracking for delivery orders - see actual amount charged
- 💳 Order ledger API for payment tracking - match orders to bank transactions
- 🔍 Search orders for specific items
- 📄 Pagination support for large order histories
- 🍪 Path-aware response cookie handling without corrupting the captured browser session
- 💾 Persistent cookie storage in `~/.walmart-api/cookies.json`

## Installation

### As a Go Library
```bash
go get github.com/eshaffer321/walmart-client-go/v2
```

### As a CLI Tool
```bash
# Clone and build
git clone https://github.com/eshaffer321/walmart-client-go
cd walmart-client-go
go build -o walmart-cli ./cmd/walmart

# Or install directly (installs as `walmart` in your GOBIN/GOPATH/bin)
go install github.com/eshaffer321/walmart-client-go/v2/cmd/walmart@latest
```

## Library Usage (Go SDK)

### Quick Start
```go
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	walmart "github.com/eshaffer321/walmart-client-go/v2"
)

func main() {
	// Initialize client
	config := walmart.ClientConfig{
		RateLimit: 2 * time.Second,
	}

	client, err := walmart.NewWalmartClient(config)
	if err != nil {
		panic(err)
	}

	// Initialize from curl file (one-time setup)
	err = client.InitializeFromCurl("curl.txt")
	if err != nil {
		panic(err)
	}

	ctx := context.Background()

	// Get recent orders as Go structs
	orders, err := client.GetRecentOrders(ctx, 10)
	if err != nil {
		panic(err)
	}

	// Access data programmatically
	for _, order := range orders {
		fmt.Printf("Order %s: %d items\n", order.OrderID, order.ItemCount)
	}

	// Get full order details
	if len(orders) > 0 {
		isInStore := orders[0].FulfillmentType == "IN_STORE"
		order, err := client.GetOrderWithGroup(
			ctx, orders[0].OrderID, orders[0].GroupID, isInStore,
		)
		if err != nil {
			panic(err)
		}

		// Access as structured data
		if order.PriceDetails != nil {
			if order.PriceDetails.GrandTotal != nil {
				fmt.Printf("Total: %.2f\n", order.PriceDetails.GrandTotal.Value)
			}
			if order.PriceDetails.TaxTotal != nil {
				fmt.Printf("Tax: %.2f\n", order.PriceDetails.TaxTotal.Value)
			}
		}

		// Or convert to JSON
		jsonData, err := json.MarshalIndent(order, "", "  ")
		if err != nil {
			panic(err)
		}
		fmt.Println(string(jsonData))
	}
}
```

### Logging

The client supports optional logger injection using Go's standard `log/slog` package for structured logging:

```go
import (
	"log/slog"
	"os"
	"time"

	walmart "github.com/eshaffer321/walmart-client-go/v2"
)

// Create a structured logger (JSON format)
// Attach your own scoping attributes (e.g., With("client", "walmart")) if needed.
logger := slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("client", "walmart")

// Pass logger to client
config := walmart.ClientConfig{
	RateLimit: 2 * time.Second,
	Logger:    logger, // Optional - pass nil to disable logging
}

client, err := walmart.NewWalmartClient(config)
```

**Logging Modes:**

```go
// JSON structured logging (recommended for production)
logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

// Text logging (human-readable, good for development)
logger := slog.New(slog.NewTextHandler(os.Stdout, nil))

// No logging (silent mode)
config := walmart.ClientConfig{
	Logger: nil, // All logs will be discarded
}
```

**What Gets Logged:**

All logs use structured key=value pairs for easy parsing and filtering:

```json
{"time":"2025-09-07T10:30:00Z","level":"INFO","msg":"cookie store initialized","file_path":"/Users/you/.walmart-api/cookies.json","cookies_loaded":61}
{"time":"2025-09-07T10:30:01Z","level":"INFO","msg":"fetching purchase history","limit":10}
{"time":"2025-09-07T10:30:02Z","level":"INFO","msg":"fetched purchase history","order_count":10}
{"time":"2025-09-07T10:30:03Z","level":"INFO","msg":"fetched order","order_id":"123","is_in_store":true,"total":185.83,"item_count":15}
```

**Log Levels:**
- `INFO`: Normal operations (fetching orders, cookie initialization, ledger retries)
- `WARN`: Recoverable issues (rate limits, stale cookies, missing essential cookies)
- `ERROR`: Failures (network errors, parse errors, exhausted retries)
- `DEBUG`: Detailed trace information (request/response details)

The client uses the logger you pass as-is; add scoping attributes with `logger.With(...)` if you want to filter logs in multi-service environments.

### Available Methods
```go
// Order operations
client.GetOrder(ctx context.Context, orderID string, isInStore bool) (*Order, error)
client.GetOrderWithGroup(ctx context.Context, orderID, groupID string, isInStore bool) (*Order, error)
client.GetOrderAutoDetect(ctx context.Context, orderID string) (*Order, error)
client.GetDeliveryOrderWithTip(ctx context.Context, orderID string) (*Order, error)
client.GetOrderLedger(ctx context.Context, orderID string) (*OrderLedger, error)

// Purchase history
client.GetPurchaseHistory(ctx context.Context, req PurchaseHistoryRequest) (*PurchaseHistoryResponse, error)
client.GetRecentOrders(ctx context.Context, limit int) ([]OrderSummary, error)
client.GetAllOrders(ctx context.Context, maxPages int) ([]OrderSummary, error)
client.SearchOrders(ctx context.Context, searchTerm string, limit int) ([]OrderSummary, error)
client.GetOrdersByType(ctx context.Context, orderType string, limit int) ([]OrderSummary, error)

// Cookie management
client.InitializeFromCurl(curlFile string) error
client.Status() // Print status
client.RefreshFromBrowser() error
client.CookieCount() int
client.ExportCookies() map[string]string
client.SaveCookies() error

// Helper methods for JSON output
client.GetOrdersAsJSON(ctx context.Context, limit int) (string, error)
client.GetOrderAsJSON(ctx context.Context, orderID string, isInStore bool) (string, error)
```

### Data Structures
All responses return strongly-typed Go structs with JSON tags:

```go
type Order struct {
    ID             string               `json:"id"`
    OrderDate      string               `json:"orderDate"`
    DisplayID      string               `json:"displayId"`
    Groups         []OrderGroup         `json:"groups_2101"`
    PriceDetails   *OrderPriceDetails   `json:"priceDetails"`
    PaymentMethods []OrderPaymentMethod `json:"paymentMethods"`
    // ... more fields
}

type OrderPriceDetails struct {
	SubTotal     *PriceLineItem  `json:"subTotal"`
	TaxTotal     *PriceLineItem  `json:"taxTotal"`
	GrandTotal   *PriceLineItem  `json:"grandTotal"`
	DriverTip    *PriceLineItem  `json:"driverTip"`    // Driver tip for delivery orders
	TotalWithTip *PriceLineItem  `json:"totalWithTip"` // Total including tip (grandTotal + driverTip)
	Savings      *PriceLineItem  `json:"savings"`
	Fees         []PriceLineItem `json:"fees"`         // Additional fees including delivery fee
}
```

### Working with Delivery Orders and Tips

For delivery orders, the client tracks driver tips and calculates `TotalWithTip` when `GrandTotal` is non-nil and `DriverTip.Value > 0`:

```go
// Fetch a delivery order with tip information
order, err := client.GetDeliveryOrderWithTip(ctx, "200013441152420")
if err != nil {
	log.Fatal(err)
}

// Access pricing with tip
if order.PriceDetails != nil {
	if order.PriceDetails.SubTotal != nil {
		fmt.Printf("Subtotal: $%.2f\n", order.PriceDetails.SubTotal.Value)
	}
	if order.PriceDetails.TaxTotal != nil {
		fmt.Printf("Tax: $%.2f\n", order.PriceDetails.TaxTotal.Value)
	}
	if order.PriceDetails.GrandTotal != nil {
		fmt.Printf("Grand Total: $%.2f\n", order.PriceDetails.GrandTotal.Value)
	}

	// Driver tip (if available in API response)
	if order.PriceDetails.DriverTip != nil {
		fmt.Printf("Driver Tip: $%.2f\n", order.PriceDetails.DriverTip.Value)
	}

	// Total including tip (calculated automatically when GrandTotal != nil and DriverTip.Value > 0)
	if order.PriceDetails.TotalWithTip != nil {
		fmt.Printf("Total with Tip: $%.2f\n", order.PriceDetails.TotalWithTip.Value)
		fmt.Println("This should match your credit card charge")
	}
}

// Check if an order is a delivery order
if order.IsDeliveryOrder() {
	fmt.Println("This is a delivery order")
}
```

### Payment Ledger and Bank Reconciliation

The order ledger API provides detailed payment information showing actual credit card charges, which is essential for matching Walmart orders to bank transactions when orders have been modified or split:

```go
// Get payment ledger for an order
ledger, err := client.GetOrderLedger(ctx, "200013509224581")
if err != nil {
    log.Fatal(err)
}

// Display payment breakdown
fmt.Printf("Order #%s Payment Details:\n", ledger.OrderID)

for _, pm := range ledger.PaymentMethods {
    if pm.PaymentType == "CREDITCARD" {
        fmt.Printf("\n%s ending in %s:\n", pm.CardType, pm.LastFour)

        // Show individual charges (may be split)
        for i, charge := range pm.FinalCharges {
            fmt.Printf("  Charge %d: $%.2f\n", i+1, charge)
        }

        fmt.Printf("  Total: $%.2f\n", pm.TotalCharged)
    } else if pm.PaymentType == "GIFTCARD" {
        fmt.Printf("\nWalmart Cash: $%.2f\n", pm.TotalCharged)
    }
}
```

**Why use the Order Ledger?**

When Walmart modifies an order (item adjustments, substitutions, etc.), the charges to your credit card may be split into multiple transactions. For example:
- Order total shows: $185.83
- But your bank shows: $178.96 and $4.12 (two separate charges)
- Plus Walmart Cash: $2.75

The order ledger provides these actual charge amounts, making it possible to accurately match orders to bank transactions for accounting and reconciliation purposes.

## CLI Usage

### Setup

1. **Get your cookies from Walmart.com:**
   - Log into walmart.com in Chrome/Firefox
   - Go to `https://www.walmart.com/orders`
   - Click "View details" on any order
   - Open DevTools (Cmd+Option+I / F12) → Network tab
   - Refresh the page (Cmd+R / F5)
   - In the Network tab's search bar, type `getOrder`
   - Right-click the request that appears → Copy → Copy as cURL
   - Save to a file (e.g., `curl.txt`)

2. **Initialize the CLI:**
```bash
./walmart-cli -init curl.txt
```

This saves the current browser cookie snapshot, `getOrder` query hash, and safe request profile to `~/.walmart-api/cookies.json`. The cURL file contains session credentials; keep it private and delete it when initialization succeeds.

### CLI Commands

If you installed via `go install`, use `walmart` instead of `./walmart-cli`. Pass `-config /path/to/dir` to override the default `~/.walmart-api` cookie directory.

#### View Recent Orders
```bash
./walmart-cli -history

# Output:
# === Order History (10 orders) ===
# 
# 1. Order #18420337004257359578
#    Type: IN_STORE | Status: IN_STORE
#    Date: Sep 05, 2025 purchase
#    Store: MERIDIAN Supercenter
#    Items (3):
#      - Great Value Cracker Cut Sliced 4 Cheese Tray, 16 oz (qty: 1)
#      ...
```

#### Search Orders
```bash
./walmart-cli -search "cheese"
```

#### Get Order Details
```bash
./walmart-cli -order 18420337004257359578

# Output:
# === Order Details ===
# Order ID:     18420337004257359578
# Display ID:   1842-0337-0042-5735-9578
# Date:         Sep 5, 2025 at 4:16 PM
# 
# Items (3):
#   1. Great Value Cracker Cut Sliced 4 Cheese Tray, 16 oz
#      Item #814783251
#      Qty: 1.000 = $4.98
#   ...
# 
# === Price Summary ===
# Subtotal:     $7.14
# Tax:          $0.43
# Total:        $7.57
# 
# === Payment ===
# Visa ending in 0953
```

#### List All Orders (with pagination, max 5 pages)
```bash
./walmart-cli -list-all
```

#### Check Cookie Status
```bash
./walmart-cli -status

# Output:
# === Cookie Store Status ===
# Total cookies: 62
# Cookie file: /Users/you/.walmart-api/cookies.json
# Last update: 2025-09-07T08:40:57Z
#
# Essential cookies: 6
# Potentially stale: 0 (>1 hour old)
#
# Cookies by source:
#   curl: 62
#
# Essential cookies:
#   ✅ CID: 2m30s ago
#   ✅ SPID: 2m30s ago
#   ✅ auth: 2m30s ago
#   ✅ customer: 2m30s ago
```

#### Refresh Cookies
```bash
./walmart-cli -refresh
# Follow prompts to update cookies from browser
```

#### Export Cookies
```bash
./walmart-cli -export exported-cookies.json
```

Use a distinct output filename — do not export over your configured `cookies.json` store (e.g., when using `-config .`), as `-export` writes a flat `name -> value` map instead of the structured cookie store format.

## How It Works

### Authentication
- Replays the complete cookie snapshot from your current browser session
- Captures the live `getOrder` hash and browser request profile instead of hard-coding a stale fingerprint
- Replaces old cookies on refresh so expired WAF state cannot leak into the new session
- Keeps response cookie updates in a path-aware in-memory jar so one endpoint cannot poison another

### API Endpoints

1. **Purchase History** (`PurchaseHistoryV2`)
   - Hash: `2c3d5a832b56671dca1ed0ec84940f274d0bc80821db4ad7481e496c0ad5847e`
   - Returns all order types (IN_STORE, DELIVERY, PICKUP)
   - Supports pagination with cursor
   - Filtering by date range, order type, search terms

2. **Order Details** (`getOrder`)
   - Default fallback hash: `0d0e73dcfbe4c7a4cb6c8ce929e5b9a8b3e731e4bac81969eed76dbdab28b0d2` (overridden by the live hash captured from `curl.txt` in `request_profile.get_order_hash`)
   - Returns complete order information
   - `GetOrderAutoDetect` (and CLI `-order`) automatically tries in-store first and falls back to delivery

3. **Order Ledger** (`getOrderLedger`)
   - Hash: `1234d48bfc5e62b608c0dae2c5752f31978870456bcf0023bad3988009e70919`
   - Returns settled payment charges, charge dates, and line types per payment method
   - Supports a separate `LedgerRateLimit` and automatic exponential-backoff retries on HTTP 429 (`MaxRetries`, default 3)

### Data Available

Each order includes:
- ✅ Order ID, date, and display ID
- ✅ Complete item list with names, quantities, and item IDs
- ✅ Individual item prices
- ✅ Subtotal, tax, and total amounts
- ✅ **Driver tips for delivery orders (when available)**
- ✅ **Total with tip - matches actual card charge**
- ✅ Payment method information
- ✅ Store information (for in-store purchases)
- ✅ Delivery details (for online orders)

## File Structure

```
walmart-client-go/
├── client.go            # Main client, cookie store integration, and browser refresh
├── config.go            # ClientConfig options
├── orders.go            # Order details API methods and request headers
├── purchases.go         # Purchase history API methods
├── ledger.go            # Order payment ledger API methods
├── models.go            # Data structures for orders and items
├── doc.go               # Package-level godoc
├── internal/
│   └── cookies/
│       ├── cookie.go    # cURL capture parser and cookie metadata
│       └── store.go     # Persistent cookie store and request profile
├── cmd/
│   └── walmart/
│       └── main.go      # CLI interface
└── examples/
    ├── basic/
    │   └── main.go      # Basic library usage example
    └── ledger/
        └── main.go      # Payment ledger reconciliation example
```

## Cookie Storage

Cookies are stored in `~/.walmart-api/cookies.json` with metadata:
```json
{
  "cookies": {
    "CID": {
      "value": "...",
      "last_update": "2025-09-07T08:40:57Z",
      "source": "curl",
      "essential": true
    },
    ...
  },
  "last_update": "2025-09-07T08:40:57Z",
  "request_profile": {
    "get_order_hash": "...",
    "headers": {
      "user-agent": "...",
      "x-o-platform-version": "..."
    }
  }
}
```

## Technical Details

### Rate Limiting
- Built-in 2-second default delay between requests (`RateLimit`), plus a separate `LedgerRateLimit` option and HTTP 429 exponential-backoff retries (`MaxRetries`, default 3) for `GetOrderLedger`
- Path-aware, in-memory response cookie updates preserve the persistent browser snapshot
- Error handling for rate limits (429), access denied / expired sessions (403/418), and bot challenges (456 -> `ErrBotChallenge`)

### GraphQL Persisted Queries
Walmart uses persisted queries where the query is stored server-side and referenced by hash:
- Each operation type has a unique hash
- Client sends hash + variables instead of full query
- Reduces bandwidth and hides query complexity

### Order Types
- **IN_STORE**: Physical store purchases (`orderIsInStore: true`)
- **DELIVERY**: Online orders delivered to home (`orderIsInStore: false`)
- **PICKUP**: Online orders picked up at store

## Notes

- This is for personal use only - be respectful of Walmart's servers
- Cookies expire after some time - refresh from browser when needed
- Rate limiting is enforced to avoid detection
- Refresh from a newly copied `getOrder` cURL request when `ErrBotChallenge` is returned

## License

MIT License — see [LICENSE](LICENSE) for details.
