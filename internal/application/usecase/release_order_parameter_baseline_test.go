package usecase

import (
	"testing"
	"time"

	appdomain "gos/internal/domain/application"
	domain "gos/internal/domain/release"
)

func TestReleaseParameterBaseline(t *testing.T) {
	const ci, cd = domain.PipelineScopeCI, domain.PipelineScopeCD
	const fileURL = "https://files.invalid/server.jar"
	manager, _ := newReleaseOrderManagerForCancelTest(t)
	params := []domain.ReleaseTemplateParam{
		{PipelineScope: ci, ParamKey: "image_tag", ExecutorParamName: "CI_TAG", ValueSource: domain.TemplateParamValueSourceReleaseInput},
		{PipelineScope: ci, ParamKey: "gos_artifact_url", ExecutorParamName: "UPLOAD", ValueSource: domain.TemplateParamValueSourceReleaseInput},
		{PipelineScope: cd, ParamKey: "image_tag", ExecutorParamName: "CD_TAG", ValueSource: domain.TemplateParamValueSourceFixed, FixedValue: "cd-tag"},
		{PipelineScope: cd, ParamKey: "target", ExecutorParamName: "TARGET", ValueSource: domain.TemplateParamValueSourceBuiltin, SourceParamKey: "image_tag"},
		{PipelineScope: cd, ParamKey: "file", ExecutorParamName: "DOWNLOAD", ValueSource: domain.TemplateParamValueSourceCIParam, SourceParamKey: "gos_artifact_url"},
	}
	input := []CreateReleaseOrderParamInput{
		{PipelineScope: ci, ParamKey: "image_tag", ExecutorParamName: "CI_TAG", ParamValue: "ci-tag"},
		{PipelineScope: ci, ParamKey: "gos_artifact_url", ExecutorParamName: "UPLOAD", ParamValue: fileURL},
	}
	resolved, err := manager.materializeCreateTemplateParams(t.Context(), appdomain.Application{}, params, input, "test", "", "", "order-tag", "")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	executions := []domain.ReleaseOrderExecution{
		testReleaseExecution("order", "ci", ci, domain.ExecutionStatusSuccess, now),
		testReleaseExecution("order", "cd", cd, domain.ExecutionStatusPending, now),
	}
	saved, err := manager.buildCreateParams("order", now, resolved, executions)
	if err != nil {
		t.Fatal(err)
	}
	order := domain.ReleaseOrder{ID: "order", ImageTag: "order-tag"}
	// 无模板 ID 时只观察已物化的参数表单，不再加载模板补值。
	form, err := manager.buildJenkinsExecutionParams(t.Context(), order, executions[1], saved, executions)
	if err != nil {
		t.Fatal(err)
	}
	if form["TARGET"] != "cd-tag" || form["DOWNLOAD"] != fileURL || len(form) != 3 {
		t.Fatalf("unexpected CD form: %v", form)
	}
	if got := manager.resolveArgoCDImageVersion(order, saved, executions); got != "ci-tag" {
		t.Fatalf("ArgoCD version=%q, want CI value", got)
	}
	executions[0].BuildURL = "https://jenkins.invalid/job/demo/42/"
	if got := manager.resolveArgoCDImageVersion(order, nil, executions); got != "42" {
		t.Fatalf("ArgoCD fallback=%q, want build number", got)
	}
}
