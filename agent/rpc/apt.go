package rpc

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

type AptArgs struct {
	Names                    []string
	State                    string
	UpdateCache              bool
	UpdateCacheRetries       *int
	UpdateCacheRetryMaxDelay *int
	CacheValidTime           int
	Purge                    bool
	DefaultRelease           string
	InstallRecommends        *bool
	Force                    bool
	Clean                    bool
	AllowUnauthenticated     bool
	AllowDowngrade           bool
	AllowChangeHeldPackages  bool
	Upgrade                  string
	DpkgOptions              string
	Deb                      string
	Autoremove               bool
	Autoclean                bool
	PolicyRcD                *int
	OnlyUpgrade              bool
	FailOnAutoremove         bool
	LockTimeout              int
	Check                    bool
}

type AptResult struct {
	Changed         bool
	PackagesTracked []string
	CacheUpdated    bool
	CacheUpdateTime int64
	Stdout          string
	Stderr          string
}

type aptRun struct {
	args   AptArgs
	result AptResult
}

var aptMutex sync.Mutex

func Apt(args AptArgs) (AptResult, error) {
	aptMutex.Lock()
	defer aptMutex.Unlock()

	a := &aptRun{
		args:   args,
		result: AptResult{PackagesTracked: []string{}},
	}

	if args.PolicyRcD != nil && !args.Check {
		restore, err := setAptPolicyRcD(*args.PolicyRcD)
		if err != nil {
			return a.result, err
		}
		defer restore()
	}

	for _, step := range []func() error{
		a.clean,
		a.updateCache,
		a.upgrade,
		a.deb,
		a.packages,
		a.autoremove,
		a.autoclean,
	} {
		if err := step(); err != nil {
			return a.result, err
		}
	}

	if a.result.CacheUpdated && len(args.Names) == 0 && args.Deb == "" && a.upgradeMode() == "" {
		a.result.Changed = true
	}

	return a.result, nil
}

func (a *aptRun) exec(command ...string) (ExecResult, error) {
	res, err := Exec(ExecArgs{
		Command:     command,
		Environment: map[string]string{"DEBIAN_FRONTEND": "noninteractive"},
	})
	if err != nil {
		return res, err
	}
	a.result.Stdout += string(res.Stdout)
	a.result.Stderr += string(res.Stderr)
	if res.ExitCode != 0 {
		return res, fmt.Errorf(
			"%s failed: exit_code=%d stderr=%s stdout=%s",
			strings.Join(command, " "),
			res.ExitCode,
			res.Stderr,
			res.Stdout,
		)
	}
	return res, nil
}

func (a *aptRun) apply(command ...string) error {
	flags := aptGetFlags(a.args)
	sim, err := a.exec(append(append([]string{"apt-get", "-s"}, flags...), command...)...)
	if err != nil {
		return err
	}
	if !aptSimulateChanged(sim.Stdout) {
		return nil
	}
	a.result.Changed = true
	if a.args.Check {
		return nil
	}
	_, err = a.exec(append(append([]string{"apt-get"}, flags...), command...)...)
	return err
}

func (a *aptRun) clean() error {
	if !a.args.Clean {
		return nil
	}
	for _, pattern := range []string{"/var/cache/apt/archives/*.deb", "/var/cache/apt/archives/partial/*.deb"} {
		matches, _ := filepath.Glob(pattern)
		if len(matches) > 0 {
			a.result.Changed = true
		}
	}
	if a.args.Check {
		return nil
	}
	_, err := a.exec(append(append([]string{"apt-get"}, aptGetFlags(a.args)...), "clean")...)
	return err
}

func (a *aptRun) updateCache() error {
	if !a.args.UpdateCache && a.args.CacheValidTime <= 0 {
		return nil
	}

	if a.args.CacheValidTime > 0 {
		mtime := aptCacheMtime()
		if time.Since(mtime) < time.Duration(a.args.CacheValidTime)*time.Second {
			a.result.CacheUpdateTime = mtime.Unix()
			return nil
		}
	}

	a.result.CacheUpdated = true
	if a.args.Check {
		return nil
	}

	retries := 5
	if a.args.UpdateCacheRetries != nil {
		retries = *a.args.UpdateCacheRetries
	}
	maxDelay := 12
	if a.args.UpdateCacheRetryMaxDelay != nil {
		maxDelay = *a.args.UpdateCacheRetryMaxDelay
	}

	for attempt := 0; ; attempt++ {
		_, err := a.exec(append(append([]string{"apt-get"}, aptGetFlags(a.args)...), "update")...)
		if err == nil {
			break
		}
		if attempt >= retries {
			return err
		}
		time.Sleep(time.Duration(min(1<<attempt, maxDelay)) * time.Second)
	}

	a.result.CacheUpdateTime = time.Now().Unix()
	return nil
}

func (a *aptRun) upgradeMode() string {
	if a.args.Upgrade != "" && a.args.Upgrade != "no" {
		return a.args.Upgrade
	}
	if a.isUpgradeAll() {
		return "yes"
	}
	return ""
}

func (a *aptRun) isUpgradeAll() bool {
	return len(a.args.Names) == 1 && a.args.Names[0] == "*" && a.args.State == "latest"
}

func (a *aptRun) upgrade() error {
	command := []string{}
	switch a.upgradeMode() {
	case "":
		return nil
	case "full", "dist":
		command = append(command, "dist-upgrade")
	default:
		command = append(command, "upgrade", "--with-new-pkgs")
	}
	if a.args.FailOnAutoremove {
		command = append(command, "--no-remove")
	}
	return a.apply(command...)
}

func (a *aptRun) deb() error {
	if a.args.Deb == "" {
		return nil
	}

	debPath := a.args.Deb
	if strings.Contains(debPath, "://") {
		downloaded, err := downloadToTemp(debPath, "mid-apt-*.deb")
		if err != nil {
			return err
		}
		defer os.Remove(downloaded)
		debPath = downloaded
	}
	debPath, err := filepath.Abs(debPath)
	if err != nil {
		return err
	}

	fields, err := a.exec("dpkg-deb", "-f", debPath, "Package", "Version")
	if err != nil {
		return err
	}
	info := parseAptControlFields(fields.Stdout)
	a.result.PackagesTracked = append(a.result.PackagesTracked, info["Package"])

	installed, err := dpkgQueryInstalled()
	if err != nil {
		return err
	}
	if pkg, ok := installed[info["Package"]]; ok && pkg.Installed() && pkg.Version == info["Version"] {
		return nil
	}

	return a.apply("install", debPath)
}

func (a *aptRun) packages() error {
	if len(a.args.Names) == 0 || a.isUpgradeAll() {
		return nil
	}

	specs, err := expandAptPackageSpecs(a.args.Names)
	if err != nil {
		return err
	}
	if len(specs) == 0 {
		return nil
	}
	names := make([]string, len(specs))
	for i, spec := range specs {
		names[i] = spec.Name
	}
	a.result.PackagesTracked = append(a.result.PackagesTracked, names...)

	installed, err := dpkgQueryInstalled()
	if err != nil {
		return err
	}

	switch a.args.State {
	case "absent":
		targets := []string{}
		for _, spec := range specs {
			pkg, ok := installed[spec.baseName()]
			if ok && (pkg.Installed() || (a.args.Purge && pkg.Status == "config-files")) {
				targets = append(targets, spec.Name)
			}
		}
		if len(targets) == 0 {
			return nil
		}
		command := []string{"remove"}
		if a.args.Purge {
			command = append(command, "--purge")
		}
		return a.apply(append(command, targets...)...)
	case "build-dep":
		return a.apply(append([]string{"build-dep"}, names...)...)
	case "fixed":
		return a.apply(append([]string{"install", "--fix-broken"}, names...)...)
	}

	targets := []string{}
	for _, spec := range specs {
		if a.args.State != "latest" {
			satisfied, err := spec.satisfiedBy(installed[spec.baseName()])
			if err != nil {
				return err
			}
			if satisfied {
				continue
			}
		}
		targets = append(targets, spec.installArg())
	}
	if len(targets) == 0 {
		return nil
	}
	command := []string{"install"}
	if a.args.OnlyUpgrade {
		command = append(command, "--only-upgrade")
	}
	if a.args.FailOnAutoremove {
		command = append(command, "--no-remove")
	}
	return a.apply(append(command, targets...)...)
}

func (a *aptRun) autoremove() error {
	if !a.args.Autoremove {
		return nil
	}
	if a.args.Purge {
		return a.apply("autoremove", "--purge")
	}
	return a.apply("autoremove")
}

func (a *aptRun) autoclean() error {
	if !a.args.Autoclean {
		return nil
	}
	return a.apply("autoclean")
}

func aptGetFlags(args AptArgs) []string {
	flags := []string{"-y", "-q"}
	if args.LockTimeout > 0 {
		flags = append(flags, "-o", "DPkg::Lock::Timeout="+strconv.Itoa(args.LockTimeout))
	}
	dpkgOptions := args.DpkgOptions
	if dpkgOptions == "" {
		dpkgOptions = "force-confdef,force-confold"
	}
	for opt := range strings.SplitSeq(dpkgOptions, ",") {
		flags = append(flags, "-o", "Dpkg::Options::=--"+strings.TrimSpace(opt))
	}
	if args.DefaultRelease != "" {
		flags = append(flags, "-t", args.DefaultRelease)
	}
	if args.InstallRecommends != nil {
		value := "no"
		if *args.InstallRecommends {
			value = "yes"
		}
		flags = append(flags, "-o", "APT::Install-Recommends="+value)
	}
	if args.AllowUnauthenticated || args.Force {
		flags = append(flags, "--allow-unauthenticated")
	}
	if args.AllowDowngrade || args.Force {
		flags = append(flags, "--allow-downgrades")
	}
	if args.AllowChangeHeldPackages || args.Force {
		flags = append(flags, "--allow-change-held-packages")
	}
	if args.Force {
		flags = append(flags, "--allow-remove-essential")
	}
	return flags
}

func aptSimulateChanged(stdout []byte) bool {
	for line := range strings.Lines(string(stdout)) {
		for _, prefix := range []string{"Inst ", "Remv ", "Purg ", "Del "} {
			if strings.HasPrefix(line, prefix) {
				return true
			}
		}
	}
	return false
}

func aptCacheMtime() time.Time {
	var latest time.Time
	for _, p := range []string{"/var/lib/apt/periodic/update-success-stamp", "/var/lib/apt/lists"} {
		info, err := os.Stat(p)
		if err == nil && info.ModTime().After(latest) {
			latest = info.ModTime()
		}
	}
	return latest
}

type aptPackageSpec struct {
	Name     string
	Operator string
	Version  string
}

func parseAptPackageSpec(s string) aptPackageSpec {
	for _, op := range []string{">=", "<=", "="} {
		if name, version, ok := strings.Cut(s, op); ok {
			return aptPackageSpec{Name: name, Operator: op, Version: version}
		}
	}
	return aptPackageSpec{Name: s}
}

func (s aptPackageSpec) baseName() string {
	name, _, _ := strings.Cut(s.Name, ":")
	return name
}

func (s aptPackageSpec) installArg() string {
	if s.Operator == "=" {
		return s.Name + "=" + s.Version
	}
	return s.Name
}

func (s aptPackageSpec) satisfiedBy(pkg dpkgPackage) (bool, error) {
	if !pkg.Installed() {
		return false, nil
	}
	switch s.Operator {
	case "=":
		return path.Match(s.Version, pkg.Version)
	case ">=":
		return dpkgCompareVersions(pkg.Version, "ge", s.Version)
	case "<=":
		return dpkgCompareVersions(pkg.Version, "le", s.Version)
	}
	return true, nil
}

func expandAptPackageSpecs(names []string) ([]aptPackageSpec, error) {
	specs := []aptPackageSpec{}
	var available []string
	for _, name := range names {
		spec := parseAptPackageSpec(name)
		if spec.Operator != "" || !strings.ContainsAny(spec.Name, "*?[") {
			specs = append(specs, spec)
			continue
		}
		if available == nil {
			res, err := Exec(ExecArgs{Command: []string{"apt-cache", "pkgnames"}})
			if err != nil {
				return nil, err
			}
			if res.ExitCode != 0 {
				return nil, fmt.Errorf("apt-cache pkgnames failed: exit_code=%d stderr=%s", res.ExitCode, res.Stderr)
			}
			available = strings.Fields(string(res.Stdout))
		}
		for _, candidate := range available {
			if ok, _ := path.Match(spec.Name, candidate); ok {
				specs = append(specs, aptPackageSpec{Name: candidate})
			}
		}
	}
	return specs, nil
}

type dpkgPackage struct {
	Version string
	Status  string
}

func (p dpkgPackage) Installed() bool {
	return p.Status == "installed"
}

func dpkgQueryInstalled() (map[string]dpkgPackage, error) {
	res, err := Exec(ExecArgs{
		Command: []string{"dpkg-query", "-W", "-f", "${Package}\t${Version}\t${db:Status-Status}\n"},
	})
	if err != nil {
		return nil, err
	}
	if res.ExitCode != 0 {
		return nil, fmt.Errorf("dpkg-query failed: exit_code=%d stderr=%s", res.ExitCode, res.Stderr)
	}
	return parseDpkgQuery(res.Stdout), nil
}

func parseDpkgQuery(stdout []byte) map[string]dpkgPackage {
	packages := map[string]dpkgPackage{}
	for line := range strings.Lines(string(stdout)) {
		fields := strings.Split(strings.TrimRight(line, "\n"), "\t")
		if len(fields) != 3 {
			continue
		}
		packages[fields[0]] = dpkgPackage{Version: fields[1], Status: fields[2]}
	}
	return packages
}

func dpkgCompareVersions(a, op, b string) (bool, error) {
	res, err := Exec(ExecArgs{Command: []string{"dpkg", "--compare-versions", a, op, b}})
	if err != nil {
		return false, err
	}
	return res.ExitCode == 0, nil
}

func parseAptControlFields(stdout []byte) map[string]string {
	fields := map[string]string{}
	for line := range strings.Lines(string(stdout)) {
		if key, value, ok := strings.Cut(line, ":"); ok {
			fields[key] = strings.TrimSpace(value)
		}
	}
	return fields
}

func downloadToTemp(url string, pattern string) (string, error) {
	resp, err := http.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("downloading %s: %s", url, resp.Status)
	}

	f, err := os.CreateTemp("", pattern)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if _, err := io.Copy(f, resp.Body); err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

func setAptPolicyRcD(code int) (func(), error) {
	const policyRcD = "/usr/sbin/policy-rc.d"
	backup, readErr := os.ReadFile(policyRcD)
	err := os.WriteFile(policyRcD, fmt.Appendf(nil, "#!/bin/sh\nexit %d\n", code), 0o755)
	if err != nil {
		return nil, err
	}
	return func() {
		if readErr == nil {
			os.WriteFile(policyRcD, backup, 0o755)
		} else {
			os.Remove(policyRcD)
		}
	}, nil
}
