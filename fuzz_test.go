package walmart

import (
	"encoding/json"
	"io"
	"log/slog"
	"math"
	"testing"
)

func isValidLastFour(s string) bool {
	if s == "" {
		return true
	}
	if len(s) != 4 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func FuzzParseOrderResponse(f *testing.F) {
	seeds := [][]byte{
		[]byte(inStoreOrderJSON),
		[]byte(`{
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
		}`),
		[]byte(`{
			"data": {
				"order": {
					"id": "refund-1",
					"groups_2101": [{
						"categories": [{"items": [{"id": "i1", "returnId": "return-1", "quantity": 1.081, "productInfo": {"name": "Bananas"}, "priceInfo": {"linePrice": {"value": 5.26}}}]}],
						"subGroups": [{"categories": [{"items": [{"id": "i1", "returnId": "return-1", "quantity": 1.081}]}]}]
					}]
				}
			}
		}`),
		[]byte(""),
		[]byte("{}"),
		[]byte("null"),
		[]byte(`{"data": {"order": null}}`),
		[]byte(`{"data": {"order": {}}}`),
		[]byte(`{not valid json`),
		[]byte(`{"data": {"order": {"id": "partial", "groups_2101": [{"items": [{}]}]}}}`),
	}
	for _, seed := range seeds {
		f.Add(seed)
	}

	client := &WalmartClient{
		logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		order, err := client.parseOrderResponse(data, "test-order")
		if err != nil {
			if order != nil {
				t.Fatalf("parseOrderResponse returned non-nil order alongside error %v", err)
			}
			return
		}
		if order == nil {
			t.Fatal("parseOrderResponse returned nil order with nil error")
		}

		// Exercise post-parse helpers to verify they do not panic on arbitrary decoded orders.
		_ = order.IsDeliveryOrder()
		_ = order.GetItemCount()
		_ = order.GetItems()
		_ = order.GetRefundedItems()
		_ = order.CalculateOrderTotal()
		order.CalculateTotalWithTip()
	})
}

func FuzzLedgerStringParsers(f *testing.F) {
	type seed struct {
		amount string
		desc   string
		date   string
		tm     string
	}
	seeds := []seed{
		{"$178.96", "Ending in 0953", "December 16, 2024", "4:31 AM"},
		{"-$15.00", "ending in 1234", "Dec 23, 2025", "10:15 PM"},
		{"$1,234.56", "ENDING  IN  9999", "Nov 05, 2026", "2:01 PM"},
		{"-$1,000.00", "Walmart Cash", "January 10, 2025", ""},
		{"$0.00", "", "", ""},
		{"", "Ending in 123", "Dec 23, 2025", "bad time"},
		{"invalid", "Ending in 12345", "not-a-date", "4:31 AM"},
		{"NaN", "Credit Card", "Jan 2, 2006", "3:04 PM"},
		{"Inf", "ending in abcd", "February 29, 2024", "12:00 AM"},
		{"-$Infinity", "Ending in 0000", "February 29, 2025", "11:59 PM"},
	}
	for _, s := range seeds {
		f.Add(s.amount, s.desc, s.date, s.tm)
	}

	f.Fuzz(func(t *testing.T, amountStr, descStr, dateStr, timeStr string) {
		amount, err := parseAmount(amountStr)
		if err == nil && (math.IsNaN(amount) || math.IsInf(amount, 0)) {
			t.Fatalf("parseAmount(%q) returned non-finite amount %v with nil error", amountStr, amount)
		}

		lastFour := extractLastFour(descStr)
		if !isValidLastFour(lastFour) {
			t.Fatalf("extractLastFour(%q) = %q, want empty string or 4 ASCII digits", descStr, lastFour)
		}

		chargedAt := parseChargeDateTime(dateStr, timeStr)
		if dateStr == "" && !chargedAt.IsZero() {
			t.Fatalf("parseChargeDateTime(%q, %q) = %v, want zero time", dateStr, timeStr, chargedAt)
		}
	})
}

func FuzzConvertToOrderLedger(f *testing.F) {
	seeds := [][]byte{
		[]byte(ledgerWithTipResponse),
		[]byte(`{
			"data": {
				"getOrderLedger": {
					"paymentMethodsLedgers": [
						{
							"paymentType": "CREDITCARD",
							"cardType": "MASTERCARD",
							"description": "Ending in 1234",
							"transactions": [
								{
									"chargeType": "FINAL_CHARGES",
									"transactionLines": [
										{
											"date": "January 10, 2025",
											"rowLines": [
												{"lineType": "ORDER_CHARGE", "displayValues": ["$100.00", "$25.00"], "time": "10:00 AM"},
												{"lineType": "ORDER_ADJUSTMENT_REFUND", "displayValues": ["-$15.00"], "time": "11:00 AM"}
											]
										}
									]
								}
							]
						}
					]
				}
			}
		}`),
		[]byte(`{
			"data": {
				"getOrderLedger": {
					"paymentMethodsLedgers": [
						{
							"paymentType": "GIFTCARD",
							"cardType": "WMTRC",
							"description": "Walmart Cash",
							"transactions": [
								{
									"chargeType": "FINAL_CHARGES",
									"transactionLines": [
										{
											"date": "Dec 23, 2025",
											"rowLines": [
												{"lineType": "ORDER_CHARGE", "displayValues": ["$NaN", "Inf", "invalid", "$2.75"], "time": "4:31 AM"}
											]
										}
									]
								}
							]
						}
					]
				}
			}
		}`),
		[]byte(`{"data": {"getOrderLedger": {"paymentMethodsLedgers": []}}}`),
		[]byte(""),
		[]byte("{}"),
		[]byte("null"),
		[]byte(`{invalid json}`),
	}
	for _, seed := range seeds {
		f.Add(seed)
	}

	const fuzzOrderID = "order-1"

	f.Fuzz(func(t *testing.T, rawJSON []byte) {
		var resp OrderLedgerResponse
		if err := json.Unmarshal(rawJSON, &resp); err != nil {
			return
		}

		ledger := convertToOrderLedger(fuzzOrderID, resp)
		if ledger == nil {
			t.Fatal("convertToOrderLedger returned nil ledger")
		}
		if ledger.OrderID != fuzzOrderID {
			t.Fatalf("convertToOrderLedger OrderID = %q, want %q", ledger.OrderID, fuzzOrderID)
		}
		if ledger.PaymentMethods == nil {
			t.Fatal("convertToOrderLedger returned nil PaymentMethods slice")
		}

		for i, pm := range ledger.PaymentMethods {
			if len(pm.FinalCharges) == 0 {
				t.Fatalf("payment method %d has empty FinalCharges", i)
			}
			if len(pm.FinalCharges) != len(pm.ChargedDates) {
				t.Fatalf("payment method %d: len(FinalCharges)=%d != len(ChargedDates)=%d",
					i, len(pm.FinalCharges), len(pm.ChargedDates))
			}
			if len(pm.FinalCharges) != len(pm.LineTypes) {
				t.Fatalf("payment method %d: len(FinalCharges)=%d != len(LineTypes)=%d",
					i, len(pm.FinalCharges), len(pm.LineTypes))
			}
			if !isValidLastFour(pm.LastFour) {
				t.Fatalf("payment method %d has invalid LastFour %q", i, pm.LastFour)
			}
			for j, charge := range pm.FinalCharges {
				if math.IsNaN(charge) || math.IsInf(charge, 0) {
					t.Fatalf("payment method %d charge %d is non-finite: %v", i, j, charge)
				}
			}
		}
	})
}
