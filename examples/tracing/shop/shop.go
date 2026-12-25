// Package shop holds the models, the queries and the checkout. Nothing in it
// imports OpenTelemetry but checkout.go, which adds one span of its own: the
// statements' spans come from the interceptor main.go opens the database with.
package shop

import (
	"context"
	"errors"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant/dialect/postgres"
)

// DB is the database. Open it once and share it.
type DB struct {
	ant.Context
	Customers ant.Table[Customer]
	Products  ant.Table[Product]
	Orders    ant.Table[Order]
	Lines     ant.Table[Line]
}

// Customer is a row of customers.
type Customer struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email" ant:"unique"`
}

// Product is a row of products.
type Product struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Price int64  `json:"price"` // in cents
	Stock int    `json:"stock"`
}

// Order is a row of orders.
type Order struct {
	ant.Base
	CustomerID int64     `json:"customerId"`
	Customer   *Customer `json:"customer,omitempty"`
	Total      int64     `json:"total"`
	Lines      []Line    `json:"lines"`
}

// Line is one product of an order, at the price it had.
type Line struct {
	ID        int64    `json:"id"`
	OrderID   int64    `json:"orderId"`
	ProductID int64    `json:"productId"`
	Product   *Product `json:"product,omitempty"`
	Quantity  int      `json:"quantity"`
	Price     int64    `json:"price"`
}

// The columns: &Products.Stock is products.stock.
var (
	Customers = ant.Fields[Customer]()
	Products  = ant.Fields[Product]()
	Orders    = ant.Fields[Order]()
	Lines     = ant.Fields[Line]()
)

// Open connects to PostgreSQL and creates the tables that are missing.
func Open(ctx context.Context, dsn string, options ...ant.Option) (*DB, error) {
	db, err := ant.Open[DB](ctx, postgres.Dialect, dsn, options...)
	if err != nil {
		return nil, err
	}

	if err := db.EnsureCreated(ctx); err != nil {
		return nil, errors.Join(err, db.Close())
	}

	return db, nil
}

// Recent returns the newest orders with their customers, lines and products: four
// statements, however many orders there are.
func Recent(ctx context.Context, db *DB, limit int) ([]*Order, error) {
	return db.Orders.
		IncludeOne(&Orders.Customer).
		Include(&Orders.Lines, withProducts).
		OrderByDesc(&Orders.ID).
		Limit(limit).
		All(ctx)
}

// RecentSlowly returns the same orders, and asks for the rest of each one in a
// loop. It is here to show what an N+1 looks like in a trace.
func RecentSlowly(ctx context.Context, db *DB, limit int) ([]*Order, error) {
	orders, err := db.Orders.OrderByDesc(&Orders.ID).Limit(limit).All(ctx)
	if err != nil {
		return nil, err
	}

	for _, order := range orders {
		order.Customer, err = db.Customers.Find(ctx, order.CustomerID)
		if err != nil {
			return nil, err
		}

		lines, err := db.Lines.Where(ant.Eq(&Lines.OrderID, order.ID)).All(ctx)
		if err != nil {
			return nil, err
		}

		for _, line := range lines {
			order.Lines = append(order.Lines, *line)
		}
	}

	return orders, nil
}

// Get returns one order with everything the API shows of it.
func Get(ctx context.Context, db *DB, id int64) (*Order, error) {
	return db.Orders.
		IncludeOne(&Orders.Customer).
		Include(&Orders.Lines, withProducts).
		Find(ctx, id)
}

func withProducts(q *ant.Query[Line]) *ant.Query[Line] {
	return q.IncludeOne(&Lines.Product).OrderBy(&Lines.ID)
}
