package service

import (
	"testing"

	"github.com/pulumi/pulumi/sdk/v3/go/property"

	"github.com/sapslaj/mid/tests/integration"

	"github.com/sapslaj/mid/tests/testmachine"
)

func TestResourceService(t *testing.T) {
	t.Parallel()

	tests := map[string]integration.LifeCycleTest{
		"start service": {
			Create: integration.Operation{
				Inputs: property.NewMap(map[string]property.Value{
					"name":  property.New("cron.service"),
					"state": property.New("started"),
				}),
				AssertBeforeCommand: `set -eu
					sudo systemctl disable --now cron.service
					systemctl status cron.service || true
					systemctl status cron.service | grep 'cron.service; disabled'
					systemctl status cron.service | grep 'inactive (dead)'
				`,
				AssertCommand: `set -eu
					systemctl status cron.service || true
					systemctl status cron.service | grep 'cron.service; disabled'
					systemctl status cron.service | grep 'active (running)'
				`,
			},
			AssertDeleteCommand: `set -eu
				systemctl status cron.service || true
				systemctl status cron.service | grep 'cron.service; disabled'
				systemctl status cron.service | grep 'inactive (dead)'
			`,
		},

		"start and enable service": {
			Create: integration.Operation{
				Inputs: property.NewMap(map[string]property.Value{
					"name":    property.New("cron.service"),
					"state":   property.New("started"),
					"enabled": property.New(true),
				}),
				AssertBeforeCommand: `set -eu
					sudo systemctl disable --now cron.service
					systemctl status cron.service || true
					systemctl status cron.service | grep 'cron.service; disabled'
					systemctl status cron.service | grep 'inactive (dead)'
				`,
				AssertCommand: `set -eu
					systemctl status cron.service || true
					systemctl status cron.service | grep 'cron.service; enabled'
					systemctl status cron.service | grep 'active (running)'
				`,
			},
			AssertDeleteCommand: `set -eu
				systemctl status cron.service || true
				systemctl status cron.service | grep 'cron.service; disabled'
				systemctl status cron.service | grep 'inactive (dead)'
			`,
		},

		"enable service without start": {
			Create: integration.Operation{
				Inputs: property.NewMap(map[string]property.Value{
					"name":    property.New("cron.service"),
					"enabled": property.New(true),
				}),
				AssertBeforeCommand: `set -eu
					sudo systemctl disable --now cron.service
					systemctl status cron.service || true
					systemctl status cron.service | grep 'cron.service; disabled'
					systemctl status cron.service | grep 'inactive (dead)'
				`,
				AssertCommand: `set -eu
					systemctl status cron.service || true
					systemctl status cron.service | grep 'cron.service; enabled'
					systemctl status cron.service | grep 'inactive (dead)'
				`,
			},
			AssertDeleteCommand: `set -eu
				systemctl status cron.service || true
				systemctl status cron.service | grep 'cron.service; disabled'
				systemctl status cron.service | grep 'inactive (dead)'
			`,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			harness := integration.NewProviderTestHarness(t, testmachine.Config{
				Backend: testmachine.QEMUBackend,
			})
			defer harness.Close()

			tc.Resource = "mid:resource:Service"
			tc.Run(t, harness)
		})
	}
}
