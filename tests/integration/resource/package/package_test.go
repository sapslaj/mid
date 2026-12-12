package resource_package

import (
	"testing"

	"github.com/pulumi/pulumi/sdk/v3/go/property"

	"github.com/sapslaj/mid/tests/integration"

	"github.com/sapslaj/mid/tests/testmachine"
)

func TestResourcePackage(t *testing.T) {
	t.Parallel()

	tests := map[string]integration.LifeCycleTest{
		"installs vim": {
			Create: integration.Operation{
				Inputs: property.NewMap(map[string]property.Value{
					"name": property.New("vim"),
				}),
				AssertCommand: "test -f /usr/bin/vim",
			},
			AssertDeleteCommand: "test ! -f /usr/bin/vim",
		},

		"installs multiple packages": {
			Create: integration.Operation{
				Inputs: property.NewMap(map[string]property.Value{
					"names": property.New([]property.Value{
						property.New("curl"),
						property.New("wget"),
					}),
					"ensure": property.New("latest"),
				}),
				AssertCommand: "test -f /usr/bin/curl && test -f /usr/bin/wget",
			},
			AssertDeleteCommand: `set -eu
				test ! -f /usr/bin/curl
				test ! -f /usr/bin/wget
			`,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			harness := integration.NewProviderTestHarness(t, testmachine.Config{
				Backend: testmachine.DockerBackend,
			})
			defer harness.Close()

			harness.AssertCommand(t, "sudo apt-get update -y && sudo apt-get install python3-apt -y")

			tc.Resource = "mid:resource:Package"
			tc.Run(t, harness)
		})
	}
}
