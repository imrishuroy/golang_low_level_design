package main

import (
	"fmt"
	"sync"
	"time"
)

func main() {
	bus := New()

	// Two subscribers on "orders", one on "payments".
	// Buffered (size 4) so Publish never blocks in this demo.
	orders1 := bus.Subscribe("orders", 4)
	orders2 := bus.Subscribe("orders", 4)
	payments := bus.Subscribe("payments", 4)

	var wg sync.WaitGroup

	// orders1 goroutine: receives until Done.
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case msg := <-orders1.C():
				fmt.Printf("[orders1] received: %v\n", msg.Payload)
			case <-orders1.Done():
				fmt.Println("[orders1] unsubscribed, stopping")
				return
			}
		}
	}()

	// orders2 goroutine: receives until Done.
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case msg := <-orders2.C():
				fmt.Printf("[orders2] received: %v\n", msg.Payload)
			case <-orders2.Done():
				fmt.Println("[orders2] unsubscribed, stopping")
				return
			}
		}
	}()

	// payments goroutine: receives until Done.
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case msg := <-payments.C():
				fmt.Printf("[payments] received: %v\n", msg.Payload)
			case <-payments.Done():
				fmt.Println("[payments] unsubscribed, stopping")
				return
			}
		}
	}()

	// Publish two orders — both orders1 and orders2 receive each.
	bus.Publish("orders", "order-001")
	bus.Publish("orders", "order-002")

	// Publish one payment — only the payments subscriber receives it.
	bus.Publish("payments", "payment-100")

	// Let goroutines drain the buffered channels before we start signalling Done.
	// In a real app goroutines run indefinitely; here we give them a moment to
	// process the queued messages before we shut down.
	time.Sleep(10 * time.Millisecond)

	// Unsubscribe orders2 first. Its goroutine exits via Done().
	orders2.Unsubscribe()

	// Publish another order — only orders1 receives it now (orders2 is done).
	bus.Publish("orders", "order-003")

	// Let orders1 and payments drain their channels before shutting down.
	time.Sleep(10 * time.Millisecond)

	// Shut down the remaining subscribers.
	orders1.Unsubscribe()
	payments.Unsubscribe()

	wg.Wait()
	fmt.Println("done")
}
