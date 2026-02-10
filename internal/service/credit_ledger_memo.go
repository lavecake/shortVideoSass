package service

import "fmt"

// Credit ledger spend_type_code values.
//
// Keep these centralized so different features (script parsing, image/video generation, etc.)
// can share consistent ledger semantics.
const (
	CreditLedgerSpendTypeParseJob             = "parse_job"
	CreditLedgerSpendTypeSettingGenerationJob = "setting_generation_job"
	CreditLedgerSpendTypeShotImageJob         = "shot_image_job"
	CreditLedgerSpendTypeShotVideoJob         = "shot_video_job"
)

// Credit ledger memo templates.
//
// These strings are persisted into the credit_ledger table; treat changes as user-visible.
const (
	CreditLedgerMemoTemplateParseJobSpend             = "剧本解析：扣除%d积分"
	CreditLedgerMemoTemplateSettingGenerationJobSpend = "设定图片生成：扣除%d积分"
	CreditLedgerMemoTemplateShotImageJobSpend         = "分镜图片生成：扣除%d积分"
	CreditLedgerMemoTemplateShotVideoJobSpend         = "分镜视频生成：扣除%d积分"
)

func CreditLedgerMemoParseJobSpend(creditsCost int) string {
	return fmt.Sprintf(CreditLedgerMemoTemplateParseJobSpend, creditsCost)
}

func CreditLedgerMemoSettingGenerationJobSpend(creditsCost int) string {
	return fmt.Sprintf(CreditLedgerMemoTemplateSettingGenerationJobSpend, creditsCost)
}

func CreditLedgerMemoShotImageJobSpend(creditsCost int) string {
	return fmt.Sprintf(CreditLedgerMemoTemplateShotImageJobSpend, creditsCost)
}

func CreditLedgerMemoShotVideoJobSpend(creditsCost int) string {
	return fmt.Sprintf(CreditLedgerMemoTemplateShotVideoJobSpend, creditsCost)
}
