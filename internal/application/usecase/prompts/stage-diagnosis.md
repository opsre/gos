分析本次发布的阶段日志，给出最可能的原因、支撑证据和按优先级排列的核查建议。confidence 取 0 到 1；枚举值只选一项；无依据的列表留空。

{
  "summary": "一句话说明最可能的失败原因",
  "severity": "error|warning|info",
  "confidence": 0.0,
  "root_causes": [{"category": "credential|network|script|dependency|environment|unknown", "title": "原因标题", "evidence": "依据", "confidence": 0.0}],
  "suggested_actions": [{"priority": "high|medium|low", "action": "处理动作", "owner_hint": "建议处理角色"}],
  "related_log_lines": [{"line_hint": "日志位置或关键词", "text": "相关日志"}],
  "needs_human_review": true
}
