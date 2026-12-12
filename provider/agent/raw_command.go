package agent

import (
	"context"

	"github.com/sapslaj/mid/pkg/providerfw/infer"
	"github.com/sapslaj/mid/pkg/telemetry"
	"github.com/sapslaj/mid/provider/executor"
	"github.com/sapslaj/mid/provider/midtypes"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
	"golang.org/x/crypto/ssh"
)

type RawCommand struct{}

type RawCommandInput struct {
	Command    string                   `pulumi:"command"`
	Connection *midtypes.Connection     `pulumi:"connection,optional"`
	Config     *midtypes.ResourceConfig `pulumi:"config,optional"`
}

type RawCommandOutput struct {
	RawCommandInput
	Output string `pulumi:"output"`
}

func (f RawCommand) Invoke(
	ctx context.Context,
	req infer.FunctionRequest[RawCommandInput],
) (infer.FunctionResponse[RawCommandOutput], error) {
	ctx, span := Tracer.Start(ctx, "mid/provider/agent/exec.Invoke", trace.WithAttributes(
		attribute.String("pulumi.function", "mid:agent:rawCommand"),
		telemetry.OtelJSON("pulumi.input", req.Input),
	))
	defer span.End()

	connection := midtypes.GetConnection(ctx, req.Input.Connection)
	config := midtypes.GetResourceConfig(ctx, req.Input.Config)

	response := infer.FunctionResponse[RawCommandOutput]{
		Output: RawCommandOutput{
			RawCommandInput: req.Input,
		},
	}

	cs, err := executor.Acquire(ctx, connection, config)
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		return response, err
	}

	var sshClient *ssh.Client
	if cs.Agent != nil && cs.Agent.Client != nil {
		sshClient = cs.Agent.Client
	} else {
		sshConfig, endpoint, err := executor.ConnectionToSSHClientConfig(connection)
		if err != nil {
			span.SetStatus(codes.Error, err.Error())
			return response, err
		}

		sshClient, err = executor.BuildSSHClient(ctx, sshConfig, endpoint, 10)
		if err != nil {
			span.SetStatus(codes.Error, err.Error())
			return response, err
		}

		defer sshClient.Close()
	}

	session, err := sshClient.NewSession()
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		return response, err
	}

	defer session.Close()

	output, err := session.Output(req.Input.Command)
	response.Output.Output = string(output)
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		return response, err
	}

	span.SetStatus(codes.Ok, "")
	return response, nil
}
