package tinvest

// MoneyValue is an amount in Currency, with whole Units and fractional Nano.
type MoneyValue struct {
	Currency string `json:"currency"`
	Units    int64  `json:"units,string"`
	Nano     int32  `json:"nano"`
}

// Quotation is a value with whole Units and fractional Nano.
type Quotation struct {
	Units int64 `json:"units,string"`
	Nano  int32 `json:"nano"`
}
