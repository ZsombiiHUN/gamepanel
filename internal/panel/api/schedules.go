package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/ZsombiiHUN/gamepanel/internal/panel/store"
	"github.com/ZsombiiHUN/gamepanel/internal/proto"
)

type taskIn struct {
	Action            string `json:"action" enum:"command,power,backup"`
	Payload           string `json:"payload,omitempty" maxLength:"2000"`
	OffsetSeconds     int    `json:"offset_seconds,omitempty" minimum:"0" maximum:"900"`
	ContinueOnFailure bool   `json:"continue_on_failure,omitempty"`
}
type scheduleBody struct {
	Name           string   `json:"name" minLength:"1" maxLength:"64"`
	Cron           string   `json:"cron" minLength:"9" maxLength:"100" doc:"5 fields (UTC): minute hour day-of-month month day-of-week"`
	Enabled        bool     `json:"enabled"`
	OnlyWhenOnline bool     `json:"only_when_online,omitempty" doc:"skip runs while the server is not running"`
	Tasks          []taskIn `json:"tasks" maxItems:"20"`
}

// toSchedule builds the schedule as saved by author, whose permissions its
// tasks will run with.
func (b scheduleBody) toSchedule(server string, id int64, author store.User) store.Schedule {
	sched := store.Schedule{ID: id, ServerUUID: server, Name: b.Name, Cron: b.Cron, Enabled: b.Enabled, OnlyWhenOnline: b.OnlyWhenOnline, CreatedBy: author.ID}
	for _, t := range b.Tasks {
		sched.Tasks = append(sched.Tasks, store.Task{Action: t.Action, Payload: t.Payload, OffsetSeconds: t.OffsetSeconds, ContinueOnFailure: t.ContinueOnFailure})
	}
	return sched
}

type scheduleCreateIn struct {
	UUID string `path:"uuid" pattern:"^[0-9a-f-]{36}$"`
	Body scheduleBody
}
type scheduleIn struct {
	UUID string `path:"uuid" pattern:"^[0-9a-f-]{36}$"`
	ID   int64  `path:"id"`
}
type scheduleUpdateIn struct {
	UUID string `path:"uuid" pattern:"^[0-9a-f-]{36}$"`
	ID   int64  `path:"id"`
	Body scheduleBody
}
type (
	scheduleOut     struct{ Body store.Schedule }
	scheduleListOut struct{ Body []store.Schedule }
)

func (a *App) registerSchedules(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "listSchedules",
		Method:      "GET",
		Path:        "/servers/{uuid}/schedules",
		Summary:     "List schedules",
	}, a.listSchedules)

	huma.Register(api, huma.Operation{
		OperationID:   "createSchedule",
		Method:        "POST",
		Path:          "/servers/{uuid}/schedules",
		Summary:       "Create a schedule",
		DefaultStatus: 201,
	}, a.createSchedule)

	huma.Register(api, huma.Operation{
		OperationID: "updateSchedule",
		Method:      "PUT",
		Path:        "/servers/{uuid}/schedules/{id}",
		Summary:     "Replace a schedule and its tasks",
	}, a.updateSchedule)

	huma.Register(api, huma.Operation{
		OperationID:   "deleteSchedule",
		Method:        "DELETE",
		Path:          "/servers/{uuid}/schedules/{id}",
		Summary:       "Delete a schedule",
		DefaultStatus: 204,
	}, a.deleteSchedule)

	huma.Register(api, huma.Operation{
		OperationID:   "runSchedule",
		Method:        "POST",
		Path:          "/servers/{uuid}/schedules/{id}/run",
		Summary:       "Run a schedule's tasks now",
		DefaultStatus: 202,
	}, a.handleRunSchedule)
}

// handleRunSchedule serves POST /servers/{uuid}/schedules/{id}/run.
func (a *App) handleRunSchedule(ctx context.Context, in *scheduleIn) (*struct{}, error) {
	user, srv, err := a.authorizeP(ctx, in.UUID, PermSchedulesManage)
	if err != nil {
		return nil, err
	}
	sched, err := a.Store.GetSchedule(ctx, srv.UUID, in.ID)
	if err != nil {
		return nil, huma.Error404NotFound("schedule not found")
	}
	if !a.beginRun(sched.ID) {
		return nil, huma.Error409Conflict("this schedule is already running")
	}
	a.audit(ctx, user, "schedule.run", srv.UUID, sched.Name)
	a.Store.TouchSchedule(ctx, sched.ID)
	// The run outlives this request; keep its values, drop its cancellation.
	go a.runSchedule(context.WithoutCancel(ctx), srv, sched, true)
	return nil, nil
}

// listSchedules serves GET /servers/{uuid}/schedules.
func (a *App) listSchedules(ctx context.Context, in *uuidIn) (*scheduleListOut, error) {
	_, srv, err := a.authorizeP(ctx, in.UUID, PermSchedulesManage)
	if err != nil {
		return nil, err
	}
	l, err := a.Store.ListSchedules(ctx, srv.UUID)
	if err != nil {
		return nil, huma.Error500InternalServerError("db error", err)
	}
	return &scheduleListOut{Body: l}, nil
}

// createSchedule serves POST /servers/{uuid}/schedules.
func (a *App) createSchedule(ctx context.Context, in *scheduleCreateIn) (*scheduleOut, error) {
	user, srv, err := a.authorizeP(ctx, in.UUID, PermSchedulesManage)
	if err != nil {
		return nil, err
	}
	if err := a.checkTaskPerms(ctx, user, srv, in.Body); err != nil {
		return nil, err
	}
	sched, err := a.Store.SaveSchedule(ctx, in.Body.toSchedule(srv.UUID, 0, user))
	if err != nil {
		return nil, userErr(http.StatusUnprocessableEntity, err)
	}
	a.audit(ctx, user, "schedule.create", srv.UUID, sched.Name)
	return &scheduleOut{Body: sched}, nil
}

// updateSchedule serves PUT /servers/{uuid}/schedules/{id}.
func (a *App) updateSchedule(ctx context.Context, in *scheduleUpdateIn) (*scheduleOut, error) {
	user, srv, err := a.authorizeP(ctx, in.UUID, PermSchedulesManage)
	if err != nil {
		return nil, err
	}
	if err := a.checkTaskPerms(ctx, user, srv, in.Body); err != nil {
		return nil, err
	}
	sched, err := a.Store.SaveSchedule(ctx, in.Body.toSchedule(srv.UUID, in.ID, user))
	if errors.Is(err, store.ErrNotFound) {
		return nil, huma.Error404NotFound("schedule not found")
	}
	if err != nil {
		return nil, userErr(http.StatusUnprocessableEntity, err)
	}
	a.audit(ctx, user, "schedule.update", srv.UUID, sched.Name)
	return &scheduleOut{Body: sched}, nil
}

// deleteSchedule serves DELETE /servers/{uuid}/schedules/{id}.
func (a *App) deleteSchedule(ctx context.Context, in *scheduleIn) (*struct{}, error) {
	user, srv, err := a.authorizeP(ctx, in.UUID, PermSchedulesManage)
	if err != nil {
		return nil, err
	}
	// The activity log names the schedule, as create and update do.
	name := fmt.Sprint(in.ID)
	if sc, err := a.Store.GetSchedule(ctx, srv.UUID, in.ID); err == nil {
		name = sc.Name
	}
	if err := a.Store.DeleteSchedule(ctx, srv.UUID, in.ID); err != nil {
		return nil, huma.Error404NotFound("schedule not found")
	}
	a.audit(ctx, user, "schedule.delete", srv.UUID, name)
	return nil, nil
}

// ---- scheduler ----

func (a *App) beginRun(id int64) bool {
	_, loaded := a.running.LoadOrStore(id, struct{}{})
	return !loaded
}

// RunScheduler fires due schedules until ctx ends. Each tick claims due
// schedules atomically in the database, so a firing runs exactly once.
func (a *App) RunScheduler(ctx context.Context, tick time.Duration) {
	t := time.NewTicker(tick)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		due, err := a.Store.ClaimDue(ctx, time.Now())
		if err != nil {
			a.Log.Warn("scheduler: claim failed", "err", err)
			continue
		}
		for _, sched := range due {
			srv, err := a.Store.GetServer(ctx, sched.ServerUUID)
			if err != nil || !a.beginRun(sched.ID) {
				continue // server gone, or the previous run is still going
			}
			go a.runSchedule(ctx, srv, sched, false)
		}
	}
}

// runSchedule executes the tasks in order. A failed task stops the run unless
// it is marked continue_on_failure. manual runs ignore only_when_online.
func (a *App) runSchedule(ctx context.Context, srv store.Server, sched store.Schedule, manual bool) {
	defer a.running.Delete(sched.ID)
	if srv.Suspended {
		a.Store.SetScheduleStatus(ctx, sched.ID, "skipped: the server is suspended")
		return
	}
	if !manual && sched.OnlyWhenOnline && a.Hub.State(srv.UUID) != "running" {
		a.Store.SetScheduleStatus(ctx, sched.ID, "skipped: server was not running")
		return
	}
	if err := a.authorPermits(ctx, srv, sched); err != nil {
		a.Store.SetScheduleStatus(ctx, sched.ID, "skipped: "+failureText(err))
		return
	}
	status := "ok"
	for i, task := range sched.Tasks {
		if task.OffsetSeconds > 0 {
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Duration(task.OffsetSeconds) * time.Second):
			}
		}
		if err := a.runTask(ctx, srv, task); err != nil {
			status = fmt.Sprintf("task %d (%s) failed: %s", i+1, task.Action, failureText(err))
			a.Log.Warn("scheduled task failed", "server", srv.UUID, "schedule", sched.ID, "task", i+1, "err", err)
			if !task.ContinueOnFailure {
				break
			}
		}
	}
	a.Store.SetScheduleStatus(ctx, sched.ID, time.Now().UTC().Format("2006-01-02 15:04 UTC")+" "+status)
}

func (a *App) runTask(ctx context.Context, srv store.Server, task store.Task) error {
	switch task.Action {
	case store.ActionCommand:
		_, err := a.Hub.Request(ctx, srv.NodeID, proto.ReqServerInput, proto.Input{UUID: srv.UUID, Line: task.Payload})
		return err
	case store.ActionPower:
		_, err := a.Hub.Request(ctx, srv.NodeID, proto.ReqServerPower, proto.Power{UUID: srv.UUID, Action: task.Payload})
		return err
	case store.ActionBackup:
		_, done, err := a.startBackup(srv, "", task.Payload, true)
		if err != nil {
			return err
		}
		return <-done
	}
	return fmt.Errorf("unknown action %q", task.Action)
}

// authorPermits checks, at run time, that whoever saved the schedule may still
// do every task in it. Permissions change after a schedule is saved (a
// subuser is removed or loses "power"); the schedule must not keep doing what
// its author no longer could. Schedules saved before authors were recorded
// run with the owner's permissions.
func (a *App) authorPermits(ctx context.Context, srv store.Server, sched store.Schedule) error {
	if sched.CreatedBy == 0 {
		return nil
	}
	user, err := a.Store.GetUser(ctx, sched.CreatedBy)
	if err != nil {
		return &store.UserError{Msg: "the account that saved this schedule no longer exists"}
	}
	perms, _, ok := a.access(ctx, user, srv)
	if !ok {
		return &store.UserError{Msg: user.Email + " no longer has access to this server"}
	}
	for _, task := range sched.Tasks {
		if p := taskPerm(task.Action); !has(perms, p) {
			return &store.UserError{Msg: user.Email + " no longer has the " + p + " permission"}
		}
	}
	return nil
}

// checkTaskPerms refuses tasks the caller could not perform directly.
func (a *App) checkTaskPerms(ctx context.Context, user store.User, srv store.Server, b scheduleBody) error {
	perms, _, _ := a.access(ctx, user, srv)
	for _, t := range b.Tasks {
		if p := taskPerm(t.Action); !has(perms, p) {
			return huma.Error403Forbidden("you cannot schedule a " + t.Action + " task without the " + p + " permission")
		}
	}
	return nil
}
