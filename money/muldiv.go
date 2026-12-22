package money

import "math/big"

// MulDiv is a*b/c rounded half up, without overflowing in between. None of
// the arguments may be negative.
func MulDiv(a, b, c int64) int64 {
	product := new(big.Int).Mul(big.NewInt(a), big.NewInt(b))
	product.Add(product, big.NewInt(c/2))

	return product.Quo(product, big.NewInt(c)).Int64()
}
