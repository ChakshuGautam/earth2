package core

import (
	"encoding/json"
	"fmt"
	"os"
)

// Settings holds every input to a world build. One seed plus one settings file
// completely determines the output.
type Settings struct {
	Seed              string   `json:"seed"`
	CellsFreq         int      `json:"cells_freq"`       // geodesic frequency n, cells = 10n^2+2
	Plates            int      `json:"plates"`           // number of tectonic plates
	LandShare         float64  `json:"land_share"`       // target fraction of cells above sea level
	MaxLandLat        float64  `json:"max_land_lat"`     // no land above this |latitude|
	LapseRate         float64  `json:"lapse_rate"`       // deg C per km of elevation
	UpliftFadeKm      float64  `json:"uplift_fade_km"`   // how far collision uplift reaches
	Settlements       int      `json:"settlements"`      // number of settlements / language communities
	Countries         int      `json:"countries"`        // number of countries
	LanguageYears     int      `json:"language_years"`   // length of the language history
	StepYears         int      `json:"step_years"`       // simulation step
	ChangeRate        float64  `json:"change_rate"`      // probability a community innovates a sound change per step
	ContactRate       float64  `json:"contact_rate"`     // contact probability for a median-cost neighbour per step
	ContactScaleKm    float64  `json:"contact_scale_km"` // absolute travel-cost scale of contact (used when contact_spread is 0)
	ContactSpread     float64  `json:"contact_spread"`   // relative contact reach: scale = contact_spread * median neighbour travel cost
	SpreadFraction    float64  `json:"spread_fraction"`  // fraction of the era used to reach the farthest community
	OriginLon         *float64 `json:"origin_lon,omitempty"`
	OriginLat         *float64 `json:"origin_lat,omitempty"`
	OriginCommunity   int      `json:"origin_community"`   // -1 picks the best-scoring community
	LanguageThreshold float64  `json:"language_threshold"` // mean sound distance below which communities share a language
	FamilyThreshold   float64  `json:"family_threshold"`   // wider limit defining a family
	FlatControl       bool     `json:"flat_control"`       // control planet: no mountains, no sea
	PopulationTotal   float64  `json:"population_total"`   // total population, 0 = scale with settlement count
	DistrictScale     float64  `json:"district_scale"`     // districts in the largest country = district_scale * settlements
	MountainElevKm    float64  `json:"mountain_elev_km"`   // elevation above sea level counted as mountain
	Variant           string   `json:"variant,omitempty"`  // informational label, e.g. "lab", "published"
}

// DefaultSettings returns the published-world defaults described in the design.
func DefaultSettings() Settings {
	return Settings{
		Seed:              "earth2",
		CellsFreq:         141, // 198,812 cells
		Plates:            14,
		LandShare:         0.29,
		MaxLandLat:        80,
		LapseRate:         6.5,
		UpliftFadeKm:      500,
		Settlements:       3000,
		Countries:         12,
		LanguageYears:     8000,
		StepYears:         100,
		ChangeRate:        0.001,
		ContactRate:       0.99,
		ContactScaleKm:    0,
		ContactSpread:     0.3,
		SpreadFraction:    0.5,
		OriginCommunity:   -1,
		LanguageThreshold: 0.35,
		FamilyThreshold:   0.60,
		PopulationTotal:   0,
		DistrictScale:     0.17,
		MountainElevKm:    1.5,
	}
}

// LabSettings returns the in-browser settings: about 10,000 cells, 300
// communities, 12 countries.
func LabSettings(seed string) Settings {
	s := DefaultSettings()
	s.Seed = seed
	s.CellsFreq = 32 // 10,242 cells
	s.Settlements = 300
	s.PopulationTotal = 80_000_000
	s.Variant = "lab"
	s.ChangeRate = 0.01
	s.ContactRate = 0.85
	s.ContactSpread = 0.4
	return s
}

// PhoneSettings returns the mobile Lab settings: about 5,000 cells.
func PhoneSettings(seed string) Settings {
	s := LabSettings(seed)
	s.CellsFreq = 22 // 4,842 cells
	s.Settlements = 160
	s.Variant = "phone"
	return s
}

// PublishedSettings returns the settings for official world builds.
func PublishedSettings(seed string) Settings {
	s := DefaultSettings()
	s.Seed = seed
	s.Variant = "published"
	return s
}

// LoadSettings reads a JSON settings file, starting from the defaults so
// partial files work.
func LoadSettings(path string) (Settings, error) {
	s := DefaultSettings()
	data, err := os.ReadFile(path)
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(data, &s); err != nil {
		return s, fmt.Errorf("parse settings %s: %w", path, err)
	}
	return s, nil
}

// Validate checks that settings are in sane ranges.
func (s Settings) Validate() error {
	if s.Seed == "" {
		return fmt.Errorf("seed is required")
	}
	if s.CellsFreq < 2 {
		return fmt.Errorf("cells_freq must be >= 2")
	}
	if s.Plates < 2 {
		return fmt.Errorf("plates must be >= 2")
	}
	if s.LandShare < 0 || s.LandShare > 1 {
		return fmt.Errorf("land_share must be within [0,1]")
	}
	if s.FlatControl && s.LandShare < 1 {
		// The control planet has no sea: land share is forced to 1.
	}
	if s.Settlements < 2 {
		return fmt.Errorf("settlements must be >= 2")
	}
	if s.Countries < 1 || s.Countries > s.Settlements {
		return fmt.Errorf("countries must be within [1, settlements]")
	}
	if s.StepYears <= 0 || s.LanguageYears <= 0 || s.LanguageYears%s.StepYears != 0 {
		return fmt.Errorf("language_years must be a positive multiple of step_years")
	}
	if s.LanguageThreshold <= 0 || s.LanguageThreshold >= 1 {
		return fmt.Errorf("language_threshold must be within (0,1)")
	}
	if s.FamilyThreshold < s.LanguageThreshold || s.FamilyThreshold > 1 {
		return fmt.Errorf("family_threshold must be within [language_threshold, 1]")
	}
	if s.ChangeRate < 0 || s.ContactRate < 0 {
		return fmt.Errorf("rates must be non-negative")
	}
	return nil
}

// NumSteps is the number of simulation steps in the language history.
func (s Settings) NumSteps() int { return s.LanguageYears / s.StepYears }

// YearOfStep maps step 0..NumSteps to a calendar year (step NumSteps is 0).
func (s Settings) YearOfStep(step int) int {
	return -s.LanguageYears + step*s.StepYears
}

// StepOfYear maps a calendar year to the nearest step at or before it.
func (s Settings) StepOfYear(year int) int {
	st := (year + s.LanguageYears) / s.StepYears
	if st < 0 {
		st = 0
	}
	if st > s.NumSteps() {
		st = s.NumSteps()
	}
	return st
}
