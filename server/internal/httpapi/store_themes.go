package httpapi

import (
	"net/http"

	"hokm/server/internal/httpx"
)

// cardTheme is one shop item. The app renders themes from data — colours plus a
// back style — so a new design ships by editing this list and restarting, with
// no app release.
type cardTheme struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Price      int64  `json:"price"`
	Back       string `json:"back"`
	BackBase   string `json:"backBase"`
	BackAccent string `json:"backAccent"`
	FaceTint   string `json:"faceTint"`
	Ink        string `json:"ink"`
}

// cardThemes is the catalog served to the app. IDs are stable: entitlements are
// stored against them.
var cardThemes = []cardTheme{
	{
		ID: "classic", Name: "بسته ساده", Price: 0, Back: "classic",
		BackBase: "#7A1420", BackAccent: "#D8B44A", FaceTint: "#FDFCF7", Ink: "#212121",
	},
	{
		ID: "french", Name: "بسته فرانسوی", Price: 20000, Back: "lattice",
		BackBase: "#12224A", BackAccent: "#E3C46A", FaceTint: "#FBF9F2", Ink: "#1B2436",
	},
	{
		ID: "sorceress", Name: "بسته سوری", Price: 6000, Back: "moon",
		BackBase: "#3B1B4E", BackAccent: "#E0B7FF", FaceTint: "#FBF7FD", Ink: "#2A1533",
	},
	{
		ID: "wizard", Name: "بسته جادوگر", Price: 10000, Back: "wizard",
		BackBase: "#0D3B36", BackAccent: "#8FE3C6", FaceTint: "#F7FBF9", Ink: "#14332E",
	},
	{
		ID: "western", Name: "بسته وستن", Price: 8000, Back: "western",
		BackBase: "#5A3517", BackAccent: "#E9C98B", FaceTint: "#FBF4E6", Ink: "#3A2412",
	},
	{
		// Glamour: black silk, rose gold and a heart. Priced above the rest.
		ID: "yeganeh", Name: "یگانه خاتون", Price: 25000, Back: "glamour",
		BackBase: "#170710", BackAccent: "#E8A0BF", FaceTint: "#FFF6FA", Ink: "#3A0D22",
	},
}

// cardThemesHandler serves the shop catalog.
func cardThemesHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "public, max-age=60")
	httpx.JSON(w, http.StatusOK, map[string]any{
		"themes":  cardThemes,
		"version": 1,
	})
}
