package shop

import (
	"context"
	"fmt"
)

// Seed fills an empty database with customers, products and forty orders.
func Seed(ctx context.Context, db *DB) error {
	some, err := db.Customers.Exists(ctx)
	if err != nil || some {
		return err
	}

	names := []string{"Ann", "Bob", "Cleo", "Dan", "Eve", "Finn", "Gita", "Hugo"}
	customers := make([]*Customer, len(names))

	for i, name := range names {
		customers[i] = &Customer{Name: name, Email: fmt.Sprintf("%s@example.com", name)}
	}

	products := []*Product{
		{Name: "Kettle", Price: 3900, Stock: 100_000},
		{Name: "Teapot", Price: 2400, Stock: 100_000},
		{Name: "Cup", Price: 700, Stock: 100_000},
		{Name: "Last samovar", Price: 19_900, Stock: 0},
	}

	return db.Tx(ctx, func(tx *DB) error {
		if err := tx.Customers.Insert(ctx, customers...); err != nil {
			return err
		}

		if err := tx.Products.Insert(ctx, products...); err != nil {
			return err
		}

		orders := make([]*Order, 40)

		for i := range orders {
			product := products[i%3]

			orders[i] = &Order{
				CustomerID: customers[i%len(customers)].ID,
				Total:      product.Price + products[2].Price*4,
				Lines: []Line{
					{ProductID: product.ID, Quantity: 1, Price: product.Price},
					{ProductID: products[2].ID, Quantity: 4, Price: products[2].Price},
				},
			}
		}

		return tx.Orders.Insert(ctx, orders...)
	})
}
