package main

import "fmt"

type MilkType int

const (
	Regular MilkType = iota
	Skim
	Almond
)

func (m MilkType) String() string {
	switch m {
	case Regular:
		return "regular"
	case Skim:
		return "skim"
	case Almond:
		return "almond"
	default:
		return fmt.Sprintf("unknown milk type (%d)", m)
	}
}
