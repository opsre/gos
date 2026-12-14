package usecase

import _ "embed"

//go:embed prompts/common-rules.md
var stageDiagnosisRules string

//go:embed prompts/stage-diagnosis.md
var stageDiagnosisTask string

//go:embed prompts/stage-follow-up.md
var stageFollowUpTask string

// SystemPrompt 只组合编译期资源。日志、追问和对话均留在用户消息中。
func (input AIChatInput) SystemPrompt() string {
	task := stageDiagnosisTask
	if input.Diagnosis != nil || input.Question != "" {
		task = stageFollowUpTask
	}
	return stageDiagnosisRules + "\n" + task
}

// 诊断缓存随实际指令或输出结构变更失效。追问不使用这个缓存。
var defaultStageDiagnosisPromptVersion = hashStageDiagnosisLog(AIChatInput{}.SystemPrompt())
