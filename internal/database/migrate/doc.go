// Package migrate checks snapshot compatibility and applies embedded migrations
// before serving. Goose owns migration transactions and history. DuckDB owns
// the database connections.
package migrate
