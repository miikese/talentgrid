package handlers

import (
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type CatalogHandler struct {
	DB *pgxpool.Pool
}

func NewCatalogHandler(db *pgxpool.Pool) *CatalogHandler {
	return &CatalogHandler{DB: db}
}

type subsectorOut struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug"`
}

type sectorOut struct {
	ID         int            `json:"id"`
	Name       string         `json:"name"`
	Slug       string         `json:"slug"`
	Subsectors []subsectorOut `json:"subsectors"`
}

// ListSectors returns every sector with its subsectors nested inside —
// this is what drives the "browse by sector" pages on the frontend.
func (h *CatalogHandler) ListSectors(w http.ResponseWriter, r *http.Request) {
	rows, err := h.DB.Query(r.Context(), `
		SELECT id, name, slug FROM sectors ORDER BY name
	`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not fetch sectors")
		return
	}
	defer rows.Close()

	sectors := []sectorOut{}
	sectorIndex := map[int]int{} // sector id -> index in sectors slice

	for rows.Next() {
		var s sectorOut
		if err := rows.Scan(&s.ID, &s.Name, &s.Slug); err != nil {
			writeError(w, http.StatusInternalServerError, "could not read sector row")
			return
		}
		s.Subsectors = []subsectorOut{}
		sectorIndex[s.ID] = len(sectors)
		sectors = append(sectors, s)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "could not fetch sectors")
		return
	}

	subRows, err := h.DB.Query(r.Context(), `
		SELECT id, sector_id, name, slug FROM subsectors ORDER BY name
	`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not fetch subsectors")
		return
	}
	defer subRows.Close()

	for subRows.Next() {
		var sub subsectorOut
		var sectorID int
		if err := subRows.Scan(&sub.ID, &sectorID, &sub.Name, &sub.Slug); err != nil {
			writeError(w, http.StatusInternalServerError, "could not read subsector row")
			return
		}
		if idx, ok := sectorIndex[sectorID]; ok {
			sectors[idx].Subsectors = append(sectors[idx].Subsectors, sub)
		}
	}
	if err := subRows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "could not fetch subsectors")
		return
	}

	writeJSON(w, http.StatusOK, sectors)
}

type skillOut struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// ListSkills returns skills, optionally filtered with ?search=<text>
// (case-insensitive partial match) for a skill-tag autocomplete input.
func (h *CatalogHandler) ListSkills(w http.ResponseWriter, r *http.Request) {
	search := strings.TrimSpace(r.URL.Query().Get("search"))

	var (
		rows pgx.Rows
		err  error
	)

	if search != "" {
		rows, err = h.DB.Query(r.Context(), `
			SELECT id, name FROM skills WHERE name ILIKE '%' || $1 || '%' ORDER BY name LIMIT 50
		`, search)
	} else {
		rows, err = h.DB.Query(r.Context(), `
			SELECT id, name FROM skills ORDER BY name
		`)
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not fetch skills")
		return
	}
	defer rows.Close()

	skills := []skillOut{}
	for rows.Next() {
		var sk skillOut
		if err := rows.Scan(&sk.ID, &sk.Name); err != nil {
			writeError(w, http.StatusInternalServerError, "could not read skill row")
			return
		}
		skills = append(skills, sk)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "could not fetch skills")
		return
	}

	writeJSON(w, http.StatusOK, skills)
}
