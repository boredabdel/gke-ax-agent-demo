package pricing

import (
	"errors"
	"testing"
)

func TestCalculateOrderTotal_Standard(t *testing.T) {
	items := []LineItem{
		{SKU: "widget-a", UnitPriceCent: 2500, Quantity: 2},
	}

	got, err := CalculateOrderTotal(items, TierStandard)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != 5000 {
		t.Fatalf("got %d cents, want 5000", got)
	}
}

func TestCalculateOrderTotal_BulkThresholdExact(t *testing.T) {
	items := []LineItem{
		{SKU: "widget-b", UnitPriceCent: 5000, Quantity: 2}, // Exactly $100.00 (10000 cents)
	}

	got, err := CalculateOrderTotal(items, TierStandard)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Expect 10% bulk discount: 10000 - 1000 = 9000 cents.
	if got != 9000 {
		t.Fatalf("got %d cents, want 9000", got)
	}
}

func TestCalculateOrderTotal_EnterpriseDiscount(t *testing.T) {
	items := []LineItem{
		{SKU: "widget-c", UnitPriceCent: 6000, Quantity: 2}, // $120.00 -> 10% bulk + 5% enterprise = 15%
	}

	got, err := CalculateOrderTotal(items, TierEnterprise)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Expect 15% total discount: 12000 - 1800 = 10200 cents.
	if got != 10200 {
		t.Fatalf("got %d cents, want 10200", got)
	}
}

func TestCalculateOrderTotal_NegativeQuantity(t *testing.T) {
	items := []LineItem{
		{SKU: "widget-d", UnitPriceCent: 1000, Quantity: -2},
	}

	_, err := CalculateOrderTotal(items, TierStandard)
	if !errors.Is(err, ErrInvalidLineItem) {
		t.Fatalf("got err=%v, want %v", err, ErrInvalidLineItem)
	}
}
