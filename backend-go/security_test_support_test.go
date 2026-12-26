package main

// Tests run many sign-ups from 127.0.0.1 and use local fake homeservers.
func init() {
	ipRateLimitMax = 1 << 30
	allowPrivateHomeservers = true
}
