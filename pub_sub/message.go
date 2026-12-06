package main

// Message is the unit delivered to every subscriber when a topic is published.
type Message struct {
	Topic   string
	Payload any
}
