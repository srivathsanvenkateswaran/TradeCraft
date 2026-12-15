package keys

import "strings"

// StoreEnv is the variable that keeps every key in secrets.json when it is "file": the credential store is
// never asked, neither for a key nor to keep one.
const StoreEnv = "TC_KEY_STORE"

// EnvName is the variable that sets a provider's field: TC_KEY_, the provider's id and the field's name in
// upper case, nothing else changed: TC_KEY_FINNHUB_KEY, TC_KEY_ALPACA_KEYID, TC_KEY_UPSTOX_API_KEY.
func EnvName(provider, field string) string {
	return "TC_KEY_" + strings.ToUpper(provider) + "_" + strings.ToUpper(field)
}
