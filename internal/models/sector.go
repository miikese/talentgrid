package models

type Sector struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug"`
}

type Subsector struct {
	ID       int    `json:"id"`
	SectorID int    `json:"sector_id"`
	Name     string `json:"name"`
	Slug     string `json:"slug"`
}
