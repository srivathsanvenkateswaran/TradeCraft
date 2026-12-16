package shell

import "encoding/json"

// PanelsPrefs is what stage 4's panels remember per surface: Prefs's "panels" object. The desktop's tabs
// share one: a shell reads it when it is made, as it reads SideOpen, and writes it when its user changes
// something, so a new tab opens as the last change left it and an open tab keeps its own.
type PanelsPrefs struct {
	SidePage  string // the id of the side panel's page, "" for the watchlist: "sidePage" (rail.go)
	BottomH   int    // the bottom panel's height in dp as the user dragged it, 0 for none yet: "bottomH"
	BottomTab string // the id of the bottom panel's open tab, "" while it is closed: "bottomTab"
	// Overlay is the overlay panel's: "overlay", left out while it has nothing.
	Overlay OverlayPrefs
	// DetailsH is the watchlist's details' height in dp as the user dragged it, 0 for none yet: "detailsH";
	// DetailsOpen is whether they are open, which they are when it is nil: "detailsOpen" (details.go).
	DetailsH    int
	DetailsOpen *bool
	// Extra is the keys this build doesn't know, and known keys whose value doesn't fit, as they were.
	Extra map[string]json.RawMessage
}

// OverlayPrefs is the overlay panel's page, mode and split (measurements 32.4).
type OverlayPrefs struct {
	Page      string // the id of the open page, "" while the panel is closed: "page"
	Mode      string // "split" in split view, "" over the window: "mode"
	Split     int    // the panel's width in split view in dp as the user dragged it, 0 for half the window: "split"
	Collapsed bool   // the panel is hidden and the rail's button brings it back: "collapsed"
	Extra     map[string]json.RawMessage
}

// read reads the panels object, and reports whether v is one.
func (p *PanelsPrefs) read(v json.RawMessage) bool {
	m, err := object(v)
	if err != nil {
		return false
	}
	*p = PanelsPrefs{}
	p.Extra = readKeys(m, func(k string, v json.RawMessage) bool {
		switch k {
		case "sidePage":
			return readValue(v, &p.SidePage)
		case "bottomH":
			return readValue(v, &p.BottomH)
		case "bottomTab":
			return readValue(v, &p.BottomTab)
		case "overlay":
			return p.Overlay.read(v)
		case "detailsH":
			return readValue(v, &p.DetailsH)
		case "detailsOpen":
			return readValue(v, &p.DetailsOpen)
		}
		return false
	})
	return true
}

// members is the panels object's keys that are set.
func (p PanelsPrefs) members() []member {
	var ms []member
	if p.SidePage != "" {
		ms = append(ms, member{"sidePage", p.SidePage})
	}
	if p.BottomH != 0 {
		ms = append(ms, member{"bottomH", p.BottomH})
	}
	if p.BottomTab != "" {
		ms = append(ms, member{"bottomTab", p.BottomTab})
	}
	if p.DetailsH != 0 {
		ms = append(ms, member{"detailsH", p.DetailsH})
	}
	if p.DetailsOpen != nil {
		ms = append(ms, member{"detailsOpen", *p.DetailsOpen})
	}
	if om := p.Overlay.members(); len(om) > 0 || len(p.Overlay.Extra) > 0 {
		if b, err := writeObject(om, p.Overlay.Extra); err == nil {
			ms = append(ms, member{"overlay", json.RawMessage(b)})
		}
	}
	return ms
}

// read reads the overlay object, and reports whether v is one.
func (o *OverlayPrefs) read(v json.RawMessage) bool {
	m, err := object(v)
	if err != nil {
		return false
	}
	*o = OverlayPrefs{}
	o.Extra = readKeys(m, func(k string, v json.RawMessage) bool {
		switch k {
		case "page":
			return readValue(v, &o.Page)
		case "mode":
			return readValue(v, &o.Mode)
		case "split":
			return readValue(v, &o.Split)
		case "collapsed":
			return readValue(v, &o.Collapsed)
		}
		return false
	})
	return true
}

// members is the overlay object's keys that are set.
func (o OverlayPrefs) members() []member {
	var ms []member
	if o.Page != "" {
		ms = append(ms, member{"page", o.Page})
	}
	if o.Mode != "" {
		ms = append(ms, member{"mode", o.Mode})
	}
	if o.Split != 0 {
		ms = append(ms, member{"split", o.Split})
	}
	if o.Collapsed {
		ms = append(ms, member{"collapsed", true})
	}
	return ms
}
