package dnf

import (
	"testing"

	"github.com/pulumi/pulumi/sdk/v3/go/property"

	p "github.com/sapslaj/mid/pkg/providerfw"
	"github.com/sapslaj/mid/tests/integration"
	"github.com/sapslaj/mid/tests/testmachine"
)

func dnfLifeCycleTests(distro testmachine.Distro) map[string]integration.LifeCycleTest {
	noChanges := &p.DiffResponse{
		DeleteBeforeReplace: true,
		HasChanges:          false,
		DetailedDiff:        map[string]p.PropertyDiff{},
	}

	rpmURL := map[testmachine.Distro]string{
		testmachine.Rocky:  "https://dl.fedoraproject.org/pub/epel/epel-release-latest-10.noarch.rpm",
		testmachine.Fedora: "https://mirrors.rpmfusion.org/free/fedora/rpmfusion-free-release-45.noarch.rpm",
	}[distro]
	rpmName := map[testmachine.Distro]string{
		testmachine.Rocky:  "epel-release",
		testmachine.Fedora: "rpmfusion-free-release",
	}[distro]

	return map[string]integration.LifeCycleTest{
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
					ExpectedDiff:  noChanges,
				},
			},
			AssertDeleteCommand: "test ! -f /usr/bin/vim",
		},

		"installs multiple packages": {
			Create: integration.Operation{
				Inputs: property.NewMap(map[string]property.Value{
					"names": property.New([]property.Value{
						property.New("tree"),
						property.New("jq"),
					}),
					"ensure": property.New("latest"),
				}),
				AssertCommand: "test -f /usr/bin/tree && test -f /usr/bin/jq",
			},
			Updates: []integration.Operation{
				{
					Refresh: true,
					Inputs: property.NewMap(map[string]property.Value{
						"names": property.New([]property.Value{
							property.New("tree"),
							property.New("jq"),
						}),
						"ensure": property.New("latest"),
					}),
					ExpectedDiff:  noChanges,
					AssertCommand: "test -f /usr/bin/tree && test -f /usr/bin/jq",
				},
			},
			AssertDeleteCommand: "test ! -f /usr/bin/tree && test ! -f /usr/bin/jq",
		},

		"version constraint": {
			Create: integration.Operation{
				Inputs: property.NewMap(map[string]property.Value{
					"name": property.New("tree >= 1.0"),
				}),
				AssertCommand: "test -f /usr/bin/tree",
			},
			Updates: []integration.Operation{
				{
					Refresh: true,
					Inputs: property.NewMap(map[string]property.Value{
						"name": property.New("tree >= 1.0"),
					}),
					ExpectedDiff:  noChanges,
					AssertCommand: "test -f /usr/bin/tree",
				},
			},
			AssertDeleteCommand: "test ! -f /usr/bin/tree",
		},

		"rpm from url": {
			Create: integration.Operation{
				Inputs: property.NewMap(map[string]property.Value{
					"name": property.New(rpmURL),
				}),
				AssertCommand: "rpm -q " + rpmName,
			},
			Updates: []integration.Operation{
				{
					Refresh: true,
					Inputs: property.NewMap(map[string]property.Value{
						"name": property.New(rpmURL),
					}),
					ExpectedDiff:  noChanges,
					AssertCommand: "rpm -q " + rpmName,
				},
			},
			AssertDeleteCommand: "! rpm -q " + rpmName,
		},

		"group": {
			Create: integration.Operation{
				Inputs: property.NewMap(map[string]property.Value{
					"name": property.New("@container-management"),
				}),
				AssertCommand: "test -f /usr/bin/podman",
			},
			Updates: []integration.Operation{
				{
					Refresh: true,
					Inputs: property.NewMap(map[string]property.Value{
						"name": property.New("@container-management"),
					}),
					ExpectedDiff:  noChanges,
					AssertCommand: "test -f /usr/bin/podman",
				},
			},
			AssertDeleteCommand: "test ! -f /usr/bin/podman",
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
					ExpectedDiff: noChanges,
				},
			},
		},

		"changing the package list": {
			Create: integration.Operation{
				Inputs: property.NewMap(map[string]property.Value{
					"name": property.New("tree"),
				}),
				AssertCommand: "test -f /usr/bin/tree",
			},
			Updates: []integration.Operation{
				{
					Inputs: property.NewMap(map[string]property.Value{
						"name": property.New("tree"),
					}),
					AssertCommand: "test -f /usr/bin/tree",
					ExpectedDiff:  noChanges,
				},
				{
					Inputs: property.NewMap(map[string]property.Value{
						"names": property.New([]property.Value{
							property.New("tree"),
							property.New("jq"),
						}),
					}),
					AssertCommand: "test -f /usr/bin/tree && test -f /usr/bin/jq",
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
							property.New("jq"),
						}),
					}),
					AssertCommand: "test ! -f /usr/bin/tree && test -f /usr/bin/jq",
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
						"name": property.New("tree"),
					}),
					AssertCommand: "test -f /usr/bin/tree && test ! -f /usr/bin/jq",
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

		"handles dnf locking": {
			Create: integration.Operation{
				Inputs: property.NewMap(map[string]property.Value{
					"name": property.New("vim"),
				}),
				AssertBeforeCommand: `
					nohup sudo dnf install -y emacs </dev/null >/dev/null 2>&1 & disown
					sleep 2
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
	}
}

func TestResourceDnf(t *testing.T) {
	t.Parallel()

	for _, distro := range []testmachine.Distro{testmachine.Rocky, testmachine.Fedora} {
		t.Run(string(distro), func(t *testing.T) {
			t.Parallel()

			for name, tc := range dnfLifeCycleTests(distro) {
				t.Run(name, func(t *testing.T) {
					t.Parallel()

					harness := integration.NewProviderTestHarness(t, testmachine.Config{
						Backend: testmachine.DockerBackend,
						Distro:  distro,
					})
					defer harness.Close()

					tc.Resource = "mid:resource:Dnf"
					tc.Run(t, harness)
				})
			}
		})
	}
}
