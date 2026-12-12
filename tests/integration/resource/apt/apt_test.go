package apt

import (
	"testing"

	"github.com/pulumi/pulumi/sdk/v3/go/property"
	p "github.com/sapslaj/mid/pkg/providerfw"

	"github.com/sapslaj/mid/tests/integration"

	"github.com/sapslaj/mid/tests/testmachine"
)

func TestResourceApt(t *testing.T) {
	t.Parallel()

	tests := map[string]integration.LifeCycleTest{
		"installs vim": {
			Create: integration.Operation{
				Inputs: property.NewMap(map[string]property.Value{
					"name": property.New("vim"),
				}),
				AssertCommand: "test -f /usr/bin/vim",
			},
			Updates: []integration.Operation{
				{
					Refresh: true,
					Inputs: property.NewMap(map[string]property.Value{
						"name": property.New("vim"),
					}),
					AssertCommand: "test -f /usr/bin/vim",
					ExpectedDiff: &p.DiffResponse{
						DeleteBeforeReplace: true,
						HasChanges:          false,
						DetailedDiff:        map[string]p.PropertyDiff{},
					},
				},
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
			Updates: []integration.Operation{
				{
					Refresh: true,
					Inputs: property.NewMap(map[string]property.Value{
						"names": property.New([]property.Value{
							property.New("curl"),
							property.New("wget"),
						}),
						"ensure": property.New("latest"),
					}),
					ExpectedDiff: &p.DiffResponse{
						DeleteBeforeReplace: true,
						HasChanges:          false,
						DetailedDiff:        map[string]p.PropertyDiff{},
					},
					AssertCommand: "test -f /usr/bin/curl && test -f /usr/bin/wget",
				},
			},
			AssertDeleteCommand: "test ! -f /usr/bin/curl && test ! -f /usr/bin/wget",
		},

		"upgrade all packages": {
			Create: integration.Operation{
				Inputs: property.NewMap(map[string]property.Value{
					"name":        property.New("*"),
					"ensure":      property.New("latest"),
					"autoremove":  property.New(true),
					"updateCache": property.New(true),
				}),
			},
			Updates: []integration.Operation{
				{
					Refresh: true,
					Inputs: property.NewMap(map[string]property.Value{
						"name":        property.New("*"),
						"ensure":      property.New("latest"),
						"autoremove":  property.New(true),
						"updateCache": property.New(true),
					}),
					ExpectedDiff: &p.DiffResponse{
						DeleteBeforeReplace: true,
						HasChanges:          false,
						DetailedDiff:        map[string]p.PropertyDiff{},
					},
				},
			},
		},

		"apt clean": {
			Create: integration.Operation{
				Inputs: property.NewMap(map[string]property.Value{
					"clean": property.New(true),
				}),
			},
			Updates: []integration.Operation{
				{
					Refresh: true,
					Inputs: property.NewMap(map[string]property.Value{
						"clean": property.New(true),
					}),
					ExpectedDiff: &p.DiffResponse{
						DeleteBeforeReplace: true,
						HasChanges:          false,
						DetailedDiff:        map[string]p.PropertyDiff{},
					},
				},
			},
		},

		"changing the package list": {
			Create: integration.Operation{
				Inputs: property.NewMap(map[string]property.Value{
					"name": property.New("curl"),
				}),
				AssertCommand: "test -f /usr/bin/curl",
			},
			Updates: []integration.Operation{
				{
					Inputs: property.NewMap(map[string]property.Value{
						"name": property.New("curl"),
					}),
					AssertCommand: "test -f /usr/bin/curl",
					ExpectedDiff: &p.DiffResponse{
						DeleteBeforeReplace: true,
						HasChanges:          false,
						DetailedDiff:        map[string]p.PropertyDiff{},
					},
				},
				{
					Inputs: property.NewMap(map[string]property.Value{
						"names": property.New([]property.Value{
							property.New("curl"),
							property.New("wget"),
						}),
					}),
					AssertCommand: "test -f /usr/bin/curl && test -f /usr/bin/wget",
					ExpectedDiff: &p.DiffResponse{
						DeleteBeforeReplace: true,
						HasChanges:          true,
						DetailedDiff: map[string]p.PropertyDiff{
							"names": {
								Kind:      p.Add,
								InputDiff: true,
							},
						},
					},
				},
				{
					Inputs: property.NewMap(map[string]property.Value{
						"names": property.New([]property.Value{
							property.New("wget"),
						}),
					}),
					AssertCommand: "test ! -f /usr/bin/curl && test -f /usr/bin/wget",
					ExpectedDiff: &p.DiffResponse{
						DeleteBeforeReplace: true,
						HasChanges:          true,
						DetailedDiff: map[string]p.PropertyDiff{
							"names[0]": {
								Kind:      p.Update,
								InputDiff: true,
							},
							"names[1]": {
								Kind:      p.Delete,
								InputDiff: true,
							},
						},
					},
				},
				{
					Inputs: property.NewMap(map[string]property.Value{
						"name": property.New("curl"),
					}),
					AssertCommand: "test -f /usr/bin/curl && test ! -f /usr/bin/wget",
					ExpectedDiff: &p.DiffResponse{
						DeleteBeforeReplace: true,
						HasChanges:          true,
						DetailedDiff: map[string]p.PropertyDiff{
							"name": {
								Kind:      p.Add,
								InputDiff: true,
							},
						},
					},
				},
			},
		},

		"handles dpkg locking": {
			Create: integration.Operation{
				Inputs: property.NewMap(map[string]property.Value{
					"name": property.New("vim"),
				}),
				AssertBeforeCommand: `
					sudo apt-get update -y
					nohup sudo apt-get install emacs </dev/null >/dev/null 2>&1 & disown
				`,
				AssertCommand: `
					file /usr/bin/vim || true
					file /usr/bin/emacs || true
					test -f /usr/bin/vim
				`,
			},
		},

		"ensure absent": {
			Create: integration.Operation{
				Inputs: property.NewMap(map[string]property.Value{
					"name":   property.New("nano"),
					"ensure": property.New("absent"),
				}),
				AssertCommand: `test ! -f /usr/bin/nano`,
			},
			AssertDeleteCommand: `test ! -f /usr/bin/nano`,
		},

		"installing updating and deleting from deb file over http": {
			Create: integration.Operation{
				Inputs: property.NewMap(map[string]property.Value{
					"deb": property.New("http://mirrors.kernel.org/ubuntu/pool/main/f/fonts-dejavu/fonts-dejavu-core_2.34-1ubuntu1_all.deb"),
				}),
				AssertCommand: `test -f /usr/share/fonts/truetype/dejavu/DejaVuSans.ttf`,
			},
			Updates: []integration.Operation{
				{
					Inputs: property.NewMap(map[string]property.Value{
						"deb": property.New("http://mirrors.kernel.org/ubuntu/pool/main/f/fonts-dejavu/fonts-dejavu-core_2.37-2build1_all.deb"),
					}),
					AssertCommand: `test -f /usr/share/fonts/truetype/dejavu/DejaVuSans.ttf`,
				},
			},
			AssertDeleteCommand: `test ! -f /usr/share/fonts/truetype/dejavu/DejaVuSans.ttf`,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			harness := integration.NewProviderTestHarness(t, testmachine.Config{
				Backend: testmachine.DockerBackend,
			})
			defer harness.Close()

			harness.AssertCommand(t, "sudo apt-get update -y")

			tc.Resource = "mid:resource:Apt"
			tc.Run(t, harness)
		})
	}
}
