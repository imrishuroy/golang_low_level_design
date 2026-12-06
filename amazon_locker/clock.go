package main

import "time"

// timeNow is the clock every expiry check and every "issued at" timestamp
// in this package goes through, instead of calling time.Now() directly.
//
// Why bother? AccessToken.IsExpired() needs to become true 7 *days* from
// now. A test can't (and shouldn't) sleep for a week to exercise that path.
// By routing "now" through this package-level variable, a test can swap in
// a fake clock -- see withFrozenClock in locker_test.go -- fast-forward it
// past the expiry, and assert the pickup/staff flows behave correctly.
// Production code never touches this; it's the one seam we add purely for
// testability.
var timeNow = time.Now
