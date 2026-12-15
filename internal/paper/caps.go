package paper

import "fmt"

// CanFollow refuses an order on symbol when the account follows MaxSymbols others already. The engine asks it
// before it asks a source for the symbol's price.
func (a *Account) CanFollow(symbol string) error {
	if f := a.followed(); !f[symbol] && len(f) >= MaxSymbols {
		return fmt.Errorf("%w: the account follows %d symbols, the most it can", ErrRejected, MaxSymbols)
	}
	return nil
}
