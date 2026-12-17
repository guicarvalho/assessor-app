package money

import (
	"fmt"
	"math/big"
	"strings"
)

// Convert converte valor decimal por taxa, arredondando meio centavo para longe de zero.
func Convert(value, rate string) (string, error) {
	v, ok := new(big.Rat).SetString(strings.ReplaceAll(value, ",", "."))
	if !ok {
		return "", fmt.Errorf("valor inválido")
	}
	r, ok := new(big.Rat).SetString(strings.ReplaceAll(rate, ",", "."))
	if !ok || r.Sign() <= 0 {
		return "", fmt.Errorf("taxa inválida")
	}
	product := new(big.Rat).Mul(v, r)
	product.Mul(product, big.NewRat(100, 1))
	n := new(big.Int).Set(product.Num())
	d := product.Denom()
	q, rem := new(big.Int), new(big.Int)
	q.QuoRem(n, d, rem)
	if new(big.Int).Lsh(new(big.Int).Abs(rem), 1).Cmp(d) >= 0 {
		if n.Sign() < 0 {
			q.Sub(q, big.NewInt(1))
		} else {
			q.Add(q, big.NewInt(1))
		}
	}
	negative := q.Sign() < 0
	q.Abs(q)
	whole, cents := new(big.Int), new(big.Int)
	whole.QuoRem(q, big.NewInt(100), cents)
	prefix := ""
	if negative {
		prefix = "-"
	}
	return fmt.Sprintf("%s%s.%02d", prefix, whole.String(), cents.Int64()), nil
}
