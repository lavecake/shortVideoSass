package service

import (
	"encoding/json"
	"time"
)

type CreditLedgerEntry struct {
	ID            string
	Kind          string
	SpendTypeCode *string
	DeltaCredits  int
	Memo          *string
	Metadata      json.RawMessage
	CreatedAt     time.Time
}
