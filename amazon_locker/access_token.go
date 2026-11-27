package main

import "time"

// AccessTokenTTL is how long a generated code stays valid before it
// expires. Straight from the requirements: "Access tokens expire after 7
// days."
const AccessTokenTTL = 7 * 24 * time.Hour

// AccessToken is a bearer token for exactly one Compartment. It's tempting
// to think of the access code as "just a string field" on Package or
// Compartment, but it's really its own concept: a token that grants access
// until a specific time. Making it a first-class entity means it -- not
// Locker, not Compartment -- owns the expiration rule and enforces it via
// IsExpired(). That's the same Information Expert principle as Compartment
// owning its own occupancy.
type AccessToken struct {
	code        string
	expiresAt   time.Time
	compartment *Compartment
}

// NewAccessToken creates a token for the given compartment, valid until
// expiresAt.
func NewAccessToken(code string, expiresAt time.Time, compartment *Compartment) *AccessToken {
	return &AccessToken{
		code:        code,
		expiresAt:   expiresAt,
		compartment: compartment,
	}
}

// IsExpired reports whether this token can no longer be redeemed for
// pickup. Note this uses timeNow() (see clock.go), not time.Now() directly,
// so tests can fast-forward past the 7-day window without sleeping.
func (a *AccessToken) IsExpired() bool {
	return !timeNow().Before(a.expiresAt)
}

// Compartment returns the compartment this token unlocks.
func (a *AccessToken) Compartment() *Compartment {
	return a.compartment
}

// Code returns the code the customer types in to redeem this token.
func (a *AccessToken) Code() string {
	return a.code
}

// ExpiresAt returns the moment this token stops being valid. Mostly useful
// for displaying "your code expires on <date>" to a caller.
func (a *AccessToken) ExpiresAt() time.Time {
	return a.expiresAt
}
