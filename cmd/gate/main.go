package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strings"

	"github.com/brawler2011/gate/backend/pkg/formats/spec"
	gfmtdocs "github.com/brawler2011/gate/docs/gfmt"

	"github.com/spf13/cobra"
)

var (
	version = "dev"
	commit  = ""
	date    = ""
)

func versionInfo() string {
	var meta []string
	if commit != "" {
		meta = append(meta, "commit "+commit)
	}
	if date != "" {
		meta = append(meta, "built "+date)
	}
	if len(meta) == 0 {
		return version
	}
	return fmt.Sprintf("%s (%s)", version, strings.Join(meta, ", "))
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	err := command().ExecuteContext(ctx)
	stop()
	if err != nil {
		if !errors.Is(err, errReported) {
			fmt.Fprintln(os.Stderr, "gate:", explain(err))
		}
		os.Exit(1)
	}
}

var errReported = errors.New("validation failed")

type options struct {
	url, token, problemID            string
	force, skipValidate, json, watch bool
	format, lang, output             string
}

func command() *cobra.Command {
	var o options
	root := &cobra.Command{Use: "gate", Short: "Develop Gate problems in local gfmt directories", Version: versionInfo(), SilenceUsage: true, SilenceErrors: true}
	root.CompletionOptions.DisableDefaultCmd = true
	root.PersistentFlags().StringVar(&o.url, "url", "", "Gate instance URL (e.g. https://gate.example.com)")
	root.PersistentFlags().StringVar(&o.token, "token", "", "Gate API key (overrides the saved key)")
	auth := &cobra.Command{Use: "auth", Short: "Manage credentials by instance URL"}
	problem := &cobra.Command{Use: "problem", Short: "Edit a problem draft locally and build it on Gate"}
	versionCmd := &cobra.Command{
		Use:   "version",
		Short: "Print version information",
		Args:  cobra.NoArgs,
		Run: func(cmd *cobra.Command, _ []string) {
			fmt.Fprintf(cmd.OutOrStdout(), "gate version %s\n", versionInfo())
		},
	}
	root.AddCommand(auth, problem, versionCmd)
	for _, item := range []struct{ name, desc string }{
		{"login", "Verify and save an API key for this instance"},
		{"status", "Verify the active identity and show the config path"},
		{"logout", "Forget this instance's API key"},
	} {
		auth.AddCommand(&cobra.Command{Use: item.name, Short: item.desc, Args: cobra.NoArgs, RunE: o.auth})
	}
	initCmd := &cobra.Command{Use: "init [dir]", Short: "Create a starter gfmt problem", Args: cobra.MaximumNArgs(1), RunE: o.initProblem}
	initCmd.Flags().BoolVar(&o.force, "force", false, "Overwrite starter files in a non-empty directory")
	validate := &cobra.Command{Use: "validate [dir]", Short: "Check the local gfmt package without a server", Args: cobra.MaximumNArgs(1), RunE: o.validate}
	validate.Flags().BoolVar(&o.json, "json", false, "Write a JSON validation result")
	pull := &cobra.Command{Use: "pull [problem-id] [dir]", Short: "Download a draft, replacing local problem files in a linked directory", Args: cobra.MaximumNArgs(2), RunE: o.pull}
	pull.Flags().BoolVar(&o.force, "force", false, "Replace problem files even in an unlinked directory")
	push := &cobra.Command{Use: "push [dir]", Short: "Validate and replace the remote draft with local files", Args: cobra.MaximumNArgs(1), RunE: o.push}
	push.Flags().BoolVar(&o.skipValidate, "skip-validate", false, "Skip local validation")
	push.Flags().BoolVar(&o.force, "force", false, "Replace the latest remote revision even if the local revision is stale")
	build := &cobra.Command{Use: "build [dir]", Short: "Build the linked draft on Gate (push local edits first)", Args: cobra.MaximumNArgs(1), RunE: o.build}
	build.Flags().BoolVar(&o.watch, "watch", true, "Wait for the build and report progress")
	preview := &cobra.Command{Use: "preview [dir]", Short: "Render local statement sections with remote samples and assets", Args: cobra.MaximumNArgs(1), RunE: o.preview}
	preview.Flags().StringVar(&o.format, "format", "html", "Output format (html or pdf)")
	preview.Flags().StringVar(&o.lang, "lang", "", "Statement language (defaults to the first available)")
	preview.Flags().StringVarP(&o.output, "output", "o", "", "Destination file (required for PDF, HTML defaults to stdout)")
	for _, cmd := range []*cobra.Command{push, build, preview} {
		cmd.Flags().StringVar(&o.problemID, "problem-id", "", "Remote problem UUID (defaults to .gate.yaml)")
	}
	tags := &cobra.Command{Use: "tags", Short: "List canonical algorithm tags as JSON", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		return json.NewEncoder(cmd.OutOrStdout()).Encode(spec.Tags)
	}}
	guide := &cobra.Command{Use: "guide", Short: "Print the problem authoring guide", Args: cobra.NoArgs, Run: func(cmd *cobra.Command, _ []string) {
		fmt.Fprint(cmd.OutOrStdout(), gfmtdocs.Authoring)
	}}
	problem.AddCommand(initCmd, validate, pull, push, build, preview, tags, guide)
	return root
}

func directory(args []string) string {
	if len(args) > 0 {
		return args[0]
	}
	return "."
}
