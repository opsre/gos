package execution

import (
	"context"
	"strconv"
	"strings"

	c "gos/internal/domain/capability"
	e "gos/internal/domain/execution"
)

func (j *Jenkins) Observe(ctx context.Context, ref e.Reference) (e.Observation, error) {
	obs := e.Observation{Ref: ref, State: e.Uncertain}
	job := j.jobs[ref.Operation]
	kind, id, ok := strings.Cut(ref.ID, ":")
	if !ok || job == "" || !number.MatchString(id) {
		return obs, e.ErrReference
	}
	if kind == "queue" {
		var q struct {
			Cancelled  bool
			Executable *struct{ Number int64 }
		}
		if err := j.get(ctx, "/queue/item/"+id+"/api/json", &q); err != nil {
			return obs, err
		}
		if q.Cancelled {
			obs.State = e.Cancelled
			obs.Native = "cancelled"
			return obs, nil
		}
		if q.Executable == nil {
			obs.State = e.Queued
			obs.Native = "queued"
			return obs, nil
		}
		if q.Executable.Number < 1 {
			return obs, e.ErrReference
		}
		obs.Ref.ID = "build:" + strconv.FormatInt(q.Executable.Number, 10)
		obs.Ref.Revision = id
		obs.State = e.Running
		obs.Native = "executable"
		return obs, nil
	}
	if kind != "build" || !number.MatchString(ref.Revision) {
		return obs, e.ErrReference
	}
	path := job + "/" + id
	var b struct {
		Building *bool
		Result   string
		QueueID  int64
		Number   int64
	}
	if err := j.get(ctx, path+"/api/json", &b); err != nil {
		return obs, err
	}
	if strconv.FormatInt(b.QueueID, 10) != ref.Revision || strconv.FormatInt(b.Number, 10) != id {
		return obs, e.ErrReference
	}
	obs.Native = b.Result
	switch {
	case b.Building == nil:
	case *b.Building:
		obs.State = e.Running
	case b.Result == "SUCCESS":
		obs.State = e.Succeeded
	case b.Result == "FAILURE" || b.Result == "UNSTABLE" || b.Result == "NOT_BUILT":
		obs.State = e.Failed
	case b.Result == "ABORTED":
		obs.State = e.Cancelled
	}
	var wf struct {
		Stages []struct{ ID, Name, Status string }
	}
	if j.get(ctx, path+"/wfapi/describe", &wf) == nil {
		for _, s := range wf.Stages {
			obs.Steps = append(obs.Steps, c.Step{ID: s.ID, Name: s.Name, State: s.Status})
		}
	}
	return obs, nil
}
