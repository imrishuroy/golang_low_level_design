package main

import "errors"

// Sentinel errors let callers use errors.Is for exact comparison instead of
// parsing error strings, which breaks when messages change.
var (
	ErrInvalidMaxRequests = errors.New("MaxRequests must be a positive integer")
	ErrInvalidWindow      = errors.New("Window must be a positive duration")
	ErrNilStrategy        = errors.New("strategy must not be nil")
)
