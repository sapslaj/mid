package resource

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"github.com/sapslaj/mid/agent/rpc"
	"github.com/sapslaj/mid/pkg/pdiff"
	p "github.com/sapslaj/mid/pkg/providerfw"
	"github.com/sapslaj/mid/pkg/providerfw/infer"
	"github.com/sapslaj/mid/pkg/ptr"
	"github.com/sapslaj/mid/pkg/telemetry"
	"github.com/sapslaj/mid/provider/executor"
	"github.com/sapslaj/mid/provider/midtypes"
)

type Dnf struct{}

type DnfArgs struct {
	Name            *string                  `pulumi:"name,optional"`
	Names           *[]string                `pulumi:"names,optional"`
	Ensure          *string                  `pulumi:"ensure,optional"`
	AllowDowngrade  *bool                    `pulumi:"allowDowngrade,optional"`
	Allowerasing    *bool                    `pulumi:"allowerasing,optional"`
	Autoremove      *bool                    `pulumi:"autoremove,optional"`
	Best            *bool                    `pulumi:"best,optional"`
	Bugfix          *bool                    `pulumi:"bugfix,optional"`
	Cacheonly       *bool                    `pulumi:"cacheonly,optional"`
	ConfFile        *string                  `pulumi:"confFile,optional"`
	DisableExcludes *string                  `pulumi:"disableExcludes,optional"`
	DisableGpgCheck *bool                    `pulumi:"disableGpgCheck,optional"`
	DisablePlugin   *[]string                `pulumi:"disablePlugin,optional"`
	Disablerepo     *[]string                `pulumi:"disablerepo,optional"`
	EnablePlugin    *[]string                `pulumi:"enablePlugin,optional"`
	Enablerepo      *[]string                `pulumi:"enablerepo,optional"`
	Exclude         *[]string                `pulumi:"exclude,optional"`
	InstallWeakDeps *bool                    `pulumi:"installWeakDeps,optional"`
	LockTimeout     *int                     `pulumi:"lockTimeout,optional"`
	Nobest          *bool                    `pulumi:"nobest,optional"`
	Releasever      *string                  `pulumi:"releasever,optional"`
	Security        *bool                    `pulumi:"security,optional"`
	SkipBroken      *bool                    `pulumi:"skipBroken,optional"`
	Sslverify       *bool                    `pulumi:"sslverify,optional"`
	UpdateCache     *bool                    `pulumi:"updateCache,optional"`
	UpdateOnly      *bool                    `pulumi:"updateOnly,optional"`
	ValidateCerts   *bool                    `pulumi:"validateCerts,optional"`
	Connection      *midtypes.Connection     `pulumi:"connection,optional"`
	Config          *midtypes.ResourceConfig `pulumi:"config,optional"`
	Triggers        *midtypes.TriggersInput  `pulumi:"triggers,optional"`
}

type DnfState struct {
	DnfArgs
	PackagesTracked []string                `pulumi:"packagesTracked"`
	Triggers        midtypes.TriggersOutput `pulumi:"triggers"`
}

func (r Dnf) canAssumeEnsure(inputs DnfArgs) bool {
	if ptr.AnyNonNils(
		inputs.Name,
		inputs.Names,
	) {
		return true
	}

	return !ptr.AnyNonNils(
		inputs.Autoremove,
		inputs.UpdateCache,
	)
}

func (r Dnf) isAbsent(ensure *string) bool {
	return ensure != nil && (*ensure == "absent" || *ensure == "removed")
}

func (r Dnf) argsToTaskParameters(inputs DnfArgs) rpc.DnfArgs {
	args := rpc.DnfArgs{
		Names:           ptr.From(inputs.Names),
		State:           ptr.From(inputs.Ensure),
		AllowDowngrade:  ptr.From(inputs.AllowDowngrade),
		Allowerasing:    ptr.From(inputs.Allowerasing),
		Autoremove:      ptr.From(inputs.Autoremove),
		Best:            inputs.Best,
		Bugfix:          ptr.From(inputs.Bugfix),
		Cacheonly:       ptr.From(inputs.Cacheonly),
		ConfFile:        ptr.From(inputs.ConfFile),
		DisableExcludes: ptr.From(inputs.DisableExcludes),
		DisableGpgCheck: ptr.From(inputs.DisableGpgCheck),
		DisablePlugin:   ptr.From(inputs.DisablePlugin),
		Disablerepo:     ptr.From(inputs.Disablerepo),
		EnablePlugin:    ptr.From(inputs.EnablePlugin),
		Enablerepo:      ptr.From(inputs.Enablerepo),
		Exclude:         ptr.From(inputs.Exclude),
		InstallWeakDeps: inputs.InstallWeakDeps,
		LockTimeout:     ptr.FromDefault(inputs.LockTimeout, 30),
		Nobest:          inputs.Nobest,
		Releasever:      ptr.From(inputs.Releasever),
		Security:        ptr.From(inputs.Security),
		SkipBroken:      ptr.From(inputs.SkipBroken),
		Sslverify:       inputs.Sslverify,
		UpdateCache:     ptr.From(inputs.UpdateCache),
		UpdateOnly:      ptr.From(inputs.UpdateOnly),
		ValidateCerts:   inputs.ValidateCerts,
	}

	switch args.State {
	case "installed":
		args.State = "present"
	case "removed":
		args.State = "absent"
	}

	if inputs.Name != nil && inputs.Names == nil {
		args.Names = []string{*inputs.Name}
	}

	return args
}

func (r Dnf) updateState(olds DnfState, news DnfArgs, changed bool) DnfState {
	olds.DnfArgs = news
	if olds.Ensure == nil && r.canAssumeEnsure(news) {
		olds.Ensure = ptr.Of("present")
	}
	olds.Triggers = midtypes.UpdateTriggerState(olds.Triggers, news.Triggers, changed)
	return olds
}

func (r Dnf) runDnf(
	ctx context.Context,
	connection midtypes.Connection,
	config midtypes.ResourceConfig,
	args rpc.DnfArgs,
	dryRun bool,
) (rpc.DnfResult, error) {
	ctx, span := Tracer.Start(ctx, "mid/provider/resource/Dnf.runDnf", trace.WithAttributes(
		telemetry.OtelJSON("args", args),
		attribute.Bool("dry_run", dryRun),
	))
	defer span.End()

	if connection.Host != nil {
		span.SetAttributes(
			attribute.String("connection.host", *connection.Host),
		)
	}

	args.Check = dryRun

	if executor.PreviewUnreachable(ctx, connection, config, dryRun) {
		span.SetAttributes(attribute.Bool("unreachable", true))
		span.SetStatus(codes.Ok, "")
		return rpc.DnfResult{Changed: true}, nil
	}

	var result rpc.DnfResult
	var err error
	for attempt := 1; attempt < 10; attempt++ {
		attemptCtx, attemptSpan := Tracer.Start(ctx, "mid/provider/resource/Dnf.runDnf:Attempt", trace.WithAttributes(
			attribute.Int("retry.attempt", attempt),
		))

		var callResult rpc.RPCResult[rpc.DnfResult]
		callResult, err = executor.CallAgent[rpc.DnfArgs, rpc.DnfResult](
			attemptCtx,
			connection,
			config,
			rpc.RPCCall[rpc.DnfArgs]{
				RPCFunction: rpc.RPCDnf,
				Args:        args,
			},
		)
		if err != nil {
			attemptSpan.End()
			if errors.Is(err, executor.ErrUnreachable) && dryRun {
				span.SetAttributes(attribute.Bool("unreachable", true))
				span.SetStatus(codes.Ok, "")
				return rpc.DnfResult{Changed: true}, nil
			}
			span.SetStatus(codes.Error, err.Error())
			return rpc.DnfResult{Changed: true}, err
		}

		result = callResult.Result
		if callResult.Error == "" {
			attemptSpan.SetStatus(codes.Ok, "")
			attemptSpan.End()
			span.SetStatus(codes.Ok, "")
			return result, nil
		}

		err = fmt.Errorf("running dnf failed: %s", callResult.Error)
		attemptSpan.SetStatus(codes.Error, err.Error())
		attemptSpan.End()

		if !r.isRetryableError(callResult.Error) {
			break
		}

		time.Sleep(time.Duration(attempt) * 10 * time.Second)
	}

	span.SetStatus(codes.Error, err.Error())
	return result, err
}

func (r Dnf) isRetryableError(msg string) bool {
	for _, substr := range []string{
		"waiting for dnf lock",
		"Waiting for process with pid",
		"Failed to obtain the transaction lock",
		"another copy is running",
		"Waiting for a lock",
		"rpmdb open failed",
		"can't create transaction lock",
	} {
		if strings.Contains(msg, substr) {
			return true
		}
	}
	return false
}

func (r Dnf) Diff(ctx context.Context, req infer.DiffRequest[DnfArgs, DnfState]) (infer.DiffResponse, error) {
	ctx, span := Tracer.Start(ctx, "mid/provider/resource/Dnf.Diff", trace.WithAttributes(
		attribute.String("pulumi.operation", "diff"),
		attribute.String("pulumi.type", "mid:resource:Dnf"),
		attribute.String("pulumi.id", req.ID),
		telemetry.OtelJSON("pulumi.inputs", req.Inputs),
		telemetry.OtelJSON("pulumi.state", req.State),
	))
	defer span.End()

	diff := p.DiffResponse{
		DetailedDiff:        map[string]p.PropertyDiff{},
		DeleteBeforeReplace: true,
	}

	diff = pdiff.MergeDiffResponses(
		diff,
		pdiff.DiffAllAttributesExcept(req.Inputs, req.State, []string{
			"connection",
			"config",
			"triggers",
		}),
		midtypes.DiffTriggers(req.State, req.Inputs),
	)

	span.SetAttributes(telemetry.OtelJSON("pulumi.diff", diff))
	span.SetStatus(codes.Ok, "")
	return diff, nil
}

func (r Dnf) Create(ctx context.Context, req infer.CreateRequest[DnfArgs]) (infer.CreateResponse[DnfState], error) {
	ctx, span := Tracer.Start(ctx, "mid/provider/resource/Dnf.Create", trace.WithAttributes(
		attribute.String("pulumi.operation", "create"),
		attribute.String("pulumi.type", "mid:resource:Dnf"),
		attribute.String("pulumi.name", req.Name),
		telemetry.OtelJSON("pulumi.inputs", req.Inputs),
		attribute.Bool("pulumi.dry_run", req.DryRun),
	))
	defer span.End()

	connection := midtypes.GetConnection(ctx, req.Inputs.Connection)
	config := midtypes.GetResourceConfig(ctx, req.Inputs.Config)

	state := r.updateState(DnfState{
		PackagesTracked: []string{},
	}, req.Inputs, true)
	defer span.SetAttributes(telemetry.OtelJSON("pulumi.state", state))

	if req.DryRun && !config.GetDryRunCheck() {
		span.SetStatus(codes.Ok, "")
		return infer.CreateResponse[DnfState]{
			ID:     req.Name,
			Output: state,
		}, nil
	}

	parameters := r.argsToTaskParameters(req.Inputs)

	result, err := r.runDnf(ctx, connection, config, parameters, req.DryRun)
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		return infer.CreateResponse[DnfState]{
			ID:     req.Name,
			Output: state,
		}, err
	}

	if result.PackagesTracked != nil {
		state.PackagesTracked = result.PackagesTracked
	}

	span.SetStatus(codes.Ok, "")
	return infer.CreateResponse[DnfState]{
		ID:     req.Name,
		Output: state,
	}, nil
}

func (r Dnf) Read(
	ctx context.Context,
	req infer.ReadRequest[DnfArgs, DnfState],
) (infer.ReadResponse[DnfArgs, DnfState], error) {
	ctx, span := Tracer.Start(ctx, "mid/provider/resource/Dnf.Read", trace.WithAttributes(
		attribute.String("pulumi.operation", "read"),
		attribute.String("pulumi.type", "mid:resource:Dnf"),
		attribute.String("pulumi.id", req.ID),
		telemetry.OtelJSON("pulumi.inputs", req.Inputs),
		telemetry.OtelJSON("pulumi.state", req.State),
	))
	defer span.End()

	connection := midtypes.GetConnection(ctx, req.Inputs.Connection)
	config := midtypes.GetResourceConfig(ctx, req.Inputs.Config)

	state := req.State
	defer span.SetAttributes(telemetry.OtelJSON("pulumi.state", state))

	parameters := r.argsToTaskParameters(req.Inputs)

	result, err := r.runDnf(ctx, connection, config, parameters, true)
	if err != nil {
		if errors.Is(err, executor.ErrUnreachable) {
			span.SetAttributes(attribute.Bool("unreachable", true))
			span.SetStatus(codes.Ok, "")
			return infer.ReadResponse[DnfArgs, DnfState]{
				ID:     req.ID,
				Inputs: req.Inputs,
				State:  state,
			}, err
		}
		span.SetStatus(codes.Error, err.Error())
		return infer.ReadResponse[DnfArgs, DnfState]{}, err
	}

	if result.PackagesTracked != nil {
		state.PackagesTracked = result.PackagesTracked
	}

	state = r.updateState(state, req.Inputs, result.Changed)

	if result.Changed && r.canAssumeEnsure(req.Inputs) {
		if r.isAbsent(req.Inputs.Ensure) {
			if state.Ensure == nil || r.isAbsent(state.Ensure) {
				state.Ensure = ptr.Of("present")
			}
		}
	}

	span.SetStatus(codes.Ok, "")
	return infer.ReadResponse[DnfArgs, DnfState]{
		ID:     req.ID,
		Inputs: req.Inputs,
		State:  state,
	}, nil
}

func (r Dnf) Update(
	ctx context.Context,
	req infer.UpdateRequest[DnfArgs, DnfState],
) (infer.UpdateResponse[DnfState], error) {
	ctx, span := Tracer.Start(ctx, "mid/provider/resource/Dnf.Update", trace.WithAttributes(
		attribute.String("pulumi.operation", "update"),
		attribute.String("pulumi.type", "mid:resource:Dnf"),
		attribute.String("pulumi.id", req.ID),
		telemetry.OtelJSON("pulumi.inputs", req.Inputs),
		telemetry.OtelJSON("pulumi.state", req.State),
		attribute.Bool("pulumi.dry_run", req.DryRun),
	))
	defer span.End()

	connection := midtypes.GetConnection(ctx, req.Inputs.Connection)
	config := midtypes.GetResourceConfig(ctx, req.Inputs.Config)

	state := req.State
	defer span.SetAttributes(telemetry.OtelJSON("pulumi.state", state))

	if req.DryRun && !config.GetDryRunCheck() {
		state = r.updateState(state, req.Inputs, true)
		span.SetStatus(codes.Ok, "")
		return infer.UpdateResponse[DnfState]{
			Output: state,
		}, nil
	}

	if r.isAbsent(req.Inputs.Ensure) || !r.canAssumeEnsure(req.Inputs) ||
		(state.Name == nil && state.Names == nil) {
		parameters := r.argsToTaskParameters(req.Inputs)

		result, err := r.runDnf(ctx, connection, config, parameters, req.DryRun)
		if err != nil {
			span.SetStatus(codes.Error, err.Error())
			return infer.UpdateResponse[DnfState]{
				Output: state,
			}, err
		}

		if result.PackagesTracked != nil {
			state.PackagesTracked = result.PackagesTracked
		}

		state := r.updateState(state, req.Inputs, result.Changed)
		span.SetStatus(codes.Ok, "")
		return infer.UpdateResponse[DnfState]{
			Output: state,
		}, nil
	}

	dnfStateMap := map[string]string{}

	newState := "present"
	if state.Ensure != nil {
		newState = *state.Ensure
	}
	if req.Inputs.Ensure != nil {
		newState = *req.Inputs.Ensure
	}

	if req.Inputs.Name != nil {
		dnfStateMap[*req.Inputs.Name] = newState
	} else if req.Inputs.Names != nil {
		for _, name := range *req.Inputs.Names {
			dnfStateMap[name] = newState
		}
	} else {
		err := errors.New("we somehow forgot the dnf name, oops")
		span.SetStatus(codes.Error, err.Error())
		return infer.UpdateResponse[DnfState]{
			Output: state,
		}, err
	}

	if state.Name != nil {
		if _, exists := dnfStateMap[*state.Name]; !exists {
			dnfStateMap[*state.Name] = "absent"
		}
	} else {
		for _, name := range *state.Names {
			if _, exists := dnfStateMap[name]; !exists {
				dnfStateMap[name] = "absent"
			}
		}
	}

	absents := []string{}
	presents := []string{}

	for name, state := range dnfStateMap {
		if r.isAbsent(&state) {
			absents = append(absents, name)
		} else {
			presents = append(presents, name)
		}
	}
	slices.Sort(absents)
	slices.Sort(presents)

	changed := false

	if len(absents) > 0 {
		parameters := r.argsToTaskParameters(req.Inputs)
		parameters.Names = absents
		parameters.State = "absent"
		// No need to refresh the cache just to remove packages.
		parameters.UpdateCache = false
		result, err := r.runDnf(ctx, connection, config, parameters, req.DryRun)
		if err != nil {
			span.SetStatus(codes.Error, err.Error())
			return infer.UpdateResponse[DnfState]{
				Output: state,
			}, err
		}
		if result.Changed {
			changed = true
		}
		if result.PackagesTracked != nil {
			state.PackagesTracked = slices.DeleteFunc(state.PackagesTracked, func(tracked string) bool {
				return slices.Contains(result.PackagesTracked, tracked)
			})
		}
	}

	if len(presents) > 0 {
		parameters := r.argsToTaskParameters(req.Inputs)
		parameters.Names = presents
		result, err := r.runDnf(ctx, connection, config, parameters, req.DryRun)
		if err != nil {
			span.SetStatus(codes.Error, err.Error())
			return infer.UpdateResponse[DnfState]{
				Output: state,
			}, err
		}
		if result.Changed {
			changed = true
		}
		if result.PackagesTracked != nil {
			for _, tracked := range result.PackagesTracked {
				if !slices.Contains(state.PackagesTracked, tracked) {
					state.PackagesTracked = append(state.PackagesTracked, tracked)
				}
			}
		}
	}

	state = r.updateState(state, req.Inputs, changed)
	span.SetStatus(codes.Ok, "")
	return infer.UpdateResponse[DnfState]{
		Output: state,
	}, nil
}

func (r Dnf) Delete(ctx context.Context, req infer.DeleteRequest[DnfState]) (infer.DeleteResponse, error) {
	ctx, span := Tracer.Start(ctx, "mid/provider/resource/Dnf.Delete", trace.WithAttributes(
		attribute.String("pulumi.operation", "delete"),
		attribute.String("pulumi.type", "mid:resource:Dnf"),
		attribute.String("pulumi.id", req.ID),
		telemetry.OtelJSON("pulumi.state", req.State),
	))
	defer span.End()

	if !r.canAssumeEnsure(req.State.DnfArgs) {
		span.SetStatus(codes.Ok, "")
		return infer.DeleteResponse{}, nil
	}

	if r.isAbsent(req.State.Ensure) {
		span.SetStatus(codes.Ok, "")
		return infer.DeleteResponse{}, nil
	}

	connection := midtypes.GetConnection(ctx, req.State.Connection)
	config := midtypes.GetResourceConfig(ctx, req.State.Config)

	parameters := r.argsToTaskParameters(req.State.DnfArgs)
	if len(parameters.Names) == 0 || slices.Equal(parameters.Names, []string{"*"}) {
		span.SetStatus(codes.Ok, "")
		return infer.DeleteResponse{}, nil
	}
	parameters.State = "absent"
	parameters.UpdateCache = false
	parameters.Autoremove = false
	// Remove by the tracked package names so that RPM files and URLs resolve
	// to the packages they installed.
	if len(req.State.PackagesTracked) > 0 {
		parameters.Names = req.State.PackagesTracked
	}

	_, err := r.runDnf(ctx, connection, config, parameters, false)
	if err != nil {
		if errors.Is(err, executor.ErrUnreachable) && config.GetDeleteUnreachable() {
			span.SetAttributes(attribute.Bool("unreachable", true))
			span.SetAttributes(attribute.Bool("unreachable.deleted", true))
			span.SetStatus(codes.Ok, "")
			return infer.DeleteResponse{}, nil
		}
		span.SetStatus(codes.Error, err.Error())
		return infer.DeleteResponse{}, err
	}

	span.SetStatus(codes.Ok, "")
	return infer.DeleteResponse{}, nil
}
