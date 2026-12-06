package resource

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/sapslaj/mid/agent/rpc"
	"github.com/sapslaj/mid/pkg/ptr"
)

func TestApt_argsToTaskParameters(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		input           AptArgs
		expected        rpc.AptArgs
		canAssumeEnsure bool
	}{
		"install single package": {
			input: AptArgs{
				Name: ptr.Of("vim"),
			},
			expected: rpc.AptArgs{
				Names:       []string{"vim"},
				LockTimeout: 120,
			},
			canAssumeEnsure: true,
		},

		"install single package but in a list": {
			input: AptArgs{
				Names: ptr.Of([]string{"vim"}),
			},
			expected: rpc.AptArgs{
				Names:       []string{"vim"},
				LockTimeout: 120,
			},
			canAssumeEnsure: true,
		},

		"install multiple packages": {
			input: AptArgs{
				Names: ptr.Of([]string{"vim", "emacs"}),
			},
			expected: rpc.AptArgs{
				Names:       []string{"vim", "emacs"},
				LockTimeout: 120,
			},
			canAssumeEnsure: true,
		},

		"update repositories and install package": {
			input: AptArgs{
				Name:        ptr.Of("vim"),
				UpdateCache: ptr.Of(true),
			},
			expected: rpc.AptArgs{
				Names:       []string{"vim"},
				UpdateCache: true,
				LockTimeout: 120,
			},
			canAssumeEnsure: true,
		},

		"remove package": {
			input: AptArgs{
				Name:   ptr.Of("emacs"),
				Ensure: ptr.Of("absent"),
			},
			expected: rpc.AptArgs{
				Names:       []string{"emacs"},
				State:       "absent",
				LockTimeout: 120,
			},
			canAssumeEnsure: true,
		},

		"allow downgrade": {
			input: AptArgs{
				Name:           ptr.Of("emacs"),
				AllowDowngrade: ptr.Of(true),
			},
			expected: rpc.AptArgs{
				Names:          []string{"emacs"},
				AllowDowngrade: true,
				LockTimeout:    120,
			},
			canAssumeEnsure: true,
		},

		"fail on autoremove": {
			input: AptArgs{
				Name:             ptr.Of("vim"),
				FailOnAutoremove: ptr.Of(true),
			},
			expected: rpc.AptArgs{
				Names:            []string{"vim"},
				FailOnAutoremove: true,
				LockTimeout:      120,
			},
			canAssumeEnsure: true,
		},

		"install recommends": {
			input: AptArgs{
				Name:              ptr.Of("vim"),
				InstallRecommends: ptr.Of(false),
			},
			expected: rpc.AptArgs{
				Names:             []string{"vim"},
				InstallRecommends: ptr.Of(false),
				LockTimeout:       120,
			},
			canAssumeEnsure: true,
		},

		"update all packages": {
			input: AptArgs{
				Name:   ptr.Of("*"),
				Ensure: ptr.Of("latest"),
			},
			expected: rpc.AptArgs{
				Names:       []string{"*"},
				State:       "latest",
				LockTimeout: 120,
			},
			canAssumeEnsure: true,
		},

		"apt dist-upgrade": {
			input: AptArgs{
				Upgrade: ptr.Of("dist"),
			},
			expected: rpc.AptArgs{
				Upgrade:     "dist",
				LockTimeout: 120,
			},
			canAssumeEnsure: false,
		},

		"apt update": {
			input: AptArgs{
				UpdateCache: ptr.Of(true),
			},
			expected: rpc.AptArgs{
				UpdateCache: true,
				LockTimeout: 120,
			},
			canAssumeEnsure: false,
		},

		"apt update with cache valid time": {
			input: AptArgs{
				UpdateCache:    ptr.Of(true),
				CacheValidTime: ptr.Of(3600),
			},
			expected: rpc.AptArgs{
				UpdateCache:    true,
				CacheValidTime: 3600,
				LockTimeout:    120,
			},
			canAssumeEnsure: false,
		},

		"update and upgrade with dpkg options": {
			input: AptArgs{
				Upgrade:     ptr.Of("dist"),
				UpdateCache: ptr.Of(true),
				DpkgOptions: ptr.Of("force-confold,force-confdef"),
			},
			expected: rpc.AptArgs{
				Upgrade:     "dist",
				UpdateCache: true,
				DpkgOptions: "force-confold,force-confdef",
				LockTimeout: 120,
			},
			canAssumeEnsure: false,
		},

		"install from URL": {
			input: AptArgs{
				Deb: ptr.Of("https://ubuntu.pkgs.org/24.04/ubuntu-universe-amd64/neovim_0.9.5-6ubuntu2_amd64.deb.html"),
			},
			expected: rpc.AptArgs{
				Deb:         "https://ubuntu.pkgs.org/24.04/ubuntu-universe-amd64/neovim_0.9.5-6ubuntu2_amd64.deb.html",
				LockTimeout: 120,
			},
			canAssumeEnsure: true,
		},

		"autoclean": {
			input: AptArgs{
				Autoclean: ptr.Of(true),
			},
			expected: rpc.AptArgs{
				Autoclean:   true,
				LockTimeout: 120,
			},
			canAssumeEnsure: false,
		},

		"autoremove": {
			input: AptArgs{
				Autoremove: ptr.Of(true),
			},
			expected: rpc.AptArgs{
				Autoremove:  true,
				LockTimeout: 120,
			},
			canAssumeEnsure: false,
		},

		"autoremove and purge": {
			input: AptArgs{
				Autoremove: ptr.Of(true),
				Purge:      ptr.Of(true),
			},
			expected: rpc.AptArgs{
				Autoremove:  true,
				Purge:       true,
				LockTimeout: 120,
			},
			canAssumeEnsure: false,
		},

		"clean": {
			input: AptArgs{
				Clean: ptr.Of(true),
			},
			expected: rpc.AptArgs{
				Clean:       true,
				LockTimeout: 120,
			},
			canAssumeEnsure: false,
		},
	}

	for name, tc := range tests {
		tc := tc
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			r := Apt{}

			got := r.argsToTaskParameters(tc.input)

			assert.Equal(t, tc.expected, got)

			canAssumeEnsure := r.canAssumeEnsure(tc.input)
			assert.Equal(t, tc.canAssumeEnsure, canAssumeEnsure)
		})
	}
}
