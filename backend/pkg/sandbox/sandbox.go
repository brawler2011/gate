package sandbox

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

)

func safeUint64[T ~int | ~int64](v T) uint64 {
	if v < 0 {
		return 0
	}
	return uint64(v)
}

func safeInt64(v uint64) int64 {
	if v > math.MaxInt64 {
		return math.MaxInt64
	}
	return int64(v)
}

func safeDuration(v uint64) time.Duration {
	if v > uint64(math.MaxInt64) {
		return time.Duration(math.MaxInt64)
	}
	return time.Duration(v)
}

type Status string

const (
	dummyPipeCollectorSize = 1024
)

const (
	StatusOK     Status = "OK"
	StatusWA     Status = "WA"
	StatusPE     Status = "PE"
	StatusTLE    Status = "TLE"
	StatusMLE    Status = "MLE"
	StatusOLE    Status = "OLE"
	StatusRE     Status = "RE"
	StatusCE     Status = "CE"
	StatusFail   Status = "FAIL"
	StatusPoints Status = "POINTS"
)

type RunResult struct {
	Status     Status
	ExitStatus int
	Time       time.Duration
	// Excess is what a metered run's Time no longer includes.
	Excess time.Duration
	Memory     int64 // in bytes
	Stdout     []byte
	Stderr     []byte
}

type CheckerResult struct {
	Status     Status
	ExitStatus int
	Message    string
	Score      *float64
	// Next is set when a multi-pass test goes on to another pass.
	Next *NextPass
}

type InteractiveResult struct {
	Status           Status
	SolutionResult   RunResult
	InteractorResult RunResult
	OutputID         string // set only by InteractFiles
	Message          string
	Score            *float64
	// Next is set when a multi-pass test goes on to another pass.
	Next *NextPass
}

type Executable struct {
	PrimaryFileID string
	Dependencies  map[string]string // filename -> sandbox file ID
}

type Sandbox struct {
	client *Client
	config *Config
	meter  *Meter
}

// Meter wraps solution runs in the judge image's gate-meter, which counts what their CPU time is made of.
type Meter struct {
	// Events is gate-meter's event list.
	Events string
	// Excess turns a run's report into the CPU time its neighbours added; an error means the run cannot be judged.
	Excess func(report string) (time.Duration, error)
	// Lost hears of such errors, so that judging stops.
	Lost func(error)
}

const meterReport = "meter"

// WithMeter meters solution runs. They get twice their CPU and wall limits, since the corrected time decides TLE.
func (s *Sandbox) WithMeter(m *Meter) *Sandbox {
	c := *s
	c.meter = m
	return &c
}

// release frees every file the results hold, for a caller that returns none of them.
func (s *Sandbox) release(results []result) {
	for _, r := range results {
		for _, id := range r.FileIDs {
			s.client.release(id)
		}
	}
}

// metered wraps a solution command, whose files must be the three standard streams, so the report is fd 3.
func (s *Sandbox) metered(c *cmd) {
	if s.meter == nil {
		return
	}
	c.Args = append([]string{"/usr/bin/gate-meter", s.meter.Events, "--"}, c.Args...)
	c.Files = append(c.Files, collector(meterReport, 4096, false))
	c.limit = c.CPULimit
	c.CPULimit, c.ClockLimit = 2*c.CPULimit, 2*c.ClockLimit
	// The meter is a process of its own.
	c.ProcLimit++
}

// correct takes from a metered run's time what its neighbours added; a run then over its limit exceeded it.
func (s *Sandbox) correct(c cmd, r *result) error {
	if c.limit == 0 {
		return nil
	}
	report := r.Files[meterReport]
	delete(r.Files, meterReport)
	r.Report = report
	switch {
	// Killed by a limit, or the program killed the meter: there is nothing to correct.
	case r.Status == resultTimeLimit || r.Status == resultMemoryLimit || r.Status == resultOutputLimit:
		return nil
	case r.Status == resultSignalled && report == "":
		return nil
	}
	excess, err := s.meter.Excess(report)
	if err != nil {
		s.meter.Lost(err)
		return err
	}
	r.Excess = min(uint64(max(excess, 0)), r.Time) //nolint:gosec // non-negative
	r.Time -= r.Excess
	if r.Time > c.limit && (r.Status == resultAccepted || r.Status == resultNonzeroExit || r.Status == resultSignalled) {
		r.Status = resultTimeLimit
	}
	return nil
}

func NewSandbox(client *Client, config *Config) *Sandbox {
	return &Sandbox{
		client: client,
		config: config,
	}
}

// inline sends text in the JSON request; other bytes would be mangled there, so they go through the file store.
func (s *Sandbox) inline(ctx context.Context, data []byte, uploaded *[]string) (cmdFile, error) {
	if utf8.Valid(data) {
		return *memoryFile(string(data)), nil
	}
	id, err := s.client.upload(ctx, data)
	if err != nil {
		return cmdFile{}, err
	}
	*uploaded = append(*uploaded, id)
	return *cachedFile(id), nil
}

func (s *Sandbox) CompileWithLimits(ctx context.Context, sourceCode []byte, langKey string, dependencies map[string][]byte, limits FileRunLimits) (Executable, error) {
	return s.compile(ctx, sourceCode, langKey, dependencies, nil, limits)
}

// CompileWithGraders builds the source with the graders as its language's configuration says; other languages cannot.
func (s *Sandbox) CompileWithGraders(ctx context.Context, sourceCode []byte, langKey string, graders Graders, limits FileRunLimits) (Executable, error) {
	return s.compile(ctx, sourceCode, langKey, nil, &graders, limits)
}

func (s *Sandbox) compile(ctx context.Context, sourceCode []byte, langKey string, dependencies map[string][]byte, graders *Graders, limits FileRunLimits) (Executable, error) {
	if limits.CPU <= 0 || limits.Wall <= 0 || limits.Memory == 0 || limits.Processes == 0 || limits.Output <= 0 || limits.Diagnostic <= 0 || limits.Diagnostic > 64*1024 {
		return Executable{}, fmt.Errorf("invalid compilation limits")
	}

	lang, err := s.config.Lookup(langKey)
	if err != nil {
		return Executable{}, err
	}
	outputName := cmp.Or(lang.CompileFile, "solution")
	codeFile, compileCmd := lang.CodeFile, lang.Compile
	if strings.Contains(codeFile+compileCmd, classArg) {
		r := strings.NewReplacer(classArg, javaClass(sourceCode))
		codeFile, compileCmd = r.Replace(codeFile), r.Replace(compileCmd)
	}
	var linked []string
	if graders != nil {
		names := slices.Collect(maps.Keys(graders.Files))
		g, ok := lang.graded(names, graders.Solution)
		if !ok || !lang.Graded(names, graders.Solution) {
			return Executable{}, fmt.Errorf("%w: %s", ErrGradersUnsupported, langKey)
		}
		for _, name := range slices.Sorted(maps.Keys(graders.Files)) {
			if lang.compiles(name) {
				linked = append(linked, name)
			}
		}
		dependencies = maps.Clone(dependencies)
		if dependencies == nil {
			dependencies = map[string][]byte{}
		}
		maps.Copy(dependencies, graders.Files)
		codeFile, compileCmd = g.codeFile, g.compile
		if g.entry != "" && lang.Type == "interpreter" {
			// The entry grader runs under the solution's usual name, so running needs no grader settings.
			delete(dependencies, g.entry)
			dependencies[g.codeFile] = sourceCode
			codeFile, sourceCode = lang.CodeFile, graders.Files[g.entry]
		}
	}

	var uploaded []string
	defer func() { s.client.release(uploaded...) }()
	copyIn := make(map[string]cmdFile)
	if copyIn[codeFile], err = s.inline(ctx, sourceCode, &uploaded); err != nil {
		return Executable{}, err
	}
	for depName, depContent := range dependencies {
		if copyIn[depName], err = s.inline(ctx, depContent, &uploaded); err != nil {
			return Executable{}, err
		}
	}

	if lang.Type == "interpreter" || compileCmd == "" {
		copyOutCached := []string{codeFile}
		for depName := range dependencies {
			copyOutCached = append(copyOutCached, depName)
		}
		results, err := s.client.run(ctx, request{Cmd: []cmd{{
			Args:          []string{"/bin/true"},
			Files:         []*cmdFile{memoryFile(""), collector("stdout", dummyPipeCollectorSize, false), collector("stderr", dummyPipeCollectorSize, false)},
			CopyIn:        copyIn,
			CopyOutCached: copyOutCached,
			ClockLimit:    uint64(limits.Wall),
			CopyOutMax:    uint64(limits.Output),
			CPULimit:      uint64(limits.CPU),
			MemoryLimit:   limits.Memory.Uint64(),
			ProcLimit:     limits.Processes,
			Env:           []string{"PATH=/usr/bin:/bin", "GOCACHE=/var/cache/go", "CGO_ENABLED=0", "HOME=/tmp"},
		}}})
		if err != nil {
			return Executable{}, fmt.Errorf("failed to cache script: %w", err)
		}
		res := results[0]
		if res.Status != resultAccepted {
			return Executable{}, fmt.Errorf("caching dummy execution failed: status=%v, exitStatus=%v, stderr=%s",
				res.Status, res.ExitStatus, res.Files["stderr"])
		}

		fileID, ok := res.FileIDs[codeFile]
		if !ok {
			return Executable{}, fmt.Errorf("fileID not found for cached script %s", codeFile)
		}

		cachedDeps := make(map[string]string)
		for depName := range dependencies {
			depFileID, ok := res.FileIDs[depName]
			if !ok {
				return Executable{}, fmt.Errorf("fileID not found for dependency %s", depName)
			}
			cachedDeps[depName] = depFileID
		}

		return Executable{
			PrimaryFileID: fileID,
			Dependencies:  cachedDeps,
		}, nil
	}

	args := []string{}
	for arg := range strings.FieldsSeq(strings.ReplaceAll(compileCmd, "${name}", outputName)) {
		if arg == gradersArg {
			args = append(args, linked...)
		} else {
			args = append(args, arg)
		}
	}
	results, err := s.client.run(ctx, request{Cmd: []cmd{{
		Args:          args,
		Files:         []*cmdFile{memoryFile(""), collector("stdout", int64(limits.Diagnostic), false), collector("stderr", int64(limits.Diagnostic), false)},
		CopyIn:        copyIn,
		CopyOutCached: []string{outputName},
		ClockLimit:    uint64(limits.Wall),
		CopyOutMax:    uint64(limits.Output),
		CPULimit:      uint64(limits.CPU),
		MemoryLimit:   limits.Memory.Uint64(),
		ProcLimit:     limits.Processes,
		// javac rejects non-ASCII file names, such as a Java class named in Cyrillic, under the C locale.
		Env: []string{"PATH=/usr/bin:/bin", "GOCACHE=/var/cache/go", "CGO_ENABLED=0", "HOME=/tmp", "LANG=C.UTF-8"},
	}}})
	if err != nil {
		return Executable{}, fmt.Errorf("compilation failed to dispatch: %w", err)
	}

	res := results[0]
	if res.Status != resultAccepted {
		return Executable{}, fmt.Errorf("compilation failed:\nstatus: %v\nexit code: %d\nstdout: %s\nstderr: %s",
			res.Status, res.ExitStatus, res.Files["stdout"], res.Files["stderr"])
	}

	fileID, ok := res.FileIDs[outputName]
	if !ok {
		return Executable{}, fmt.Errorf("fileID not found in compilation results for %s", outputName)
	}
	return Executable{
		PrimaryFileID: fileID,
		Dependencies:  nil,
	}, nil
}

func statusToString(status string) Status {
	switch status {
	case resultAccepted:
		return StatusOK
	case resultMemoryLimit:
		return StatusMLE
	case resultTimeLimit:
		return StatusTLE
	case resultOutputLimit:
		return StatusOLE
	case resultNonzeroExit, resultSignalled:
		return StatusRE
	default:
		return StatusFail
	}
}
