package shop

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"

	"github.com/skudra-go/ant"
)

// Errors a client can do something about.
var (
	ErrOutOfStock = errors.New("out of stock")
	ErrBadCart    = errors.New("the cart is empty, or asks for less than one of a product")
)

// Cart is what a client sends to order.
type Cart struct {
	CustomerID int64  `json:"customerId"`
	Items      []Item `json:"items"`
}

// Item is a product of a cart, and how many of it.
type Item struct {
	ProductID int64 `json:"productId"`
	Quantity  int   `json:"quantity"`
}

// Checkout turns a cart into an order and takes its products out of stock, or does
// neither. Its span holds the transaction, so a trace shows how long the rows were
// locked and what the time went to.
func Checkout(ctx context.Context, db *DB, cart Cart) (order *Order, err error) {
	ctx, span := otel.Tracer("shop").Start(ctx, "checkout")

	defer func() {
		if err != nil {
			span.SetStatus(codes.Error, reason(err))
		}

		span.End()
	}()

	span.SetAttributes(attribute.Int("cart.items", len(cart.Items)))

	if len(cart.Items) == 0 {
		return nil, ErrBadCart
	}

	// Two checkouts that lock the same products in the same order wait for each
	// other. In different orders, they can deadlock.
	items := slices.SortedFunc(
		slices.Values(cart.Items),
		func(a, b Item) int { return cmp.Compare(a.ProductID, b.ProductID) },
	)

	err = db.Tx(ctx, func(tx *DB) error {
		order = &Order{CustomerID: cart.CustomerID}

		for _, item := range items {
			line, err := take(ctx, tx, item)
			if err != nil {
				return err
			}

			order.Lines = append(order.Lines, line)
			order.Total += line.Price * int64(line.Quantity)
		}

		return tx.Orders.Insert(ctx, order)
	})
	if err != nil {
		return nil, err
	}

	span.SetAttributes(
		attribute.Int64("order.id", order.ID),
		attribute.Int64("order.total", order.Total),
	)

	return order, nil
}

// reason describes err without the values a database can quote in its message, which
// don't belong in a trace. The errors of this package hold none, so they stay whole.
func reason(err error) string {
	if errors.Is(err, ErrOutOfStock) || errors.Is(err, ErrBadCart) {
		return err.Error()
	}

	return ant.SafeErrorText(err)
}

// take locks a product, checks that there is enough of it, and lowers its stock.
func take(ctx context.Context, tx *DB, item Item) (Line, error) {
	if item.Quantity < 1 {
		return Line{}, ErrBadCart
	}

	product, err := tx.Products.
		Where(ant.Eq(&Products.ID, item.ProductID)).
		ForUpdate().
		First(ctx)
	if err != nil {
		return Line{}, err
	}

	if product.Stock < item.Quantity {
		return Line{}, fmt.Errorf("%w: product %d", ErrOutOfStock, product.ID)
	}

	_, err = tx.Products.
		Where(ant.Eq(&Products.ID, product.ID)).
		Update(ctx, ant.Inc(&Products.Stock, -item.Quantity))
	if err != nil {
		return Line{}, err
	}

	return Line{ProductID: product.ID, Quantity: item.Quantity, Price: product.Price}, nil
}
