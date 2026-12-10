package kit

// Size is how large a button, a select or a text field is. The zero value is the size that was measured
// on tradingview.com (tradingview-ui-measurements.md, 1.5). Compact and Mini are the browser UI's
// (web/css/app.css), which TradingView has no counterpart of; they are proposed (P) until something of
// that size is measured.
//
// A kind of button that has one size, such as Bar, takes no notice of it.
type Size uint8

const (
	// Regular is TradingView's size in dialogs: a button or a field 34 dp high with corners of 8 dp.
	Regular Size = iota
	// Compact is 28 dp high with corners of 4 dp and 13 sp text (P).
	Compact
	// Mini is a button 24 dp high with 12 sp text, or a Ghost of 18 dp (P). A text field has no such size
	// and is Compact.
	Mini
	// Search is TradingView's search field: 40 dp high with corners of 8 dp and 16 sp text. A button has no
	// such size and is Regular.
	Search
	// Tall is the field of TradingView's change-interval box: 48 dp high with corners of 8 dp and 16 sp
	// text. A button has no such size and is Regular.
	Tall
	// Inline is the field of TradingView's colour popup (measurements 30.3): 26 dp high with corners of 4 dp,
	// 14 sp text and 5 dp to it. A button has no such size and is Regular.
	Inline
)
