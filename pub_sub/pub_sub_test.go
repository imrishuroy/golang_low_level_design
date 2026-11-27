package main

import (
	"testing"
)

func TestBus_Subscribe(t *testing.T) {
	bus := New()
	sub := bus.Subscribe("topic", 1)
	if sub == nil {
		t.Fatal("Subscribe returned nil")
	}
}

func TestBus_Publish_SingleSubscriber(t *testing.T) {
	bus := New()
	sub := bus.Subscribe("orders", 1)

	bus.Publish("orders", "order-1")

	select {
	case msg := <-sub.C():
		if msg.Payload != "order-1" {
			t.Fatalf("want payload %q, got %q", "order-1", msg.Payload)
		}
	default:
		t.Fatal("expected a message but channel was empty")
	}
}

func TestBus_Publish_MultipleSubscribers(t *testing.T) {
	bus := New()
	sub1 := bus.Subscribe("orders", 1)
	sub2 := bus.Subscribe("orders", 1)

	bus.Publish("orders", "broadcast")

	for _, sub := range []*Subscription{sub1, sub2} {
		select {
		case msg := <-sub.C():
			if msg.Payload != "broadcast" {
				t.Fatalf("want payload %q, got %q", "broadcast", msg.Payload)
			}
		default:
			t.Fatal("expected a message on subscriber but channel was empty")
		}
	}
}

func TestBus_Publish_TopicIsolation(t *testing.T) {
	bus := New()
	subA := bus.Subscribe("a", 1)
	subB := bus.Subscribe("b", 1)

	bus.Publish("a", "for-a-only")

	// subA must receive.
	select {
	case <-subA.C():
	default:
		t.Fatal("subA expected a message but channel was empty")
	}

	// subB must NOT receive anything.
	select {
	case msg := <-subB.C():
		t.Fatalf("subB should not have received a message, got %v", msg)
	default:
	}
}

func TestBus_Unsubscribe_SkipsDelivery(t *testing.T) {
	bus := New()
	// Unbuffered channel: without unsubscribe, Publish would block waiting for a reader.
	// With done closed and no reader, only the <-sub.done case is ready in select,
	// so Publish skips delivery deterministically.
	sub := bus.Subscribe("orders", 0)
	sub.Unsubscribe()
	bus.Publish("orders", "should-not-arrive")

	select {
	case msg := <-sub.C():
		t.Fatalf("unsubscribed subscriber should not receive messages, got %v", msg)
	default:
	}
}

func TestBus_Publish_ReturnsTrue(t *testing.T) {
	bus := New()
	bus.Subscribe("x", 1)
	if ok := bus.Publish("x", "v"); !ok {
		t.Fatal("Publish should return true on an open bus")
	}
}

func TestBus_Publish_ReturnsFalseWhenClosed(t *testing.T) {
	bus := New()
	bus.Subscribe("x", 1)
	bus.closed = true // set directly; no Close() method on Bus
	if ok := bus.Publish("x", "v"); ok {
		t.Fatal("Publish should return false on a closed bus")
	}
}

func TestBus_MessageContents(t *testing.T) {
	bus := New()
	sub := bus.Subscribe("events", 1)

	bus.Publish("events", 42)

	select {
	case msg := <-sub.C():
		if msg.Topic != "events" {
			t.Fatalf("want topic %q, got %q", "events", msg.Topic)
		}
		if msg.Payload != 42 {
			t.Fatalf("want payload %v, got %v", 42, msg.Payload)
		}
	default:
		t.Fatal("expected a message but channel was empty")
	}
}
