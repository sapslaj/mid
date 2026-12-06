package rpc

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/sapslaj/mid/pkg/ptr"
)

func TestParseDnfSpec(t *testing.T) {
	t.Parallel()

	tests := map[string]dnfSpec{
		"vim":                 {Raw: "vim", Name: "vim"},
		"vim-enhanced-9.1":    {Raw: "vim-enhanced-9.1", Name: "vim-enhanced-9.1"},
		"vim-*":               {Raw: "vim-*", Name: "vim-*"},
		"bash >= 5":           {Raw: "bash >= 5", Name: "bash", Operator: ">=", Version: "5"},
		"bash>=5":             {Raw: "bash>=5", Name: "bash", Operator: ">=", Version: "5"},
		"bash == 5.2":         {Raw: "bash == 5.2", Name: "bash", Operator: "=", Version: "5.2"},
		"bash = 0:5.2-1":      {Raw: "bash = 0:5.2-1", Name: "bash", Operator: "=", Version: "0:5.2-1"},
		"bash < 6":            {Raw: "bash < 6", Name: "bash", Operator: "<", Version: "6"},
		"bash <= 6":           {Raw: "bash <= 6", Name: "bash", Operator: "<=", Version: "6"},
		"bash > 4":            {Raw: "bash > 4", Name: "bash", Operator: ">", Version: "4"},
		"@development":        {Raw: "@development", Name: "development", Kind: dnfSpecGroup},
		"@Development Tools":  {Raw: "@Development Tools", Name: "Development Tools", Kind: dnfSpecGroup},
		"@^server-product":    {Raw: "@^server-product", Name: "^server-product", Kind: dnfSpecGroup},
		"@nodejs:20":          {Raw: "@nodejs:20", Name: "nodejs:20", Kind: dnfSpecModule},
		"@nodejs:20/minimal":  {Raw: "@nodejs:20/minimal", Name: "nodejs:20/minimal", Kind: dnfSpecModule},
		"/tmp/foo-1.0.rpm":    {Raw: "/tmp/foo-1.0.rpm", Name: "/tmp/foo-1.0.rpm", Kind: dnfSpecFile},
		"https://x/y.rpm":     {Raw: "https://x/y.rpm", Name: "https://x/y.rpm", Kind: dnfSpecFile},
		"https://x/latest?v1": {Raw: "https://x/latest?v1", Name: "https://x/latest?v1", Kind: dnfSpecFile},
	}

	for input, expected := range tests {
		t.Run(input, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, expected, parseDnfSpec(input))
		})
	}
}

func TestDnfSpec_helpers(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "bash >= 5", parseDnfSpec("bash>=5").installArg())
	assert.Equal(t, "vim", parseDnfSpec("vim").installArg())
	assert.Equal(t, "bash", parseDnfSpec("bash>=5").trackedName())
	assert.Equal(t, "@development", parseDnfSpec("@development").trackedName())
	assert.Equal(t, "@nodejs:20", parseDnfSpec("@nodejs:20").trackedName())
	assert.True(t, parseDnfSpec("vim-*").isGlob())
	assert.False(t, parseDnfSpec("vim").isGlob())
	assert.False(t, parseDnfSpec("@dev*").isGlob())
}

func TestRpmvercmp(t *testing.T) {
	t.Parallel()

	// Cases from rpm's tests/rpmvercmp.at
	tests := []struct {
		a, b     string
		expected int
	}{
		{"1.0", "1.0", 0},
		{"1.0", "2.0", -1},
		{"2.0", "1.0", 1},
		{"2.0.1", "2.0.1", 0},
		{"2.0", "2.0.1", -1},
		{"2.0.1", "2.0", 1},
		{"2.0.1a", "2.0.1a", 0},
		{"2.0.1a", "2.0.1", 1},
		{"2.0.1", "2.0.1a", -1},
		{"5.5p1", "5.5p1", 0},
		{"5.5p1", "5.5p2", -1},
		{"5.5p2", "5.5p1", 1},
		{"5.5p10", "5.5p10", 0},
		{"5.5p1", "5.5p10", -1},
		{"5.5p10", "5.5p1", 1},
		{"10xyz", "10.1xyz", -1},
		{"10.1xyz", "10xyz", 1},
		{"xyz10", "xyz10", 0},
		{"xyz10", "xyz10.1", -1},
		{"xyz10.1", "xyz10", 1},
		{"xyz.4", "xyz.4", 0},
		{"xyz.4", "8", -1},
		{"8", "xyz.4", 1},
		{"xyz.4", "2", -1},
		{"2", "xyz.4", 1},
		{"5.5p2", "5.6p1", -1},
		{"5.6p1", "5.5p2", 1},
		{"5.6p1", "6.5p1", -1},
		{"6.5p1", "5.6p1", 1},
		{"6.0.rc1", "6.0", 1},
		{"6.0", "6.0.rc1", -1},
		{"10b2", "10a1", 1},
		{"10a2", "10b2", -1},
		{"1.0aa", "1.0aa", 0},
		{"1.0a", "1.0aa", -1},
		{"1.0aa", "1.0a", 1},
		{"10.0001", "10.0001", 0},
		{"10.0001", "10.1", 0},
		{"10.1", "10.0001", 0},
		{"10.0001", "10.0039", -1},
		{"10.0039", "10.0001", 1},
		{"4.999.9", "5.0", -1},
		{"5.0", "4.999.9", 1},
		{"20101121", "20101121", 0},
		{"20101121", "20101122", -1},
		{"20101122", "20101121", 1},
		{"2_0", "2_0", 0},
		{"2.0", "2_0", 0},
		{"2_0", "2.0", 0},
		{"a", "a", 0},
		{"a+", "a+", 0},
		{"a+", "a_", 0},
		{"a_", "a+", 0},
		{"+a", "+a", 0},
		{"+a", "_a", 0},
		{"_a", "+a", 0},
		{"+_", "+_", 0},
		{"_+", "+_", 0},
		{"_+", "_+", 0},
		{"+", "_", 0},
		{"_", "+", 0},
		{"1.0~rc1", "1.0~rc1", 0},
		{"1.0~rc1", "1.0", -1},
		{"1.0", "1.0~rc1", 1},
		{"1.0~rc1", "1.0~rc2", -1},
		{"1.0~rc2", "1.0~rc1", 1},
		{"1.0~rc1~git123", "1.0~rc1~git123", 0},
		{"1.0~rc1~git123", "1.0~rc1", -1},
		{"1.0~rc1", "1.0~rc1~git123", 1},
		{"1.0^", "1.0^", 0},
		{"1.0^", "1.0", 1},
		{"1.0", "1.0^", -1},
		{"1.0^git1", "1.0^git1", 0},
		{"1.0^git1", "1.0", 1},
		{"1.0", "1.0^git1", -1},
		{"1.0^git1", "1.0^git2", -1},
		{"1.0^git2", "1.0^git1", 1},
		{"1.0^git1", "1.01", -1},
		{"1.01", "1.0^git1", 1},
		{"1.0^20160101", "1.0^20160101", 0},
		{"1.0^20160101", "1.0.1", -1},
		{"1.0.1", "1.0^20160101", 1},
		{"1.0^20160101^git1", "1.0^20160101^git1", 0},
		{"1.0^20160102", "1.0^20160101^git1", 1},
		{"1.0^20160101^git1", "1.0^20160102", -1},
		{"1.0~rc1^git1", "1.0~rc1^git1", 0},
		{"1.0~rc1^git1", "1.0~rc1", 1},
		{"1.0~rc1", "1.0~rc1^git1", -1},
		{"1.0^git1~pre", "1.0^git1~pre", 0},
		{"1.0^git1", "1.0^git1~pre", 1},
		{"1.0^git1~pre", "1.0^git1", -1},
	}

	for _, tc := range tests {
		assert.Equal(t, tc.expected, rpmvercmp(tc.a, tc.b), "rpmvercmp(%q, %q)", tc.a, tc.b)
	}
}

func TestCompareEVR(t *testing.T) {
	t.Parallel()

	assert.Equal(t, 0, compareEVR("0:5.2.26-6.el10", "5.2.26"))
	assert.Equal(t, 1, compareEVR("0:5.2.26-6.el10", "5.2"))
	assert.Equal(t, 0, compareEVR("0:5.2.26-6.el10", "5.2.26-6.el10"))
	assert.Equal(t, 1, compareEVR("0:5.2.26-6.el10", "5.2.26-5.el10"))
	assert.Equal(t, -1, compareEVR("0:5.2.26-6.el10", "1:1.0"))
	// Epoch is ignored when the wanted version doesn't specify one.
	assert.Equal(t, -1, compareEVR("2:9.1.083-26.el10", "9.2"))

	assert.True(t, evrSatisfies("2:9.1.083-26.el10", ">=", "9"))
	assert.True(t, evrSatisfies("2:9.1.083-26.el10", "<", "9.2"))
	assert.True(t, evrSatisfies("2:9.1.083-26.el10", "=", "9.1.083"))
	assert.False(t, evrSatisfies("2:9.1.083-26.el10", ">", "9.1.083"))
	assert.True(t, evrSatisfies("2:9.1.083-26.el10", "<=", "9.1.083"))
}

func TestDnfSimulateChanged(t *testing.T) {
	t.Parallel()

	dnf4Changed := ExecResult{
		ExitCode: 1,
		Stdout: []byte(`Dependencies resolved.
================================================================================
 Package             Arch        Version                   Repository      Size
================================================================================
Installing:
 vim-enhanced        x86_64      2:9.1.083-26.el10_3       appstream      1.9 M

Transaction Summary
================================================================================
Install  5 Packages

Total download size: 10 M
`),
		Stderr: []byte("Operation aborted.\n"),
	}
	changed, err := dnfSimulateChanged(dnf4Changed)
	assert.NoError(t, err)
	assert.True(t, changed)

	dnf5Changed := ExecResult{
		ExitCode: 1,
		Stdout: []byte(`Package                  Arch   Version           Repository      Size
Installing:
 vim-enhanced            x86_64 2:9.2.1302-3.fc45 updates      4.5 MiB

Transaction Summary:
 Installing:         8 packages

`),
		Stderr: []byte("Operation aborted by the user.\n"),
	}
	changed, err = dnfSimulateChanged(dnf5Changed)
	assert.NoError(t, err)
	assert.True(t, changed)

	nothing := ExecResult{ExitCode: 0, Stdout: []byte("Dependencies resolved.\nNothing to do.\nComplete!\n")}
	changed, err = dnfSimulateChanged(nothing)
	assert.NoError(t, err)
	assert.False(t, changed)

	failed := ExecResult{ExitCode: 1, Stderr: []byte("Error: Unable to find a match: nonexist\n")}
	_, err = dnfSimulateChanged(failed)
	assert.Error(t, err)
}

func TestDnfFlags(t *testing.T) {
	t.Parallel()

	args := DnfArgs{
		Allowerasing:    true,
		Best:            ptr.Of(true),
		Bugfix:          true,
		Cacheonly:       true,
		ConfFile:        "/etc/dnf/other.conf",
		DisableExcludes: "all",
		DisableGpgCheck: true,
		DisablePlugin:   []string{"a", "b"},
		Disablerepo:     []string{"c"},
		EnablePlugin:    []string{"d"},
		Enablerepo:      []string{"e", "f"},
		Exclude:         []string{"g"},
		InstallWeakDeps: ptr.Of(false),
		Releasever:      "10",
		Security:        true,
		SkipBroken:      true,
		Sslverify:       ptr.Of(true),
	}

	assert.Equal(t, []string{
		"--config=/etc/dnf/other.conf",
		"-C",
		"--releasever=10",
		"--enablerepo=e,f",
		"--disablerepo=c",
		"--exclude=g",
		"--disableexcludes=all",
		"--enableplugin=d",
		"--disableplugin=a,b",
		"--nogpgcheck",
		"--setopt=sslverify=True",
		"--setopt=install_weak_deps=False",
		"--best",
		"--skip-broken",
		"--allowerasing",
		"--security",
		"--bugfix",
	}, dnfFlags(args, false, true, true))

	assert.Equal(t, []string{
		"--config=/etc/dnf/other.conf",
		"-C",
		"--releasever=10",
		"--enablerepo=e,f",
		"--disablerepo=c",
		"--exclude=g",
		"--setopt=disable_excludes=all",
		"--enableplugin=d",
		"--disableplugin=a,b",
		"--nogpgcheck",
		"--setopt=sslverify=True",
		"--setopt=install_weak_deps=False",
		"--best",
		"--setopt=skip_broken=True",
		"--setopt=skip_unavailable=True",
	}, dnfFlags(args, true, false, false))

	assert.Equal(t, []string{"--nobest"}, dnfFlags(DnfArgs{Best: ptr.Of(true), Nobest: ptr.Of(true)}, false, false, false))
	assert.Equal(t, []string{"--nobest"}, dnfFlags(DnfArgs{Best: ptr.Of(false)}, true, false, false))
}

func TestParseDnf4GroupList(t *testing.T) {
	t.Parallel()

	stdout := []byte(`User-Agent: constructed: 'libdnf (Rocky Linux 10.2; generic; Linux.x86_64)'
baseos: using metadata from Sat Dec  5 17:17:02 2026.
Installed Environment Groups:
   Server (server-product-environment)
Installed Groups:
   Console Internet Tools (console-internet)
   .NET Development (dotnet)
Available Groups:
   Development Tools (development)
`)
	assert.Equal(t, []dnfGroup{
		{ID: "server-product-environment", Name: "Server"},
		{ID: "console-internet", Name: "Console Internet Tools"},
		{ID: "dotnet", Name: ".NET Development"},
	}, parseDnf4GroupList(stdout))
}

func TestParseDnf5GroupList(t *testing.T) {
	t.Parallel()

	stdout := []byte(`ID                   Name                              Installed
c-development        C Development Tools and Libraries       yes
kde-desktop          KDE                                      no
`)
	groups := parseDnf5GroupList(stdout)
	assert.Equal(t, []dnfGroup{
		{ID: "c-development", Name: "C Development Tools and Libraries"},
	}, groups)

	assert.True(t, groups[0].matches("@c-development"))
	assert.True(t, groups[0].matches("@c development tools and libraries"))
	assert.False(t, groups[0].matches("@development"))
	assert.True(t, dnfGroup{ID: "server-product-environment"}.matches("@^server-product-environment"))
}
