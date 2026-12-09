// Package money is an amount in whole cents, a type of the application's own.
package money

import (
	"database/sql/driver"
	"fmt"
)

// Money is an amount in whole cents.
type Money struct{ cents int64 }

// Cents returns an amount of n cents.
func Cents(n int64) Money { return Money{cents: n} }

// String writes the amount with two decimals.
func (m Money) String() string { return fmt.Sprintf("%d.%02d", m.cents/100, m.cents%100) }

// Value stores the cents as an integer.
func (m Money) Value() (driver.Value, error) { return m.cents, nil }

// Scan reads the cents back.
func (m *Money) Scan(src any) error {
	cents, ok := src.(int64)
	if !ok {
		return fmt.Errorf("money: cannot read %T", src)
	}

	m.cents = cents

	return nil
}
