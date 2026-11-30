package clientprotocol

import "time"

// SeasonSale is independent of the single-match sale configuration.
type SeasonSale struct {
	Name    string    `json:"name"`
	SaleAt  time.Time `json:"sale_at"`
	Enabled bool      `json:"enabled"`
}
type SeasonSaleSnapshot struct {
	SeasonSale
	UnixMillis int64 `json:"unix_ms"`
}
