package pricing

import "errors"

// CustomerTier defines the discount tier for an order.
type CustomerTier string

const (
	TierStandard   CustomerTier = "standard"
	TierEnterprise CustomerTier = "enterprise"
)

// LineItem represents a single product line in an order.
type LineItem struct {
	SKU           string
	UnitPriceCent int64
	Quantity      int
}

// ErrInvalidLineItem is returned when a line item has a negative price or quantity.
var ErrInvalidLineItem = errors.New("line item quantity and unit price must be non-negative")

// CalculateOrderTotal computes the final order total in cents.
// Rules:
//   - Any negative quantity or unit price returns ErrInvalidLineItem.
//   - Orders with a subtotal of at least $100.00 (10000 cents) receive a 10% bulk discount.
//   - Enterprise customers receive an additional 5% discount applied to the subtotal.
func CalculateOrderTotal(items []LineItem, tier CustomerTier) (int64, error) {
	var subtotal int64
	for _, item := range items {
		// BUG 1: Missing validation for negative Quantity or UnitPriceCent.
		subtotal += item.UnitPriceCent * int64(item.Quantity)
	}

	discountPercent := int64(0)

	// BUG 2: Off-by-one comparison. Orders at exactly 10000 cents ($100.00) miss the bulk discount.
	if subtotal > 10000 {
		discountPercent += 10
	}

	if tier == TierEnterprise {
		discountPercent += 5
	}

	discount := (subtotal * discountPercent) / 100
	return subtotal - discount, nil
}
