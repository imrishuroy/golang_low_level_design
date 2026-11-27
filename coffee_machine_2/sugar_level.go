package main

import "fmt"

type SugarLevel int

const (
	None SugarLevel = iota
	Low
	Medium
	High
)

func (s SugarLevel) String() string {
	switch s {
	case None:
		return "none"
	case Low:
		return "low"
	case Medium:
		return "medium"
	case High:
		return "high"
	default:
		return fmt.Sprintf("unknown sugar level (%d)", s)
	}
}
