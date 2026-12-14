package usecase

import (
	"regexp"
	"strings"
)

// 整行替换，避免时间戳、多个键值、URL 或签名中含有分隔符时保留部分凭据。
var missingAccessKeyArgument = regexp.MustCompile(`(?i)--access-key(?:-id)?\s+(?:requires? (?:an? )?argument|is (?:missing|required))\b`)
var sensitiveDiagnosisLine = regexp.MustCompile(
	`(?i)password|passwd|\bpwd\b|token|secret|authorization|cookie|api[-_ ]?key|private[-_ ]?key|` +
		`\bbearer\s+\S+|://[^/\s]+@|[?&](?:[\w-]*signature|sig|key|auth)=|` +
		`access[-_ ]?key(?:[-_ ]?id)?["']?\s*[:=]|--access-key(?:-id)?\s+["']?[\w./+-]+|密码\s*[:=：]|密钥\s*[:=：]`)

func sanitizeStageDiagnosisLog(raw string) string {
	lines := strings.Split(raw, "\n")
	inKey := false
	for i, line := range lines {
		// 参数缺失本身是重要的诊断证据，不是参数值。
		check := line
		if strings.Contains(line, "--") {
			check = missingAccessKeyArgument.ReplaceAllString(line, "")
		}
		if strings.Contains(line, "-----BEGIN ") && strings.Contains(line, "PRIVATE KEY-----") {
			inKey = true
		}
		if inKey || sensitiveDiagnosisLine.MatchString(check) {
			lines[i] = "[REDACTED]"
		}
		if inKey && strings.Contains(line, "-----END ") && strings.Contains(line, "PRIVATE KEY-----") {
			inKey = false
		}
	}
	return strings.Join(lines, "\n")
}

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
