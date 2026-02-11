package service

import "fmt"

// InsufficientCreditsError indicates the user does not have enough credits to complete an operation.
//
// This is a business error that handlers can map to a dedicated error code.
type InsufficientCreditsError struct {
	Need    int
	Balance int
}

func (e *InsufficientCreditsError) Error() string {
	if e == nil {
		return "insufficient credits"
	}
	if e.Need > 0 {
		return fmt.Sprintf("insufficient credits: need %d, balance %d", e.Need, e.Balance)
	}
	return fmt.Sprintf("insufficient credits: balance %d", e.Balance)
}

