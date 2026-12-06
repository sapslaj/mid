package rpc

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/sapslaj/mid/pkg/ptr"
)

func TestParseAptPackageSpec(t *testing.T) {
	t.Parallel()

	tests := map[string]aptPackageSpec{
		"vim":          {Name: "vim"},
		"vim:amd64":    {Name: "vim:amd64"},
		"vim=2:9.1":    {Name: "vim", Operator: "=", Version: "2:9.1"},
		"vim=2:9.1*":   {Name: "vim", Operator: "=", Version: "2:9.1*"},
		"vim>=2:9.1":   {Name: "vim", Operator: ">=", Version: "2:9.1"},
		"vim<=2:9.1-1": {Name: "vim", Operator: "<=", Version: "2:9.1-1"},
	}

	for input, expected := range tests {
		t.Run(input, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, expected, parseAptPackageSpec(input))
		})
	}
}

func TestAptPackageSpec_installArg(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "vim", parseAptPackageSpec("vim").installArg())
	assert.Equal(t, "vim=1.0*", parseAptPackageSpec("vim=1.0*").installArg())
	assert.Equal(t, "vim", parseAptPackageSpec("vim>=1.0").installArg())
	assert.Equal(t, "vim", parseAptPackageSpec("vim:i386").baseName())
}

func TestAptPackageSpec_satisfiedBy(t *testing.T) {
	t.Parallel()

	installed := dpkgPackage{Version: "1.2.3-1", Status: "installed"}

	tests := map[string]struct {
		spec     string
		pkg      dpkgPackage
		expected bool
	}{
		"not installed":       {spec: "vim", pkg: dpkgPackage{}, expected: false},
		"config files only":   {spec: "vim", pkg: dpkgPackage{Version: "1.0", Status: "config-files"}, expected: false},
		"installed":           {spec: "vim", pkg: installed, expected: true},
		"exact version":       {spec: "vim=1.2.3-1", pkg: installed, expected: true},
		"exact version wrong": {spec: "vim=1.2.4-1", pkg: installed, expected: false},
		"version glob":        {spec: "vim=1.2*", pkg: installed, expected: true},
		"version glob wrong":  {spec: "vim=1.3*", pkg: installed, expected: false},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, err := parseAptPackageSpec(tc.spec).satisfiedBy(tc.pkg)
			assert.NoError(t, err)
			assert.Equal(t, tc.expected, got)
		})
	}
}

func TestAptSimulateChanged(t *testing.T) {
	t.Parallel()

	assert.False(t, aptSimulateChanged([]byte(
		"Reading package lists...\nBuilding dependency tree...\nvim is already the newest version (2:9.1).\n0 upgraded, 0 newly installed, 0 to remove and 0 not upgraded.\n",
	)))
	assert.True(t, aptSimulateChanged([]byte(
		"The following NEW packages will be installed:\n  vim\nInst vim (2:9.1 Ubuntu:24.04/noble [amd64])\nConf vim (2:9.1 Ubuntu:24.04/noble [amd64])\n",
	)))
	assert.True(t, aptSimulateChanged([]byte("Remv nano [7.2-2]\n")))
	assert.True(t, aptSimulateChanged([]byte("Purg nano [7.2-2]\n")))
	assert.True(t, aptSimulateChanged([]byte("Del nano 7.2-2 [280 kB]\n")))
}

func TestParseDpkgQuery(t *testing.T) {
	t.Parallel()

	assert.Equal(
		t,
		map[string]dpkgPackage{
			"vim":  {Version: "2:9.1.0016-1ubuntu7", Status: "installed"},
			"nano": {Version: "7.2-2", Status: "config-files"},
			"curl": {Version: "", Status: "not-installed"},
		},
		parseDpkgQuery([]byte(
			"vim\t2:9.1.0016-1ubuntu7\tinstalled\nnano\t7.2-2\tconfig-files\ncurl\t\tnot-installed\n",
		)),
	)
}

func TestParseAptControlFields(t *testing.T) {
	t.Parallel()

	assert.Equal(
		t,
		map[string]string{"Package": "fonts-dejavu-core", "Version": "2.37-2build1"},
		parseAptControlFields([]byte("Package: fonts-dejavu-core\nVersion: 2.37-2build1\n")),
	)
}

func TestAptGetFlags(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		args     AptArgs
		expected []string
	}{
		"defaults": {
			args: AptArgs{},
			expected: []string{
				"-y", "-q",
				"-o", "Dpkg::Options::=--force-confdef",
				"-o", "Dpkg::Options::=--force-confold",
			},
		},
		"everything": {
			args: AptArgs{
				LockTimeout:             120,
				DpkgOptions:             "force-confnew",
				DefaultRelease:          "noble-backports",
				InstallRecommends:       ptr.Of(false),
				AllowUnauthenticated:    true,
				AllowDowngrade:          true,
				AllowChangeHeldPackages: true,
			},
			expected: []string{
				"-y", "-q",
				"-o", "DPkg::Lock::Timeout=120",
				"-o", "Dpkg::Options::=--force-confnew",
				"-t", "noble-backports",
				"-o", "APT::Install-Recommends=no",
				"--allow-unauthenticated",
				"--allow-downgrades",
				"--allow-change-held-packages",
			},
		},
		"force": {
			args: AptArgs{Force: true},
			expected: []string{
				"-y", "-q",
				"-o", "Dpkg::Options::=--force-confdef",
				"-o", "Dpkg::Options::=--force-confold",
				"--allow-unauthenticated",
				"--allow-downgrades",
				"--allow-change-held-packages",
				"--allow-remove-essential",
			},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.expected, aptGetFlags(tc.args))
		})
	}
}
