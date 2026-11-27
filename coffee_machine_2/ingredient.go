package main

import (
	"fmt"
	"sync"
)

// Ingredient tracks the current stock of one ingredient (water, coffee beans, etc.)
// and notifies observers when stock drops below 20% capacity.
//
// Design - Observer Pattern subject: Ingredient is the "publisher". When it detects
// a threshold crossing, it calls every registered IngredientObserver. It knows nothing
// about concrete observers -- only the interface.
//
// Design - Thread Safety: a sync.Mutex guards all mutations to quantity. Without it,
// two concurrent requests could both read "enough stock", both pass validation, and
// both subtract -- resulting in a negative quantity. The mutex makes each read-modify
// write atomic, so only one goroutine changes quantity at a time.
type Ingredient struct {
	mu          sync.Mutex
	name        string
	quantity    int
	maxCapacity int
	observers   []IngredientObserver
}

func NewIngredient(name string, quantity int, maxCapacity int) (*Ingredient, error) {
	if maxCapacity <= 0 || quantity < 0 || quantity > maxCapacity {
		return nil, fmt.Errorf("invalid ingredient quantity or capacity")
	}
	return &Ingredient{
		name:        name,
		quantity:    quantity,
		maxCapacity: maxCapacity,
	}, nil
}

// Name is safe to call without a lock because name never changes after construction.
func (i *Ingredient) Name() string {
	return i.name
}

func (i *Ingredient) Quantity() int {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.quantity
}

func (i *Ingredient) AddObserver(observer IngredientObserver) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.observers = append(i.observers, observer)
}

// Consume subtracts amount from the current stock and fires observers if the level
// just crossed below the 20% threshold.
//
// Why no defer for Unlock here: we must release the lock BEFORE calling observers.
// If we used defer, the lock would be held while each observer runs. If an observer
// tried to call back into Ingredient (e.g. to read Quantity()), it would deadlock
// because the same goroutine cannot acquire a mutex it already holds in Go.
// By releasing the lock first and then calling observers on a snapshot copy, we
// avoid the deadlock and keep the critical section as short as possible.
//
// Threshold logic: we only fire the alert when the level crosses FROM above 20%
// TO at-or-below 20%. Without this "edge trigger" check, every Consume call that
// lands in the low zone would fire an alert, spamming observers. The check
// "oldQuantity > threshold && currentLevel <= threshold" ensures the notification
// fires exactly once per crossing.
func (i *Ingredient) Consume(amount int) error {
	if amount <= 0 {
		return fmt.Errorf("amount must be positive")
	}
	i.mu.Lock()
	if amount > i.quantity {
		i.mu.Unlock()
		return fmt.Errorf("not enough %s", i.name)
	}
	oldQuantity := i.quantity
	i.quantity -= amount
	currentLevel := i.quantity
	threshold := i.maxCapacity / 5 // 20% of max capacity

	// Snapshot the observer list while holding the lock so we can safely iterate
	// after releasing it.
	var toNotify []IngredientObserver
	if oldQuantity > threshold && currentLevel <= threshold {
		toNotify = append(toNotify, i.observers...)
	}
	i.mu.Unlock()

	for _, observer := range toNotify {
		observer.OnIngredientLow(i, currentLevel)
	}
	return nil
}

func (i *Ingredient) Refill(amount int) error {
	if amount <= 0 {
		return fmt.Errorf("amount must be positive")
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	remaining := i.maxCapacity - i.quantity
	if amount >= remaining {
		i.quantity = i.maxCapacity
	} else {
		i.quantity += amount
	}
	return nil
}

func (i *Ingredient) IsAvailable(required int) bool {
	i.mu.Lock()
	defer i.mu.Unlock()
	return required >= 0 && i.quantity >= required
}
