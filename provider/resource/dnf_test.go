package resource

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/sapslaj/mid/agent/rpc"
	"github.com/sapslaj/mid/pkg/ptr"
)

func TestDnf_argsToTaskParameters(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		input           DnfArgs
		expected        rpc.DnfArgs
		canAssumeEnsure bool
	}{
		"install single package": {
			input: DnfArgs{
				Name: ptr.Of("vim"),
			},
			expected: rpc.DnfArgs{
				Names:       []string{"vim"},
				LockTimeout: 30,
			},
			canAssumeEnsure: true,
		},

		"names takes precedence over name": {
			input: DnfArgs{
				Name:  ptr.Of("vim"),
				Names: ptr.Of([]string{"curl", "wget"}),
			},
			expected: rpc.DnfArgs{
				Names:       []string{"curl", "wget"},
				LockTimeout: 30,
			},
			canAssumeEnsure: true,
		},

		"installed is normalized to present": {
			input: DnfArgs{
				Name:   ptr.Of("vim"),
				Ensure: ptr.Of("installed"),
			},
			expected: rpc.DnfArgs{
				Names:       []string{"vim"},
				State:       "present",
				LockTimeout: 30,
			},
			canAssumeEnsure: true,
		},

		"removed is normalized to absent": {
			input: DnfArgs{
				Name:   ptr.Of("vim"),
				Ensure: ptr.Of("removed"),
			},
			expected: rpc.DnfArgs{
				Names:       []string{"vim"},
				State:       "absent",
				LockTimeout: 30,
			},
			canAssumeEnsure: true,
		},

		"all options": {
			input: DnfArgs{
				Names:           ptr.Of([]string{"@development", "nodejs >= 20"}),
				Ensure:          ptr.Of("latest"),
				AllowDowngrade:  ptr.Of(true),
				Allowerasing:    ptr.Of(true),
				Autoremove:      ptr.Of(true),
				Best:            ptr.Of(false),
				Bugfix:          ptr.Of(true),
				Cacheonly:       ptr.Of(true),
				ConfFile:        ptr.Of("/etc/dnf/other.conf"),
				DisableExcludes: ptr.Of("all"),
				DisableGpgCheck: ptr.Of(true),
				DisablePlugin:   ptr.Of([]string{"a"}),
				Disablerepo:     ptr.Of([]string{"b"}),
				EnablePlugin:    ptr.Of([]string{"c"}),
				Enablerepo:      ptr.Of([]string{"d"}),
				Exclude:         ptr.Of([]string{"e"}),
				InstallWeakDeps: ptr.Of(false),
				LockTimeout:     ptr.Of(5),
				Nobest:          ptr.Of(true),
				Releasever:      ptr.Of("10"),
				Security:        ptr.Of(true),
				SkipBroken:      ptr.Of(true),
				Sslverify:       ptr.Of(false),
				UpdateCache:     ptr.Of(true),
				UpdateOnly:      ptr.Of(true),
				ValidateCerts:   ptr.Of(false),
			},
			expected: rpc.DnfArgs{
				Names:           []string{"@development", "nodejs >= 20"},
				State:           "latest",
				AllowDowngrade:  true,
				Allowerasing:    true,
				Autoremove:      true,
				Best:            ptr.Of(false),
				Bugfix:          true,
				Cacheonly:       true,
				ConfFile:        "/etc/dnf/other.conf",
				DisableExcludes: "all",
				DisableGpgCheck: true,
				DisablePlugin:   []string{"a"},
				Disablerepo:     []string{"b"},
				EnablePlugin:    []string{"c"},
				Enablerepo:      []string{"d"},
				Exclude:         []string{"e"},
				InstallWeakDeps: ptr.Of(false),
				LockTimeout:     5,
				Nobest:          ptr.Of(true),
				Releasever:      "10",
				Security:        true,
				SkipBroken:      true,
				Sslverify:       ptr.Of(false),
				UpdateCache:     true,
				UpdateOnly:      true,
				ValidateCerts:   ptr.Of(false),
			},
			canAssumeEnsure: true,
		},

		"update all packages": {
			input: DnfArgs{
				Name:   ptr.Of("*"),
				Ensure: ptr.Of("latest"),
			},
			expected: rpc.DnfArgs{
				Names:       []string{"*"},
				State:       "latest",
				LockTimeout: 30,
			},
			canAssumeEnsure: true,
		},

		"update cache only": {
			input: DnfArgs{
				UpdateCache: ptr.Of(true),
			},
			expected: rpc.DnfArgs{
				UpdateCache: true,
				LockTimeout: 30,
			},
			canAssumeEnsure: false,
		},

		"autoremove only": {
			input: DnfArgs{
				Autoremove: ptr.Of(true),
			},
			expected: rpc.DnfArgs{
				Autoremove:  true,
				LockTimeout: 30,
			},
			canAssumeEnsure: false,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			r := Dnf{}
			assert.Equal(t, tc.expected, r.argsToTaskParameters(tc.input))
			assert.Equal(t, tc.canAssumeEnsure, r.canAssumeEnsure(tc.input))
		})
	}
}

func TestDnf_isRetryableError(t *testing.T) {
	t.Parallel()

	r := Dnf{}
	assert.True(t, r.isRetryableError("timed out after 30s waiting for dnf lock held by another process (pid 12)"))
	assert.True(t, r.isRetryableError("Waiting for process with pid 1234 to finish."))
	assert.False(t, r.isRetryableError("Error: Unable to find a match: nonexist"))
}
