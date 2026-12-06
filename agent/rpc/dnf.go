package rpc

import (
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

type DnfArgs struct {
	Names           []string
	State           string
	AllowDowngrade  bool
	Allowerasing    bool
	Autoremove      bool
	Best            *bool
	Bugfix          bool
	Cacheonly       bool
	ConfFile        string
	DisableExcludes string
	DisableGpgCheck bool
	DisablePlugin   []string
	Disablerepo     []string
	EnablePlugin    []string
	Enablerepo      []string
	Exclude         []string
	InstallWeakDeps *bool
	LockTimeout     int
	Nobest          *bool
	Releasever      string
	Security        bool
	SkipBroken      bool
	Sslverify       *bool
	UpdateCache     bool
	UpdateOnly      bool
	ValidateCerts   *bool
	Check           bool
}

type DnfResult struct {
	Changed         bool
	PackagesTracked []string
	CacheUpdated    bool
	Stdout          string
	Stderr          string
}

type dnfRun struct {
	args   DnfArgs
	result DnfResult
	dnf5   bool
	// cleanup holds functions to run once the run is finished (e.g. removing
	// downloaded RPMs).
	cleanup []func()
}

var dnfMutex sync.Mutex

func Dnf(args DnfArgs) (DnfResult, error) {
	dnfMutex.Lock()
	defer dnfMutex.Unlock()

	switch args.State {
	case "", "installed":
		args.State = "present"
	case "removed":
		args.State = "absent"
	case "present", "latest", "absent":
	default:
		return DnfResult{}, fmt.Errorf("unsupported dnf state %q", args.State)
	}

	d := &dnfRun{
		args:   args,
		result: DnfResult{PackagesTracked: []string{}},
	}
	defer func() {
		for _, f := range d.cleanup {
			f()
		}
	}()

	for _, step := range []func() error{
		d.detect,
		d.waitForLock,
		d.updateCache,
		d.upgradeAll,
		d.packages,
		d.autoremove,
	} {
		if err := step(); err != nil {
			return d.result, err
		}
	}

	if d.result.CacheUpdated && len(args.Names) == 0 {
		d.result.Changed = true
	}

	return d.result, nil
}

func (d *dnfRun) detect() error {
	path, err := exec.LookPath("dnf")
	if err != nil {
		path, err = exec.LookPath("dnf5")
		if err != nil {
			return errors.New("dnf not found in PATH")
		}
	}
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	}
	if strings.Contains(filepath.Base(path), "dnf5") {
		d.dnf5 = true
		return nil
	}
	res, err := Exec(ExecArgs{Command: []string{path, "--version"}})
	if err != nil {
		return err
	}
	d.dnf5 = strings.Contains(string(res.Stdout), "dnf5")
	return nil
}

// waitForLock waits up to LockTimeout seconds for other package manager
// processes to finish. dnf itself waits indefinitely on the lock, so this is
// what enforces the timeout.
func (d *dnfRun) waitForLock() error {
	if d.args.LockTimeout <= 0 || d.args.Check {
		return nil
	}
	deadline := time.Now().Add(time.Duration(d.args.LockTimeout) * time.Second)
	for {
		pid := findPackageManagerProcess()
		if pid == 0 {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf(
				"timed out after %ds waiting for dnf lock held by another process (pid %d)",
				d.args.LockTimeout,
				pid,
			)
		}
		time.Sleep(time.Second)
	}
}

var dnfLockHolders = []string{"dnf", "dnf-3", "dnf5", "yum", "yum-3", "rpm", "dnf-automatic"}

func findPackageManagerProcess() int {
	self := os.Getpid()
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return 0
	}
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || pid == self {
			continue
		}
		comm, err := os.ReadFile(filepath.Join("/proc", entry.Name(), "comm"))
		if err != nil {
			continue
		}
		if slices.Contains(dnfLockHolders, strings.TrimSpace(string(comm))) {
			return pid
		}
	}
	return 0
}

func (d *dnfRun) exec(command ...string) (ExecResult, error) {
	res, err := Exec(ExecArgs{
		Command:     command,
		Environment: map[string]string{"LC_ALL": "C.UTF-8"},
	})
	if err != nil {
		return res, err
	}
	d.result.Stdout += string(res.Stdout)
	d.result.Stderr += string(res.Stderr)
	return res, nil
}

func (d *dnfRun) execOK(command ...string) (ExecResult, error) {
	res, err := d.exec(command...)
	if err != nil {
		return res, err
	}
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

// query runs a read-only command without recording its output in the result.
func (d *dnfRun) query(command ...string) (ExecResult, error) {
	return Exec(ExecArgs{
		Command:     command,
		Environment: map[string]string{"LC_ALL": "C.UTF-8"},
	})
}

// dnfCommand describes a dnf subcommand to run.
type dnfCommand struct {
	// Verb is the subcommand, e.g. ["install"] or ["module", "remove"].
	Verb []string
	// Transaction is true for subcommands that accept transaction flags such
	// as --allowerasing (install, upgrade).
	Transaction bool
	// Advisories is true for subcommands that accept --security/--bugfix.
	Advisories bool
	Targets    []string
}

func (d *dnfRun) commandLine(cmd dnfCommand, answer string) []string {
	line := append([]string{"dnf"}, cmd.Verb...)
	line = append(line, dnfFlags(d.args, d.dnf5, cmd.Transaction, cmd.Advisories)...)
	line = append(line, answer)
	return append(line, cmd.Targets...)
}

// apply simulates the command with --assumeno, and if it would change
// anything, runs it for real (unless in check mode).
func (d *dnfRun) apply(cmd dnfCommand) error {
	sim, err := d.exec(d.commandLine(cmd, "--assumeno")...)
	if err != nil {
		return err
	}
	changed, err := dnfSimulateChanged(sim)
	if err != nil {
		return fmt.Errorf("%s: %w", strings.Join(d.commandLine(cmd, "--assumeno"), " "), err)
	}
	if !changed {
		return nil
	}
	d.result.Changed = true
	if d.args.Check {
		return nil
	}
	_, err = d.execOK(d.commandLine(cmd, "-y")...)
	return err
}

// dnfSimulateChanged interprets the result of a `dnf --assumeno` run. Both
// dnf4 and dnf5 exit 0 when there is nothing to do and exit 1 with a
// transaction summary when the user "declined" the transaction.
func dnfSimulateChanged(res ExecResult) (bool, error) {
	output := string(res.Stdout) + string(res.Stderr)
	if res.ExitCode == 0 {
		return false, nil
	}
	if res.ExitCode == 1 && strings.Contains(output, "Transaction Summary") &&
		strings.Contains(output, "Operation aborted") {
		return true, nil
	}
	return false, fmt.Errorf("exit_code=%d stderr=%s stdout=%s", res.ExitCode, res.Stderr, res.Stdout)
}

func dnfFlags(args DnfArgs, dnf5 bool, transaction bool, advisories bool) []string {
	flags := []string{}
	if args.ConfFile != "" {
		flags = append(flags, "--config="+args.ConfFile)
	}
	if args.Cacheonly {
		flags = append(flags, "-C")
	}
	if args.Releasever != "" {
		flags = append(flags, "--releasever="+args.Releasever)
	}
	if len(args.Enablerepo) > 0 {
		flags = append(flags, "--enablerepo="+strings.Join(args.Enablerepo, ","))
	}
	if len(args.Disablerepo) > 0 {
		flags = append(flags, "--disablerepo="+strings.Join(args.Disablerepo, ","))
	}
	if len(args.Exclude) > 0 {
		flags = append(flags, "--exclude="+strings.Join(args.Exclude, ","))
	}
	if args.DisableExcludes != "" {
		if dnf5 {
			flags = append(flags, "--setopt=disable_excludes="+args.DisableExcludes)
		} else {
			flags = append(flags, "--disableexcludes="+args.DisableExcludes)
		}
	}
	if len(args.EnablePlugin) > 0 {
		flags = append(flags, "--enableplugin="+strings.Join(args.EnablePlugin, ","))
	}
	if len(args.DisablePlugin) > 0 {
		flags = append(flags, "--disableplugin="+strings.Join(args.DisablePlugin, ","))
	}
	if args.DisableGpgCheck {
		flags = append(flags, "--nogpgcheck")
	}
	if args.Sslverify != nil {
		flags = append(flags, "--setopt=sslverify="+dnfBool(*args.Sslverify))
	}
	if args.InstallWeakDeps != nil {
		flags = append(flags, "--setopt=install_weak_deps="+dnfBool(*args.InstallWeakDeps))
	}
	if args.Nobest != nil && *args.Nobest {
		flags = append(flags, "--nobest")
	} else if args.Best != nil {
		if *args.Best {
			flags = append(flags, "--best")
		} else {
			flags = append(flags, "--nobest")
		}
	}
	if args.SkipBroken {
		if dnf5 {
			flags = append(flags, "--setopt=skip_broken=True", "--setopt=skip_unavailable=True")
		} else {
			flags = append(flags, "--skip-broken")
		}
	}
	if transaction && args.Allowerasing {
		flags = append(flags, "--allowerasing")
	}
	if advisories && args.Security {
		flags = append(flags, "--security")
	}
	if advisories && args.Bugfix {
		flags = append(flags, "--bugfix")
	}
	return flags
}

func dnfBool(b bool) string {
	if b {
		return "True"
	}
	return "False"
}

func (d *dnfRun) updateCache() error {
	if !d.args.UpdateCache {
		return nil
	}
	d.result.CacheUpdated = true
	if d.args.Check {
		return nil
	}
	_, err := d.execOK(d.commandLine(dnfCommand{Verb: []string{"makecache"}}, "--refresh")...)
	return err
}

func (d *dnfRun) isUpgradeAll() bool {
	return len(d.args.Names) == 1 && d.args.Names[0] == "*" && d.args.State == "latest"
}

func (d *dnfRun) upgradeAll() error {
	if !d.isUpgradeAll() {
		return nil
	}
	return d.apply(dnfCommand{Verb: []string{"upgrade"}, Transaction: true, Advisories: true})
}

func (d *dnfRun) autoremove() error {
	if !d.args.Autoremove {
		return nil
	}
	return d.apply(dnfCommand{Verb: []string{"autoremove"}})
}

type dnfSpecKind int

const (
	dnfSpecPackage dnfSpecKind = iota
	dnfSpecGroup
	dnfSpecModule
	dnfSpecFile
)

type dnfSpec struct {
	Raw      string
	Kind     dnfSpecKind
	Name     string
	Operator string
	Version  string
}

var dnfOperators = []string{">=", "<=", "==", "=", ">", "<"}

func parseDnfSpec(s string) dnfSpec {
	s = strings.TrimSpace(s)
	spec := dnfSpec{Raw: s, Name: s}

	if strings.HasPrefix(s, "@") {
		name := strings.TrimPrefix(s, "@")
		spec.Name = name
		if strings.ContainsAny(name, ":/") {
			spec.Kind = dnfSpecModule
		} else {
			spec.Kind = dnfSpecGroup
		}
		return spec
	}

	if strings.Contains(s, "://") || strings.HasSuffix(s, ".rpm") {
		spec.Kind = dnfSpecFile
		return spec
	}

	for _, op := range dnfOperators {
		if name, version, ok := strings.Cut(s, op); ok {
			spec.Name = strings.TrimSpace(name)
			spec.Version = strings.TrimSpace(version)
			spec.Operator = op
			if op == "==" {
				spec.Operator = "="
			}
			return spec
		}
	}

	return spec
}

func (s dnfSpec) isGlob() bool {
	return s.Kind == dnfSpecPackage && s.Operator == "" && strings.ContainsAny(s.Name, "*?[")
}

// installArg is the argument to pass to dnf install for this spec.
func (s dnfSpec) installArg() string {
	if s.Operator != "" {
		return s.Name + " " + s.Operator + " " + s.Version
	}
	return s.Raw
}

// trackedName is the name recorded in PackagesTracked. Package specs are
// tracked by their name without the version constraint, groups and modules
// by their raw spec. Files are tracked by the package name inside the RPM,
// which is resolved separately.
func (s dnfSpec) trackedName() string {
	switch s.Kind {
	case dnfSpecGroup, dnfSpecModule:
		return s.Raw
	}
	return s.Name
}

// rpmFile is a resolved local or remote RPM file.
type rpmFile struct {
	Path string
	Name string
	EVR  string
}

func (d *dnfRun) resolveFile(spec dnfSpec) (rpmFile, error) {
	path := spec.Raw
	if strings.Contains(path, "://") {
		downloaded, err := downloadRPM(path, d.args.ValidateCerts == nil || *d.args.ValidateCerts)
		if err != nil {
			return rpmFile{}, err
		}
		d.cleanup = append(d.cleanup, func() { os.Remove(downloaded) })
		path = downloaded
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return rpmFile{}, err
	}
	res, err := d.query(
		"rpm", "-qp", "--nosignature", "--nodigest",
		"--qf", "%{NAME}\t%{EPOCHNUM}:%{VERSION}-%{RELEASE}\n",
		path,
	)
	if err != nil {
		return rpmFile{}, err
	}
	if res.ExitCode != 0 {
		return rpmFile{}, fmt.Errorf("reading rpm header of %s failed: %s", spec.Raw, res.Stderr)
	}
	name, evr, ok := strings.Cut(strings.TrimSpace(string(res.Stdout)), "\t")
	if !ok {
		return rpmFile{}, fmt.Errorf("unexpected rpm header output for %s: %q", spec.Raw, res.Stdout)
	}
	return rpmFile{Path: path, Name: name, EVR: evr}, nil
}

func downloadRPM(url string, validateCerts bool) (string, error) {
	if validateCerts {
		return downloadToTemp(url, "mid-dnf-*.rpm")
	}
	client := &http.Client{
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, //nolint:gosec // explicitly requested
		},
	}
	resp, err := client.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("downloading %s: %s", url, resp.Status)
	}
	f, err := os.CreateTemp("", "mid-dnf-*.rpm")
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

// rpmInstalled returns a map of installed package name to the EVRs installed
// for packages matching the query (a name, NVR, or glob). If whatprovides is
// set, the query is a capability instead.
func (d *dnfRun) rpmInstalled(query string, whatprovides bool) (map[string][]string, error) {
	command := []string{"rpm", "-q", "--qf", "%{NAME}\t%{EPOCHNUM}:%{VERSION}-%{RELEASE}\n"}
	if whatprovides {
		command = append(command, "--whatprovides")
	} else if strings.ContainsAny(query, "*?[") {
		command = append(command, "-a")
	}
	res, err := d.query(append(command, query)...)
	if err != nil {
		return nil, err
	}
	installed := map[string][]string{}
	if res.ExitCode != 0 {
		return installed, nil
	}
	for line := range strings.Lines(string(res.Stdout)) {
		name, evr, ok := strings.Cut(strings.TrimSpace(line), "\t")
		if !ok {
			continue
		}
		installed[name] = append(installed[name], evr)
	}
	return installed, nil
}

// installedFor resolves a package spec to installed packages, trying the
// spec as a package name/NVR/glob first and as a capability second.
func (d *dnfRun) installedFor(spec dnfSpec) (map[string][]string, error) {
	installed, err := d.rpmInstalled(spec.Name, false)
	if err != nil || len(installed) > 0 || spec.isGlob() {
		return installed, err
	}
	return d.rpmInstalled(spec.Name, true)
}

func sortedKeys(m map[string][]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// packageSatisfied reports whether a package spec is already satisfied for
// state=present.
func (d *dnfRun) packageSatisfied(spec dnfSpec) (bool, error) {
	installed, err := d.installedFor(spec)
	if err != nil {
		return false, err
	}
	if spec.Operator == "" {
		if len(installed) > 0 {
			return true, nil
		}
		if !d.args.AllowDowngrade {
			return d.newerInstalled(spec.Name)
		}
		return false, nil
	}
	for _, evrs := range installed {
		for _, evr := range evrs {
			if evrSatisfies(evr, spec.Operator, spec.Version) {
				return true, nil
			}
			if !d.args.AllowDowngrade && (spec.Operator == "=" || spec.Operator == "<=" || spec.Operator == "<") &&
				compareEVR(evr, spec.Version) > 0 {
				// Satisfying the spec would require a downgrade.
				return true, nil
			}
		}
	}
	return false, nil
}

var dnfArchSuffix = regexp.MustCompile(`\.(noarch|x86_64|i[3-6]86|aarch64|ppc64le|s390x|armv7hl|src)$`)

// newerInstalled handles NVR-style specs (e.g. "foo-1.2-3") that are not
// installed: if a newer version of the same package is installed, installing
// the spec would be a downgrade.
func (d *dnfRun) newerInstalled(nvr string) (bool, error) {
	if strings.ContainsAny(nvr, "*?[") {
		return false, nil
	}
	stripped := dnfArchSuffix.ReplaceAllString(nvr, "")
	for i := len(stripped) - 1; i > 0; i-- {
		if stripped[i] != '-' || i+1 >= len(stripped) || stripped[i+1] < '0' || stripped[i+1] > '9' {
			continue
		}
		name, version := stripped[:i], stripped[i+1:]
		installed, err := d.rpmInstalled(name, false)
		if err != nil {
			return false, err
		}
		for _, evr := range installed[name] {
			if compareEVR(evr, version) > 0 {
				return true, nil
			}
		}
	}
	return false, nil
}

func (d *dnfRun) installedGroups() ([]dnfGroup, error) {
	var commands [][]string
	if d.dnf5 {
		commands = [][]string{
			{"dnf", "-q", "group", "list", "--installed", "--hidden"},
			{"dnf", "-q", "environment", "list", "--installed"},
		}
	} else {
		commands = [][]string{
			{"dnf", "-q", "group", "list", "--installed", "-v"},
		}
	}
	groups := []dnfGroup{}
	for _, command := range commands {
		res, err := d.query(command...)
		if err != nil {
			return nil, err
		}
		if res.ExitCode != 0 {
			return nil, fmt.Errorf("%s failed: exit_code=%d stderr=%s", strings.Join(command, " "), res.ExitCode, res.Stderr)
		}
		if d.dnf5 {
			groups = append(groups, parseDnf5GroupList(res.Stdout)...)
		} else {
			groups = append(groups, parseDnf4GroupList(res.Stdout)...)
		}
	}
	return groups, nil
}

type dnfGroup struct {
	ID   string
	Name string
}

func (g dnfGroup) matches(spec string) bool {
	spec = strings.TrimPrefix(strings.TrimPrefix(spec, "@"), "^")
	return strings.EqualFold(spec, g.ID) || strings.EqualFold(spec, g.Name)
}

var dnf4GroupLine = regexp.MustCompile(`^\s+(.+?) \(([^()]+)\)\s*$`)

// parseDnf4GroupList parses `dnf group list --installed -v` output:
//
//	Installed Environment Groups:
//	   Server (server-product-environment)
//	Installed Groups:
//	   Console Internet Tools (console-internet)
func parseDnf4GroupList(stdout []byte) []dnfGroup {
	groups := []dnfGroup{}
	inInstalled := false
	for line := range strings.Lines(string(stdout)) {
		line = strings.TrimRight(line, "\n")
		if !strings.HasPrefix(line, " ") {
			inInstalled = strings.HasPrefix(line, "Installed ") && strings.HasSuffix(line, ":")
			continue
		}
		if !inInstalled {
			continue
		}
		if m := dnf4GroupLine.FindStringSubmatch(line); m != nil {
			groups = append(groups, dnfGroup{Name: m[1], ID: m[2]})
		}
	}
	return groups
}

// parseDnf5GroupList parses `dnf group list --installed` (or `dnf environment
// list --installed`) output:
//
//	ID                   Name                              Installed
//	c-development        C Development Tools and Libraries       yes
func parseDnf5GroupList(stdout []byte) []dnfGroup {
	groups := []dnfGroup{}
	for line := range strings.Lines(string(stdout)) {
		fields := strings.Fields(line)
		if len(fields) < 3 || fields[len(fields)-1] != "yes" {
			continue
		}
		groups = append(groups, dnfGroup{
			ID:   fields[0],
			Name: strings.Join(fields[1:len(fields)-1], " "),
		})
	}
	return groups
}

func (d *dnfRun) groupInstalled(groups []dnfGroup, spec dnfSpec) bool {
	for _, g := range groups {
		if g.matches(spec.Name) {
			return true
		}
	}
	return false
}

func (d *dnfRun) packages() error {
	if len(d.args.Names) == 0 || d.isUpgradeAll() {
		return nil
	}

	specs := make([]dnfSpec, 0, len(d.args.Names))
	for _, name := range d.args.Names {
		spec := parseDnfSpec(name)
		if spec.Kind == dnfSpecModule && d.dnf5 {
			return fmt.Errorf("module stream %q is not supported: dnf5 does not support modularity", name)
		}
		specs = append(specs, spec)
	}

	var groups []dnfGroup
	if slices.ContainsFunc(specs, func(s dnfSpec) bool { return s.Kind == dnfSpecGroup }) {
		var err error
		groups, err = d.installedGroups()
		if err != nil {
			return err
		}
	}

	files := map[string]rpmFile{}
	for _, spec := range specs {
		if spec.Kind != dnfSpecFile {
			d.result.PackagesTracked = append(d.result.PackagesTracked, spec.trackedName())
			continue
		}
		file, err := d.resolveFile(spec)
		if err != nil {
			return err
		}
		files[spec.Raw] = file
		d.result.PackagesTracked = append(d.result.PackagesTracked, file.Name)
	}

	switch d.args.State {
	case "absent":
		return d.remove(specs, groups, files)
	case "latest":
		return d.latest(specs, groups, files)
	default:
		return d.present(specs, groups, files)
	}
}

// fileNeedsInstall reports whether a local RPM needs to be installed.
func (d *dnfRun) fileNeedsInstall(file rpmFile) (bool, error) {
	installed, err := d.rpmInstalled(file.Name, false)
	if err != nil {
		return false, err
	}
	for _, evr := range installed[file.Name] {
		if evr == file.EVR {
			return false, nil
		}
		if !d.args.AllowDowngrade && compareEVR(evr, file.EVR) > 0 {
			return false, nil
		}
	}
	return true, nil
}

func (d *dnfRun) present(specs []dnfSpec, groups []dnfGroup, files map[string]rpmFile) error {
	targets := []string{}
	for _, spec := range specs {
		switch spec.Kind {
		case dnfSpecGroup:
			if !d.groupInstalled(groups, spec) {
				targets = append(targets, spec.Raw)
			}
		case dnfSpecModule:
			// dnf module install is idempotent on its own.
			targets = append(targets, spec.Raw)
		case dnfSpecFile:
			needs, err := d.fileNeedsInstall(files[spec.Raw])
			if err != nil {
				return err
			}
			if needs {
				targets = append(targets, files[spec.Raw].Path)
			}
		default:
			satisfied, err := d.packageSatisfied(spec)
			if err != nil {
				return err
			}
			if !satisfied {
				targets = append(targets, spec.installArg())
			}
		}
	}
	if len(targets) == 0 {
		return nil
	}
	return d.apply(dnfCommand{Verb: []string{"install"}, Transaction: true, Advisories: true, Targets: targets})
}

func (d *dnfRun) latest(specs []dnfSpec, groups []dnfGroup, files map[string]rpmFile) error {
	upgrades := []string{}
	installs := []string{}
	for _, spec := range specs {
		switch spec.Kind {
		case dnfSpecGroup:
			// `dnf group upgrade` is not idempotent, so installed groups are
			// left alone.
			if !d.groupInstalled(groups, spec) && !d.args.UpdateOnly {
				installs = append(installs, spec.Raw)
			}
		case dnfSpecModule:
			if !d.args.UpdateOnly {
				installs = append(installs, spec.Raw)
			}
		case dnfSpecFile:
			needs, err := d.fileNeedsInstall(files[spec.Raw])
			if err != nil {
				return err
			}
			if needs {
				installs = append(installs, files[spec.Raw].Path)
			}
		default:
			installed, err := d.installedFor(spec)
			if err != nil {
				return err
			}
			if len(installed) > 0 {
				for _, name := range sortedKeys(installed) {
					if !slices.Contains(upgrades, name) {
						upgrades = append(upgrades, name)
					}
				}
			} else if !d.args.UpdateOnly {
				installs = append(installs, spec.installArg())
			}
		}
	}
	if len(upgrades) > 0 {
		err := d.apply(dnfCommand{Verb: []string{"upgrade"}, Transaction: true, Advisories: true, Targets: upgrades})
		if err != nil {
			return err
		}
	}
	if len(installs) > 0 {
		return d.apply(dnfCommand{Verb: []string{"install"}, Transaction: true, Advisories: true, Targets: installs})
	}
	return nil
}

func (d *dnfRun) remove(specs []dnfSpec, groups []dnfGroup, files map[string]rpmFile) error {
	targets := []string{}
	modules := []string{}
	add := func(name string) {
		if !slices.Contains(targets, name) {
			targets = append(targets, name)
		}
	}
	for _, spec := range specs {
		switch spec.Kind {
		case dnfSpecGroup:
			if d.groupInstalled(groups, spec) {
				add(spec.Raw)
			}
		case dnfSpecModule:
			modules = append(modules, spec.Name)
		case dnfSpecFile:
			installed, err := d.rpmInstalled(files[spec.Raw].Name, false)
			if err != nil {
				return err
			}
			if len(installed) > 0 {
				add(files[spec.Raw].Name)
			}
		default:
			installed, err := d.installedFor(spec)
			if err != nil {
				return err
			}
			for _, name := range sortedKeys(installed) {
				add(name)
			}
		}
	}
	if len(modules) > 0 {
		err := d.apply(dnfCommand{Verb: []string{"module", "remove"}, Targets: modules})
		if err != nil {
			return err
		}
	}
	if len(targets) > 0 {
		return d.apply(dnfCommand{Verb: []string{"remove"}, Targets: targets})
	}
	return nil
}

// evrSatisfies reports whether the installed EVR satisfies `op want`.
func evrSatisfies(installed string, op string, want string) bool {
	cmp := compareEVR(installed, want)
	switch op {
	case "=":
		return cmp == 0
	case ">=":
		return cmp >= 0
	case "<=":
		return cmp <= 0
	case ">":
		return cmp > 0
	case "<":
		return cmp < 0
	}
	return false
}

func splitEVR(evr string) (epoch string, version string, release string) {
	if e, rest, ok := strings.Cut(evr, ":"); ok {
		epoch, evr = e, rest
	}
	version = evr
	if i := strings.LastIndex(evr, "-"); i >= 0 {
		version, release = evr[:i], evr[i+1:]
	}
	return epoch, version, release
}

// compareEVR compares an installed EVR against a wanted (possibly partial)
// EVR. Components missing from want (epoch, release) are not compared.
func compareEVR(installed string, want string) int {
	ie, iv, ir := splitEVR(installed)
	we, wv, wr := splitEVR(want)
	if we != "" {
		if ie == "" {
			ie = "0"
		}
		if c := rpmvercmp(ie, we); c != 0 {
			return c
		}
	}
	if c := rpmvercmp(iv, wv); c != 0 {
		return c
	}
	if wr != "" {
		return rpmvercmp(ir, wr)
	}
	return 0
}

func isASCIIAlnum(c byte) bool {
	return isASCIIDigit(c) || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func isASCIIDigit(c byte) bool {
	return c >= '0' && c <= '9'
}

// rpmvercmp is a port of rpm's rpmvercmp() version segment comparison.
func rpmvercmp(a string, b string) int {
	if a == b {
		return 0
	}
	i, j := 0, 0
	for i < len(a) || j < len(b) {
		for i < len(a) && !isASCIIAlnum(a[i]) && a[i] != '~' && a[i] != '^' {
			i++
		}
		for j < len(b) && !isASCIIAlnum(b[j]) && b[j] != '~' && b[j] != '^' {
			j++
		}

		if (i < len(a) && a[i] == '~') || (j < len(b) && b[j] == '~') {
			if i >= len(a) || a[i] != '~' {
				return 1
			}
			if j >= len(b) || b[j] != '~' {
				return -1
			}
			i++
			j++
			continue
		}

		if (i < len(a) && a[i] == '^') || (j < len(b) && b[j] == '^') {
			if i >= len(a) {
				return -1
			}
			if j >= len(b) {
				return 1
			}
			if a[i] != '^' {
				return 1
			}
			if b[j] != '^' {
				return -1
			}
			i++
			j++
			continue
		}

		if i >= len(a) || j >= len(b) {
			break
		}

		si, sj := i, j
		isnum := isASCIIDigit(a[i])
		if isnum {
			for i < len(a) && isASCIIDigit(a[i]) {
				i++
			}
			for j < len(b) && isASCIIDigit(b[j]) {
				j++
			}
		} else {
			for i < len(a) && isASCIIAlnum(a[i]) && !isASCIIDigit(a[i]) {
				i++
			}
			for j < len(b) && isASCIIAlnum(b[j]) && !isASCIIDigit(b[j]) {
				j++
			}
		}
		segA, segB := a[si:i], b[sj:j]

		if segB == "" {
			if isnum {
				return 1
			}
			return -1
		}

		if isnum {
			segA = strings.TrimLeft(segA, "0")
			segB = strings.TrimLeft(segB, "0")
			if len(segA) != len(segB) {
				if len(segA) > len(segB) {
					return 1
				}
				return -1
			}
		}
		if c := strings.Compare(segA, segB); c != 0 {
			return c
		}
	}
	if i >= len(a) && j >= len(b) {
		return 0
	}
	if i >= len(a) {
		return -1
	}
	return 1
}
