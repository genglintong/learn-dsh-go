package exercise

import (
	"os"
	"path/filepath"
)

// Cart is a standalone assignment. No previous chapter or private reference
// helper is copied. Readers may design their own files and data structures.
var Cart = Chapter{"quote", "Quote", "只查订单内的两种单价，独立核算总价", "return 0, ErrUnverified"}

func StartCart(src, dst string) error {
	if err := ensureDir(dst); err != nil {
		return err
	}
	for _, file := range []string{"quote.go", "quote_test.go", "gateway_test.go"} {
		data, err := os.ReadFile(filepath.Join(src, file))
		if err != nil {
			return err
		}
		if file == "quote.go" {
			data, err = Cart.Starter(data)
			if err != nil {
				return err
			}
		}
		if err = writeOnce(filepath.Join(dst, file), data); err != nil {
			return err
		}
	}
	return nil
}
