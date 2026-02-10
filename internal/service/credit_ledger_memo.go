package service

import "fmt"

// Credit ledger spend_type_code values.
//
// Keep these centralized so different features (script parsing, image/video generation, etc.)
// can share consistent ledger semantics.
const (
	CreditLedgerSpendTypeParseJob = "parse_job"
)

// Credit ledger memo templates.
//
// These strings are persisted into the credit_ledger table; treat changes as user-visible.
const (
	CreditLedgerMemoTemplateParseJobSpend = "剧本解析：扣除%d积分"
)

func CreditLedgerMemoParseJobSpend(creditsCost int) string {
	return fmt.Sprintf(CreditLedgerMemoTemplateParseJobSpend, creditsCost)
}

