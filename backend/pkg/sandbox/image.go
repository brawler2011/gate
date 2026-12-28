package sandbox

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/brawler2011/gate/backend/pkg/logging"
	"golang.org/x/sync/errgroup"
)

//go:embed probe/probe.c
var probeSource string

// manifestDir is where the judge image mounts its manifest inside the sandbox (judge/mount.yaml).
const manifestDir = "/etc/judge"

const manifestFileLimit = 1 << 20

var digestPattern = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

type Identity struct {
	Digest       string `json:"digest"`
	Architecture string `json:"architecture"`
	ABI          string `json:"abi"`
}

type Image struct {
	Identity Identity
	Config   *Config
}

// Compiler includes language configuration because compiler flags can change without a new image digest.
func (i Image) Compiler() string {
	langs, _ := json.Marshal(i.Config.Langs) // string fields only; map keys are sorted
	sum := sha256.Sum256(append([]byte(i.Identity.Digest+"\n"), langs...))
	return hex.EncodeToString(sum[:])
}

// ReadImage retries unreachable go-judge until ctx ends; invalid or missing manifests fail immediately.
func ReadImage(ctx context.Context, client *Client) (Image, error) {
	for {
		image, err := readImage(ctx, client)
		if err == nil {
			return image, nil
		}
		if !unavailable(err) {
			return Image{}, fmt.Errorf("read judge image manifest: %w", err)
		}
		logging.Component("sandbox").Warn("go-judge is not reachable yet; retrying", "error", err)
		select {
		case <-ctx.Done():
			return Image{}, fmt.Errorf("read judge image manifest: go-judge unreachable: %w", err)
		case <-time.After(time.Second):
		}
	}
}

func readImage(ctx context.Context, client *Client) (Image, error) {
	return parseImage(func(name string) ([]byte, error) { return client.ReadFile(ctx, manifestDir+"/"+name) })
}

func parseImage(read func(name string) ([]byte, error)) (Image, error) {
	data, err := read("identity.json")
	if err != nil {
		return Image{}, err
	}
	var identity Identity
	if err := json.Unmarshal(data, &identity); err != nil {
		return Image{}, fmt.Errorf("decode identity.json: %w", err)
	}
	if !digestPattern.MatchString(identity.Digest) || identity.Architecture == "" || identity.ABI == "" {
		return Image{}, fmt.Errorf("invalid identity.json: %s", data)
	}
	variant, err := read("variant")
	if err != nil {
		return Image{}, err
	}
	data, err = read("langs.toml")
	if err != nil {
		return Image{}, err
	}
	cfg, err := ParseConfig(data, strings.TrimSpace(string(variant)))
	if err != nil {
		return Image{}, err
	}
	return Image{Identity: identity, Config: cfg}, nil
}

// Probe is a program go-judge ran: when it started and which CPUs it could use.
type Probe struct {
	Start time.Time
	CPUs  string
}

// Probes sends n programs at once; each runs for half a second, so the ones go-judge runs together overlap.
func (c *Client) Probes(ctx context.Context, n int) ([]Probe, error) {
	probeID, err := c.compileProbe(ctx)
	if err != nil {
		return nil, err
	}
	defer c.release(probeID)

	probes := make([]Probe, n)
	g, ctx := errgroup.WithContext(ctx)
	for i := range probes {
		g.Go(func() error {
			results, err := c.run(ctx, request{Cmd: []cmd{{
				Args:        []string{"./probe"},
				Files:       []*cmdFile{memoryFile(""), collector("stdout", 4096, false), collector("stderr", 4096, false)},
				CopyIn:      map[string]cmdFile{"probe": *cachedFile(probeID)},
				CPULimit:    safeUint64(time.Second.Nanoseconds()),
				ClockLimit:  safeUint64(5 * time.Second.Nanoseconds()),
				MemoryLimit: 64 << 20,
				ProcLimit:   1,
			}}})
			if err != nil {
				return err
			}
			res := results[0]
			if res.Status != resultAccepted {
				return fmt.Errorf("run probe: status=%v exit=%d stderr=%s", res.Status, res.ExitStatus, res.Files["stderr"])
			}
			var out struct {
				StartNS int64  `json:"start_ns"`
				CPUs    string `json:"cpus"`
			}
			if err := json.Unmarshal([]byte(res.Files["stdout"]), &out); err != nil {
				return fmt.Errorf("decode probe output %q: %w", res.Files["stdout"], err)
			}
			if out.CPUs == "" {
				return errors.New("probe reported empty CPU affinity")
			}
			probes[i] = Probe{Start: time.Unix(0, out.StartNS), CPUs: out.CPUs}
			return nil
		})
	}
	return probes, g.Wait() //nolint:wrapcheck // run errors describe themselves
}

func (c *Client) compileProbe(ctx context.Context) (string, error) {
	results, err := c.run(ctx, request{Cmd: []cmd{{
		Args:          []string{"/usr/bin/gcc", "-O2", "-o", "probe", "probe.c"},
		Files:         []*cmdFile{memoryFile(""), collector("stdout", 4096, false), collector("stderr", 4096, false)},
		CopyIn:        map[string]cmdFile{"probe.c": *memoryFile(probeSource)},
		CopyOutCached: []string{"probe"},
		CopyOutMax:    16 << 20,
		CPULimit:      safeUint64(10 * time.Second.Nanoseconds()),
		ClockLimit:    safeUint64(15 * time.Second.Nanoseconds()),
		MemoryLimit:   512 << 20,
		ProcLimit:     32,
		Env:           []string{"PATH=/usr/bin:/bin"},
	}}})
	if err != nil {
		return "", err
	}
	res := results[0]
	id := res.FileIDs["probe"]
	if res.Status != resultAccepted || id == "" {
		c.release(id)
		return "", fmt.Errorf("compile probe: status=%v exit=%d stderr=%s", res.Status, res.ExitStatus, res.Files["stderr"])
	}
	return id, nil
}

// ReadFile reads a file as programs in the sandbox see it.
func (c *Client) ReadFile(ctx context.Context, path string) ([]byte, error) {
	results, err := c.run(ctx, request{Cmd: []cmd{{
		Args:        []string{"/bin/cat", path},
		Files:       []*cmdFile{memoryFile(""), collector("stdout", manifestFileLimit, false), collector("stderr", 4096, false)},
		CPULimit:    safeUint64(time.Second.Nanoseconds()),
		MemoryLimit: 64 << 20,
		ProcLimit:   1,
	}}})
	if err != nil {
		return nil, err
	}
	res := results[0]
	if res.Status != resultAccepted {
		return nil, fmt.Errorf("read %s: status=%v exit=%d stderr=%s", path, res.Status, res.ExitStatus, res.Files["stderr"])
	}
	return []byte(res.Files["stdout"]), nil
}
