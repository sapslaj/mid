package file

import (
	"testing"

	"github.com/pulumi/pulumi/sdk/v3/go/property"
	p "github.com/sapslaj/mid/pkg/providerfw"

	"github.com/sapslaj/mid/tests/integration"

	"github.com/sapslaj/mid/tests/testmachine"
)

func TestResourceFile(t *testing.T) {
	t.Parallel()

	tests := map[string]integration.LifeCycleTest{
		"content": {
			Create: integration.Operation{
				Inputs: property.NewMap(map[string]property.Value{
					"path":    property.New("/foo"),
					"ensure":  property.New("file"),
					"content": property.New("bar\n"),
				}),
				AssertCommand: `set -eu
					test -f /foo
					grep -q ^bar /foo
				`,
			},
			Updates: []integration.Operation{
				{
					Refresh: true,
					Inputs: property.NewMap(map[string]property.Value{
						"path":    property.New("/foo"),
						"ensure":  property.New("file"),
						"content": property.New("bar\n"),
					}),
					AssertCommand: `set -eu
						test -f /foo
						grep -q ^bar /foo
					`,
				},
			},
			AssertDeleteCommand: "test ! -f /foo",
		},

		"empty file": {
			Create: integration.Operation{
				Inputs: property.NewMap(map[string]property.Value{
					"path":   property.New("/foo"),
					"ensure": property.New("file"),
				}),
				AssertCommand: `test -f /foo`,
			},
			Updates: []integration.Operation{
				{
					Refresh: true,
					Inputs: property.NewMap(map[string]property.Value{
						"path":   property.New("/foo"),
						"ensure": property.New("file"),
					}),
					ExpectedDiff: &p.DiffResponse{
						DeleteBeforeReplace: true,
						HasChanges:          false,
						DetailedDiff:        map[string]p.PropertyDiff{},
					},
					AssertCommand: `test -f /foo`,
				},
			},
		},

		"empty file with inferred ensure": {
			Create: integration.Operation{
				Inputs: property.NewMap(map[string]property.Value{
					"path": property.New("/foo"),
				}),
				AssertCommand: `test -f /foo`,
			},
			Updates: []integration.Operation{
				{
					Refresh: true,
					Inputs: property.NewMap(map[string]property.Value{
						"path": property.New("/foo"),
					}),
					ExpectedDiff: &p.DiffResponse{
						DeleteBeforeReplace: true,
						HasChanges:          false,
						DetailedDiff:        map[string]p.PropertyDiff{},
					},
					AssertCommand: `test -f /foo`,
				},
			},
		},

		"directory": {
			Create: integration.Operation{
				Inputs: property.NewMap(map[string]property.Value{
					"path":   property.New("/foo"),
					"ensure": property.New("directory"),
				}),
				AssertCommand: "test -d /foo",
			},
			Updates: []integration.Operation{
				{
					Refresh: true,
					Inputs: property.NewMap(map[string]property.Value{
						"path":   property.New("/foo"),
						"ensure": property.New("directory"),
					}),
					AssertCommand: "test -d /foo",
				},
			},
			AssertDeleteCommand: "test ! -d /foo",
		},

		"set permissions on new file": {
			Create: integration.Operation{
				Inputs: property.NewMap(map[string]property.Value{
					"path":    property.New("/foo"),
					"ensure":  property.New("file"),
					"content": property.New("bar\n"),
					"mode":    property.New("a=rwx"),
					"owner":   property.New("games"),
				}),
				AssertCommand: `set -eu
					stat -c '%n %U %a' /foo
					test "$(stat -c '%n %U %a' /foo)" = '/foo games 777'
					grep -q ^bar /foo
				`,
			},
			Updates: []integration.Operation{
				{
					Refresh: true,
					Inputs: property.NewMap(map[string]property.Value{
						"path":    property.New("/foo"),
						"ensure":  property.New("file"),
						"content": property.New("bar\n"),
						"mode":    property.New("a=rwx"),
						"owner":   property.New("games"),
					}),
					AssertCommand: `set -eu
						stat -c '%n %U %a' /foo
						test "$(stat -c '%n %U %a' /foo)" = '/foo games 777'
						grep -q ^bar /foo
					`,
				},
			},
		},

		"set permissions on existing file": {
			Create: integration.Operation{
				Inputs: property.NewMap(map[string]property.Value{
					"path":   property.New("/foo"),
					"ensure": property.New("file"),
					"mode":   property.New("a=rwx"),
					"owner":  property.New("games"),
				}),
				AssertBeforeCommand: "sudo touch /foo",
				AssertCommand: `set -eu
					stat -c '%n %U %a' /foo
					test "$(stat -c '%n %U %a' /foo)" = '/foo games 777'
				`,
			},
			Updates: []integration.Operation{
				{
					Refresh: true,
					Inputs: property.NewMap(map[string]property.Value{
						"path":   property.New("/foo"),
						"ensure": property.New("file"),
						"mode":   property.New("a=rwx"),
						"owner":  property.New("games"),
					}),
					AssertCommand: `set -eu
						stat -c '%n %U %a' /foo
						test "$(stat -c '%n %U %a' /foo)" = '/foo games 777'
					`,
				},
			},
		},

		"allows for the parent directory to not be created yet during dry run": {
			Create: integration.Operation{
				Inputs: property.NewMap(map[string]property.Value{
					"path":    property.New("/nested/sub/dir/foo"),
					"ensure":  property.New("file"),
					"content": property.New("bar\n"),
				}),
				AssertBeforeCommand:      "test ! -d /nested/sub/dir",
				AssertAfterDryRunCommand: "sudo mkdir -p /nested/sub/dir",
				AssertCommand:            "test -f /nested/sub/dir/foo",
			},
		},

		"path replace": {
			Create: integration.Operation{
				Inputs: property.NewMap(map[string]property.Value{
					"path":    property.New("/foo"),
					"ensure":  property.New("file"),
					"content": property.New("bar\n"),
				}),
			},
			Updates: []integration.Operation{
				{
					Inputs: property.NewMap(map[string]property.Value{
						"path":    property.New("/bar"),
						"ensure":  property.New("file"),
						"content": property.New("bar\n"),
					}),
					ExpectedDiff: &p.DiffResponse{
						DeleteBeforeReplace: false,
						HasChanges:          true,
						DetailedDiff: map[string]p.PropertyDiff{
							"path": {
								Kind:      p.UpdateReplace,
								InputDiff: true,
							},
						},
					},
					AssertInMiddleOfReplaceCommand: `set -eu
						ls -lah /foo /bar || true
						test -f /foo
						test -f /bar
					`,
					AssertCommand: `set -eu
						ls -lah /foo /bar || true
						test ! -f /foo
						test -f /bar
						cat /bar
						grep -q ^bar /bar
					`,
				},
			},
		},

		"read should detect changes": {
			Create: integration.Operation{
				Inputs: property.NewMap(map[string]property.Value{
					"path":    property.New("/foo"),
					"ensure":  property.New("file"),
					"content": property.New("bar\n"),
				}),
			},
			Updates: []integration.Operation{
				{
					Inputs: property.NewMap(map[string]property.Value{
						"path":    property.New("/foo"),
						"ensure":  property.New("file"),
						"content": property.New("bar\n"),
					}),
					AssertBeforeCommand: "echo baz | sudo tee -a /foo",
					Refresh:             true,
					ExpectedDiff: &p.DiffResponse{
						DeleteBeforeReplace: true,
						HasChanges:          true,
						DetailedDiff: map[string]p.PropertyDiff{
							"content": {
								Kind:      p.Update,
								InputDiff: false,
							},
						},
					},
					AssertCommand: `set -eu
						ls -lah /foo || true
						test -f /foo
						grep -q ^bar /foo
					`,
				},
			},
		},

		"read should detect deletions": {
			Create: integration.Operation{
				Inputs: property.NewMap(map[string]property.Value{
					"path":    property.New("/foo"),
					"ensure":  property.New("file"),
					"content": property.New("bar\n"),
				}),
			},
			Updates: []integration.Operation{
				{
					Inputs: property.NewMap(map[string]property.Value{
						"path":    property.New("/foo"),
						"ensure":  property.New("file"),
						"content": property.New("bar\n"),
					}),
					AssertBeforeCommand: "sudo rm -f /foo",
					Refresh:             true,
					ExpectedDiff: &p.DiffResponse{
						DeleteBeforeReplace: true,
						HasChanges:          true,
						DetailedDiff: map[string]p.PropertyDiff{
							"content": {
								Kind:      p.Update,
								InputDiff: false,
							},
						},
					},
					AssertCommand: `set -eu
						ls -lah /foo || true
						test -f /foo
						grep -q ^bar /foo
					`,
				},
			},
		},

		"force=true should change directories into files": {
			Create: integration.Operation{
				Inputs: property.NewMap(map[string]property.Value{
					"path":   property.New("/foo"),
					"ensure": property.New("file"),
					"force":  property.New(true),
				}),
				AssertBeforeCommand: `
					set -eu
					sudo mkdir /foo
				`,
				AssertCommand: `
					set -eu
					test -f /foo
				`,
			},
		},

		"force=true should change files into directories": {
			Create: integration.Operation{
				Inputs: property.NewMap(map[string]property.Value{
					"path":   property.New("/foo"),
					"ensure": property.New("directory"),
					"force":  property.New(true),
				}),
				AssertBeforeCommand: `
					set -eu
					sudo touch /foo
				`,
				AssertCommand: `
					set -eu
					test -d /foo
				`,
			},
		},

		"changes to triggers but not file contents should diff correctly": {
			Create: integration.Operation{
				Inputs: property.NewMap(map[string]property.Value{
					"path":   property.New("/foo"),
					"ensure": property.New("file"),
					"triggers": property.New(property.NewMap(map[string]property.Value{
						"refresh": property.New(property.NewArray([]property.Value{
							property.New("v1"),
						})),
					})),
				}),
			},
			Updates: []integration.Operation{
				{
					Inputs: property.NewMap(map[string]property.Value{
						"path":   property.New("/foo"),
						"ensure": property.New("file"),
						"triggers": property.New(property.NewMap(map[string]property.Value{
							"refresh": property.New(property.NewArray([]property.Value{
								property.New("v2"),
							})),
						})),
					}),
					ExpectedDiff: &p.DiffResponse{
						HasChanges:          true,
						DeleteBeforeReplace: true,
						DetailedDiff: map[string]p.PropertyDiff{
							"triggers": {
								Kind:      p.Update,
								InputDiff: true,
							},
						},
					},
				},
				{
					Inputs: property.NewMap(map[string]property.Value{
						"path":   property.New("/foo"),
						"ensure": property.New("file"),
						"triggers": property.New(property.NewMap(map[string]property.Value{
							"refresh": property.New(property.NewArray([]property.Value{
								property.New("v2"),
							})),
						})),
					}),
					ExpectedDiff: &p.DiffResponse{
						DeleteBeforeReplace: true,
						HasChanges:          false,
						DetailedDiff:        map[string]p.PropertyDiff{},
					},
				},
			},
		},

		// FIXME: these tests are borked for some reason
		// "source asset": {
		// 	Create: integration.Operation{
		// 		Inputs: property.NewMap(map[string]property.Value{
		// 			"path":   property.New("/foo"),
		// 			"source": property.New(must.Must1(asset.FromPath("./resource_file_test.go"))),
		// 		}),
		// 		AssertCommand: "grep -q 'package tests' /foo",
		// 	},
		// 	AssertDeleteCommand: "test ! -d /foo",
		// },

		// "source archive": {
		// 	Create: integration.Operation{
		// 		Inputs: property.NewMap(map[string]property.Value{
		// 			"path":   property.New("/foo"),
		// 			"source": property.New(must.Must1(archive.FromPath("./"))),
		// 		}),
		// 		AssertCommand: "ls -lah / && exit 1",
		// 	},
		// 	AssertDeleteCommand: "test ! -d /foo",
		// },
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			harness := integration.NewProviderTestHarness(t, testmachine.Config{
				Backend: testmachine.DockerBackend,
			})
			defer harness.Close()

			tc.Resource = "mid:resource:File"
			tc.Run(t, harness)
		})
	}
}
