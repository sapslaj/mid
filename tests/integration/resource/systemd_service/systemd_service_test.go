package systemd_service

import (
	"testing"

	"github.com/pulumi/pulumi/sdk/v3/go/property"
	p "github.com/sapslaj/mid/pkg/providerfw"

	"github.com/sapslaj/mid/tests/integration"

	"github.com/sapslaj/mid/tests/testmachine"
)

func TestResourceSystemdService(t *testing.T) {
	t.Parallel()

	tests := map[string]integration.LifeCycleTest{
		"start service": {
			Create: integration.Operation{
				Inputs: property.NewMap(map[string]property.Value{
					"name":   property.New("cron.service"),
					"ensure": property.New("started"),
				}),
				AssertBeforeCommand: `set -eux
					sudo systemctl disable --now cron.service
					systemctl status cron.service || true
					systemctl status cron.service | grep -F 'cron.service; disabled'
					systemctl status cron.service | grep -F 'inactive (dead)'
				`,
				AssertCommand: `set -eux
					systemctl status cron.service || true
					systemctl status cron.service | grep -F 'cron.service; disabled'
					systemctl status cron.service | grep -F 'active (running)'
				`,
			},
			AssertDeleteCommand: `set -eux
				systemctl status cron.service || true
				systemctl status cron.service | grep -F 'cron.service; disabled'
				systemctl status cron.service | grep -F 'inactive (dead)'
			`,
		},

		"start and enable service": {
			Create: integration.Operation{
				Inputs: property.NewMap(map[string]property.Value{
					"name":    property.New("cron.service"),
					"ensure":  property.New("started"),
					"enabled": property.New(true),
				}),
				AssertBeforeCommand: `set -eu
					sudo systemctl disable --now cron.service
					systemctl status cron.service || true
					systemctl status cron.service | grep -F 'cron.service; disabled'
					systemctl status cron.service | grep -F 'inactive (dead)'
				`,
				AssertCommand: `set -eu
					systemctl status cron.service || true
					systemctl status cron.service | grep -F 'cron.service; enabled'
					systemctl status cron.service | grep -F 'active (running)'
				`,
			},
			AssertDeleteCommand: `set -eu
				systemctl status cron.service || true
				systemctl status cron.service | grep -F 'cron.service; disabled'
				systemctl status cron.service | grep -F 'inactive (dead)'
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
					systemctl status cron.service | grep -F 'cron.service; disabled'
					systemctl status cron.service | grep -F 'inactive (dead)'
				`,
				AssertCommand: `set -eu
					systemctl status cron.service || true
					systemctl status cron.service | grep -F 'cron.service; enabled'
					systemctl status cron.service | grep -F 'inactive (dead)'
				`,
			},
			AssertDeleteCommand: `set -eu
				systemctl status cron.service || true
				systemctl status cron.service | grep -F 'cron.service; disabled'
				systemctl status cron.service | grep -F 'inactive (dead)'
			`,
		},

		"service unit not defined during create preview": {
			Create: integration.Operation{
				Inputs: property.NewMap(map[string]property.Value{
					"name":    property.New("mid-systemd-service-test.service"),
					"ensure":  property.New("started"),
					"enabled": property.New(true),
				}),
				AssertBeforeCommand: `set -eu
sudo rm -f /etc/systemd/system/mid-systemd-service-test.service
sudo systemctl daemon-reload
cat << EOF | sudo tee /etc/systemd/system/mid-systemd-service-test.service
[Unit]
Description=systemd service test
[Service]
Type=oneshot
ExecStart=/usr/bin/echo test
[Install]
WantedBy=multi-user.target
EOF
sudo systemctl daemon-reload
sudo systemctl disable --now mid-systemd-service-test.service
systemctl status mid-systemd-service-test.service || true
`,
				AssertCommand: `set -eu
					systemctl status mid-systemd-service-test.service || true
					systemctl status mid-systemd-service-test.service | grep -F 'mid-systemd-service-test.service; enabled'
					systemctl status mid-systemd-service-test.service | grep -F 'inactive (dead)'
				`,
			},
		},

		"restarts service on refresh": {
			Create: integration.Operation{
				Inputs: property.NewMap(map[string]property.Value{
					"name":   property.New("cron.service"),
					"ensure": property.New("started"),
					"triggers": property.New(property.NewMap(map[string]property.Value{
						"refresh": property.New(property.NewArray([]property.Value{
							property.New("1"),
						})),
					})),
				}),
				AssertCommand: `set -eu
					journalctl | tail -n 10
				`,
			},
			Updates: []integration.Operation{
				// Don't reload without refresh changes
				{
					Inputs: property.NewMap(map[string]property.Value{
						"name":   property.New("cron.service"),
						"ensure": property.New("started"),
						"triggers": property.New(property.NewMap(map[string]property.Value{
							"refresh": property.New(property.NewArray([]property.Value{
								property.New("1"),
							})),
						})),
					}),
					AssertBeforeCommand: "for i in $(seq 10); do logger space $i ; done",
					AssertCommand: `set -eu
						journalctl | tail -n 10
						journalctl | tail -n 10 | grep -v "Stopped cron.service"
						journalctl | tail -n 10 | grep -v "Started cron.service"
					`,
					ExpectedDiff: &p.DiffResponse{
						DeleteBeforeReplace: true,
						HasChanges:          false,
						DetailedDiff:        map[string]p.PropertyDiff{},
					},
				},
				// Reload on refresh changes
				{
					Inputs: property.NewMap(map[string]property.Value{
						"name":   property.New("cron.service"),
						"ensure": property.New("started"),
						"triggers": property.New(property.NewMap(map[string]property.Value{
							"refresh": property.New(property.NewArray([]property.Value{
								property.New("2"),
							})),
						})),
					}),
					AssertBeforeCommand: "for i in $(seq 10); do logger space $i ; done",
					AssertCommand: `set -eu
						journalctl | tail -n 10
						journalctl | tail -n 10 | grep -F "Stopped cron.service"
						journalctl | tail -n 10 | grep -F "Started cron.service"
					`,
					ExpectedDiff: &p.DiffResponse{
						DeleteBeforeReplace: true,
						HasChanges:          true,
						DetailedDiff: map[string]p.PropertyDiff{
							"triggers": {
								Kind:      p.Update,
								InputDiff: true,
							},
						},
					},
				},
			},
		},

		"restarts service on create if refresh triggers are defined": {
			Create: integration.Operation{
				Inputs: property.NewMap(map[string]property.Value{
					"name":   property.New("cron.service"),
					"ensure": property.New("started"),
					"triggers": property.New(property.NewMap(map[string]property.Value{
						"refresh": property.New(property.NewArray([]property.Value{
							property.New("1"),
						})),
					})),
				}),
				AssertBeforeCommand: `set -eu
					sudo systemctl start cron.service
					for i in $(seq 10); do logger space $i ; done
				`,
				AssertCommand: `set -eu
					journalctl | tail -n 10
					journalctl | tail -n 10 | grep -F "Stopped cron.service"
					journalctl | tail -n 10 | grep -F "Started cron.service"
				`,
			},
		},

		"does not restart service on create if refresh triggers are not defined": {
			Create: integration.Operation{
				Inputs: property.NewMap(map[string]property.Value{
					"name":   property.New("cron.service"),
					"ensure": property.New("started"),
				}),
				AssertBeforeCommand: `set -eu
					sudo systemctl start cron.service
					systemctl status cron.service || true
					for i in $(seq 10); do logger space $i ; done
				`,
				AssertCommand: `set -eu
					journalctl | tail -n 10
					journalctl | tail -n 10 | grep -F -v "Stopping cron.service"
					journalctl | tail -n 10 | grep -F -v "Starting cron.service"
				`,
			},
		},

		"daemon-reload": {
			Create: integration.Operation{
				Inputs: property.NewMap(map[string]property.Value{
					"daemonReload": property.New(true),
					"triggers": property.New(property.NewMap(map[string]property.Value{
						"refresh": property.New(property.NewArray([]property.Value{
							property.New("1"),
						})),
					})),
				}),
				AssertBeforeCommand: "for i in $(seq 10); do logger space $i ; done",
				AssertCommand: `set -eu
					journalctl | tail -n 10
					journalctl | tail -n 10 | grep -F "Reloading finished in"
				`,
			},
			Updates: []integration.Operation{
				// Don't reload without refresh changes
				{
					Inputs: property.NewMap(map[string]property.Value{
						"daemonReload": property.New(true),
						"triggers": property.New(property.NewMap(map[string]property.Value{
							"refresh": property.New(property.NewArray([]property.Value{
								property.New("1"),
							})),
						})),
					}),
					AssertBeforeCommand: "for i in $(seq 10); do logger space $i ; done",
					AssertCommand: `set -eu
						journalctl | tail -n 10
						journalctl | tail -n 10 | grep -F -v "Reloading finished in"
					`,
					ExpectedDiff: &p.DiffResponse{
						DeleteBeforeReplace: true,
						HasChanges:          false,
						DetailedDiff:        map[string]p.PropertyDiff{},
					},
				},
				// Reload on refresh changes
				{
					Inputs: property.NewMap(map[string]property.Value{
						"daemonReload": property.New(true),
						"triggers": property.New(property.NewMap(map[string]property.Value{
							"refresh": property.New(property.NewArray([]property.Value{
								property.New("2"),
							})),
						})),
					}),
					AssertBeforeCommand: "for i in $(seq 10); do logger space $i ; done",
					AssertCommand: `set -eu
						journalctl | tail -n 10
						journalctl | tail -n 10 | grep -F "Reloading finished in"
					`,
					ExpectedDiff: &p.DiffResponse{
						DeleteBeforeReplace: true,
						HasChanges:          true,
						DetailedDiff: map[string]p.PropertyDiff{
							"triggers": {
								Kind:      p.Update,
								InputDiff: true,
							},
						},
					},
				},
			},
		},

		"daemon-reexec": {
			Create: integration.Operation{
				Inputs: property.NewMap(map[string]property.Value{
					"daemonReexec": property.New(true),
					"triggers": property.New(property.NewMap(map[string]property.Value{
						"refresh": property.New(property.NewArray([]property.Value{
							property.New("1"),
						})),
					})),
				}),
				AssertBeforeCommand: "for i in $(seq 10); do logger space $i ; done",
				AssertCommand: `set -eu
					journalctl | tail -n 10
					journalctl | tail -n 10 | grep "Reexecuting."
				`,
			},
			Updates: []integration.Operation{
				// Don't reload without refresh changes
				{
					Inputs: property.NewMap(map[string]property.Value{
						"daemonReexec": property.New(true),
						"triggers": property.New(property.NewMap(map[string]property.Value{
							"refresh": property.New(property.NewArray([]property.Value{
								property.New("1"),
							})),
						})),
					}),
					AssertBeforeCommand: "for i in $(seq 10); do logger space $i ; done",
					AssertCommand: `set -eu
						journalctl | tail -n 10
						journalctl | tail -n 10 | grep -v "Reexecuting."
					`,
					ExpectedDiff: &p.DiffResponse{
						DeleteBeforeReplace: true,
						HasChanges:          false,
						DetailedDiff:        map[string]p.PropertyDiff{},
					},
				},
				// Reload on refresh changes
				{
					Inputs: property.NewMap(map[string]property.Value{
						"daemonReexec": property.New(true),
						"triggers": property.New(property.NewMap(map[string]property.Value{
							"refresh": property.New(property.NewArray([]property.Value{
								property.New("2"),
							})),
						})),
					}),
					AssertBeforeCommand: "for i in $(seq 10); do logger space $i ; done",
					AssertCommand: `set -eu
						journalctl | tail -n 10
						journalctl | tail -n 10 | grep "Reexecuting."
					`,
					ExpectedDiff: &p.DiffResponse{
						DeleteBeforeReplace: true,
						HasChanges:          true,
						DetailedDiff: map[string]p.PropertyDiff{
							"triggers": {
								Kind:      p.Update,
								InputDiff: true,
							},
						},
					},
				},
			},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			harness := integration.NewProviderTestHarness(t, testmachine.Config{
				Backend: testmachine.QEMUBackend,
			})
			defer harness.Close()

			tc.Resource = "mid:resource:SystemdService"
			tc.Run(t, harness)
		})
	}
}
