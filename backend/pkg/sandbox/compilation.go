package sandbox

import (
	"fmt"
	"strings"
)

// CompilationResult contains either an executable owned by the caller or a rejected program.
// Errors from the compiler API are failures of the judging system.
type CompilationResult struct {
	Executable Executable
	Failure    *CompilationFailure
}

type CompilationReason string

const (
	CompileError         CompilationReason = "compile_error"
	CompileTimeLimit     CompilationReason = "time_limit"
	CompileMemoryLimit   CompilationReason = "memory_limit"
	CompileArtifactLimit CompilationReason = "artifact_size_limit"
)

type CompilationFailure struct {
	Reason    CompilationReason
	Output    string
	Truncated bool
}

// Error carries a rejection through the disk cache's error-only fill callback.
func (f *CompilationFailure) Error() string {
	message := "compilation failed"
	switch f.Reason {
	case CompileTimeLimit:
		message = "compilation time limit exceeded"
	case CompileMemoryLimit:
		message = "compilation memory limit exceeded"
	case CompileArtifactLimit:
		message = "compiled file exceeds size limit"
	}
	if f.Output != "" {
		message += "\n" + f.Output
	}
	return message
}

func (r result) compilation(artifact string, limit int) (CompilationResult, error) {
	var truncated, oversized bool
	for _, e := range r.FileError {
		switch {
		case e.Type == "CollectSizeExceeded" && (e.Name == "stderr" || e.Name == "stdout"):
			truncated = true
		case e.Type == "CopyOutSizeExceeded" && e.Name == artifact:
			oversized = true
		case e.Type == "CopyOutOpen" && e.Name == artifact && (r.Status == resultNonzeroExit || r.Status == resultTimeLimit || r.Status == resultMemoryLimit):
			// A failed compiler usually leaves nothing to copy out.
		default:
			return CompilationResult{}, fmt.Errorf("compiler status %q (exit %d), %s: %s", r.Status, r.ExitStatus, e.Name, e.Type)
		}
	}

	var reason CompilationReason
	switch {
	case r.Status == resultTimeLimit:
		reason = CompileTimeLimit
	case r.Status == resultMemoryLimit:
		reason = CompileMemoryLimit
	case r.Status == resultNonzeroExit && r.ExitStatus > 0:
		reason = CompileError
	case (r.Status == resultFileError || r.Status == resultOutputLimit) && oversized && r.ExitStatus == 0:
		reason = CompileArtifactLimit
	case r.Status == resultAccepted || (r.Status == resultOutputLimit && truncated):
		id := r.FileIDs[artifact]
		if r.ExitStatus != 0 || oversized || !validFileID(id) {
			return CompilationResult{}, fmt.Errorf("compiler did not produce a valid %s", artifact)
		}
		return CompilationResult{Executable: Executable{PrimaryFileID: id}}, nil
	default:
		return CompilationResult{}, fmt.Errorf("compiler status %q (exit %d): %s", r.Status, r.ExitStatus, r.Error)
	}

	// Collectors can return a byte past the limit. JSONB cannot store NUL.
	var output string
	for _, stream := range []string{"stderr", "stdout"} {
		part := strings.ReplaceAll(r.Files[stream], "\x00", "�")
		if part != "" && output != "" && !strings.HasSuffix(output, "\n") {
			output += "\n"
		}
		if n := min(limit, 2*limit-len(output)); len(part) > n {
			part = strings.ToValidUTF8(part[:n], "")
			truncated = true
		}
		output += part
	}
	return CompilationResult{Failure: &CompilationFailure{Reason: reason, Output: output, Truncated: truncated}}, nil
}
