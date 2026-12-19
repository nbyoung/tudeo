package vector

// theme holds the slots the vector renderer reads. It stands in for the theme that a214's Env.Theme will carry;
// the values are the Tableaux technical theme's, from the composite mock cut (BRAND and THEME in make.py).
type theme struct {
	Background string // the ground, and the plain SVG's ground
	Panel      string // a DOT node's fill
	Rule       string // a DOT node's outline and every edge
	Text       string // labels
	Margin     float64
	// DOT's default type sizes in points, before the diagram scales to the stage.
	NodeFont, EdgeFont float64
}

// standIn returns the stand-in theme; a214's Env.Theme replaces this function.
func standIn() theme {
	return theme{
		Background: "#212326", // sheet-paper-dark
		Panel:      "#1C1D1F", // rule-ink
		Rule:       "#E6E6E3", // rule-ink-dark
		Text:       "#E6E6E3", // rule-ink-dark
		Margin:     0.06,
		NodeFont:   26,
		EdgeFont:   24,
	}
}

// digest names the slots in the visual key, until a214 supplies the theme's own digest (S13).
func (t theme) digest() string {
	return t.Background + t.Panel + t.Rule + t.Text
}
