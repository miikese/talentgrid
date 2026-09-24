package models

import "time"

type UserRole string

const (
	RoleTalent UserRole = "talent"
	RoleClient UserRole = "client"
	RoleAdmin  UserRole = "admin"
)

type AvailabilityStatus string

const (
	AvailabilityOpen        AvailabilityStatus = "open"
	AvailabilityEngaged     AvailabilityStatus = "engaged"
	AvailabilityUnavailable AvailabilityStatus = "unavailable"
)

// User mirrors the `users` table. Fields with `json:"-"` are never
// serialized in API responses (password hash, raw phone number) —
// phone is only ever exposed through the contact-request flow.
type User struct {
	ID                   string             `json:"id"`
	Email                string             `json:"email"`
	Phone                string             `json:"-"`
	PasswordHash         string             `json:"-"`
	FullName             string             `json:"full_name"`
	Role                 UserRole           `json:"role"`
	Bio                  string             `json:"bio,omitempty"`
	Location             string             `json:"location,omitempty"`
	RemotePreference     string             `json:"remote_preference,omitempty"`
	Availability         AvailabilityStatus `json:"availability"`
	RateMin              *float64           `json:"rate_min,omitempty"`
	RateMax              *float64           `json:"rate_max,omitempty"`
	RateType             string             `json:"rate_type,omitempty"`
	ProfileCompleteness  int16              `json:"profile_completeness"`
	AvatarURL            string             `json:"avatar_url,omitempty"`
	IsActive             bool               `json:"is_active"`
	CreatedAt            time.Time          `json:"created_at"`
	UpdatedAt            time.Time          `json:"updated_at"`
}
