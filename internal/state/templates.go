package state

import (
	"bytes"
	"encoding/json"
)

// IndicatorTemplate is a named set of indicators. state.json keeps them by id.
type IndicatorTemplate struct {
	Name       *string     // "name"
	Indicators []Indicator // "indicators"
	Symbol, TF *string     // "symbol", "tf": present only when the template remembers them
	Extra      map[string]json.RawMessage
}

// DrawingTemplate is a named look for one drawing tool. state.json keeps a list of them per tool type.
type DrawingTemplate struct {
	ID    *string                    // "id": what the template is applied and deleted by
	Name  *string                    // "name"
	Color *string                    // "color"
	Style *Style                     // "style", as a drawing's
	Extra map[string]json.RawMessage // what a tool keeps beside color and style, as it was
}

// ChartTemplate is a named copy of a chart's look. state.json keeps them by id.
type ChartTemplate struct {
	Name  *string         // "name"
	Look  json.RawMessage // "look"
	Extra map[string]json.RawMessage
}

func (t *IndicatorTemplate) fields() ([]field, *map[string]json.RawMessage) {
	return []field{
		optional("name", &t.Name, stringCodec),
		array("indicators", &t.Indicators, recordCodec[Indicator]()),
		optional("symbol", &t.Symbol, stringCodec),
		optional("tf", &t.TF, stringCodec),
	}, &t.Extra
}

func (t *DrawingTemplate) fields() ([]field, *map[string]json.RawMessage) {
	return []field{
		optional("id", &t.ID, stringCodec),
		optional("name", &t.Name, stringCodec),
		optional("color", &t.Color, stringCodec),
		optional("style", &t.Style, recordCodec[Style]()),
	}, &t.Extra
}

func (t *ChartTemplate) fields() ([]field, *map[string]json.RawMessage) {
	return []field{
		optional("name", &t.Name, stringCodec),
		raw("look", &t.Look),
	}, &t.Extra
}

func (t IndicatorTemplate) clone() IndicatorTemplate {
	return IndicatorTemplate{Name: clonePtr(t.Name), Indicators: cloneSlice(t.Indicators, Indicator.clone),
		Symbol: clonePtr(t.Symbol), TF: clonePtr(t.TF), Extra: cloneExtra(t.Extra)}
}

func (t DrawingTemplate) clone() DrawingTemplate {
	return DrawingTemplate{ID: clonePtr(t.ID), Name: clonePtr(t.Name), Color: clonePtr(t.Color), Style: t.Style.clone(),
		Extra: cloneExtra(t.Extra)}
}

func (t ChartTemplate) clone() ChartTemplate {
	return ChartTemplate{Name: clonePtr(t.Name), Look: bytes.Clone(t.Look), Extra: cloneExtra(t.Extra)}
}

// CloneIndicators is a copy of is that shares nothing with it: every key of each entry, the line styles and
// the keys the build doesn't know included. nil stays nil.
func CloneIndicators(is []Indicator) []Indicator { return cloneSlice(is, Indicator.clone) }

// CloneStyle is a copy of s that shares nothing with it, the keys the build doesn't know included. nil stays
// nil.
func CloneStyle(s *Style) *Style { return s.clone() }

// CloneLook is a copy of l that shares nothing with it, the keys the build doesn't know included. nil stays
// nil.
func CloneLook(l *Look) *Look { return l.clone() }
