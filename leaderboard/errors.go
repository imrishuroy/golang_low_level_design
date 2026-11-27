// errors.go defines sentinel errors for the leaderboard package.
// Callers use errors.Is to match these without coupling to error message strings.
package main

import "errors"

var (
	ErrPlayerAlreadyExists = errors.New("player already exists")
	ErrPlayerNotFound      = errors.New("player not found")
	ErrInvalidInput        = errors.New("invalid input")
)
