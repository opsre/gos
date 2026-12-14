package usecase

import (
	"gos/internal/support/logfilter"
)

func sanitizeStageDiagnosisLog(raw string) string { return logfilter.Redact(raw) }

// 同时处理新响应和历史记录；旧诊断会作为追问上下文再次发送。
func redactDiagnosisDetails(actions []StageDiagnosisAction, lines []StageDiagnosisLogLine) {
	for i := range actions {
		actions[i].Priority = sanitizeStageDiagnosisLog(actions[i].Priority)
		actions[i].Action = sanitizeStageDiagnosisLog(actions[i].Action)
		actions[i].OwnerHint = sanitizeStageDiagnosisLog(actions[i].OwnerHint)
	}
	for i := range lines {
		lines[i].LineHint = sanitizeStageDiagnosisLog(lines[i].LineHint)
		lines[i].Text = sanitizeStageDiagnosisLog(lines[i].Text)
	}
}

func redactDiagnosisResult(result *StageDiagnosisResult) {
	result.Summary = sanitizeStageDiagnosisLog(result.Summary)
	result.Severity = sanitizeStageDiagnosisLog(result.Severity)
	for i := range result.RootCauses {
		cause := &result.RootCauses[i]
		cause.Category = sanitizeStageDiagnosisLog(cause.Category)
		cause.Title = sanitizeStageDiagnosisLog(cause.Title)
		cause.Evidence = sanitizeStageDiagnosisLog(cause.Evidence)
	}
	redactDiagnosisDetails(result.SuggestedActions, result.RelatedLogLines)
}
