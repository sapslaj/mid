package raw_command

import (
	"testing"

	"github.com/pulumi/pulumi/sdk/v3/go/common/tokens"
	"github.com/pulumi/pulumi/sdk/v3/go/property"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	p "github.com/sapslaj/mid/pkg/providerfw"
	"github.com/sapslaj/mid/tests/integration"
	"github.com/sapslaj/mid/tests/testmachine"
)

func TestRawCommand_success(t *testing.T) {
	t.Parallel()

	harness := integration.NewProviderTestHarness(t, testmachine.Config{
		Backend: testmachine.DockerBackend,
	})
	defer harness.Close()

	res, err := harness.Server.Invoke(p.InvokeRequest{
		Token: tokens.Type("mid:agent:rawCommand"),
		Args: property.NewMap(map[string]property.Value{
			"command": property.New("true"),
		}),
	})
	require.NoError(t, err)

	require.Len(t, res.Failures, 0)

	assert.Equal(
		t,
		property.New("true"),
		res.Return.Get("command"),
	)
}

func TestRawCommand_failure(t *testing.T) {
	t.Parallel()

	harness := integration.NewProviderTestHarness(t, testmachine.Config{
		Backend: testmachine.DockerBackend,
	})
	defer harness.Close()

	res, err := harness.Server.Invoke(p.InvokeRequest{
		Token: tokens.Type("mid:agent:rawCommand"),
		Args: property.NewMap(map[string]property.Value{
			"command": property.New("false"),
		}),
	})
	require.Error(t, err)

	require.Len(t, res.Failures, 0)
}

func TestRawCommand_output(t *testing.T) {
	t.Parallel()

	harness := integration.NewProviderTestHarness(t, testmachine.Config{
		Backend: testmachine.DockerBackend,
	})
	defer harness.Close()

	res, err := harness.Server.Invoke(p.InvokeRequest{
		Token: tokens.Type("mid:agent:rawCommand"),
		Args: property.NewMap(map[string]property.Value{
			"command": property.New("echo hello"),
		}),
	})
	require.NoError(t, err)

	require.Len(t, res.Failures, 0)

	assert.Equal(
		t,
		property.New("echo hello"),
		res.Return.Get("command"),
	)
	assert.Equal(
		t,
		property.New("hello\n"),
		res.Return.Get("output"),
	)
}
