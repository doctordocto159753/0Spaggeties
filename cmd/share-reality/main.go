// share-reality generates Xray/V2Ray-compatible REALITY client configs
// for trusted friends from a server-side profile description.
//
// The CLI is intentionally narrow: it reads a YAML/JSON description of the
// public REALITY parameters plus a list of friend labels, and writes one
// directory per friend with the client config, VLESS URI, server patch,
// and a hash-only manifest.
//
// The CLI never reads or writes private REALITY keys. Operators rotate
// keys through their server tooling, not this binary.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"

	"gopkg.in/yaml.v3"

	"falafel/internal/share"
)

type input struct {
	Server struct {
		Server      string `yaml:"server" json:"server"`
		Port        int    `yaml:"port" json:"port"`
		SNI         string `yaml:"sni" json:"sni"`
		PublicKey   string `yaml:"public_key" json:"public_key"`
		ShortID     string `yaml:"short_id" json:"short_id"`
		Flow        string `yaml:"flow" json:"flow"`
		Fingerprint string `yaml:"fingerprint" json:"fingerprint"`
	} `yaml:"server" json:"server"`
	Friends []struct {
		Label string `yaml:"label" json:"label"`
		UUID  string `yaml:"uuid" json:"uuid"`
	} `yaml:"friends" json:"friends"`
}

func main() {
	var (
		inputPath      = flag.String("input", "", "path to YAML input file describing server + friends")
		outputDir      = flag.String("output", "shared-access", "directory where per-friend bundles are written")
		dryRun         = flag.Bool("dry-run", false, "stdout summary without writing files (labels, directory slug, hashes)")
		dryRunFull     = flag.Bool("dry-run-full-output", false, "with -dry-run only: dump full JSON/URIs (WARNING: sensitive for logs)")
		forceOverwrite = flag.Bool("force-overwrite", false, "overwrite existing per-friend output directories")
	)
	flag.Parse()

	if *inputPath == "" {
		fail("missing -input path")
	}
	data, err := os.ReadFile(*inputPath)
	if err != nil {
		fail("read input: %v", err)
	}
	var in input
	if err := yaml.Unmarshal(data, &in); err != nil {
		fail("parse input: %v", err)
	}

	profile := share.ServerProfile{
		Server:      in.Server.Server,
		Port:        in.Server.Port,
		SNI:         in.Server.SNI,
		PublicKey:   in.Server.PublicKey,
		ShortID:     in.Server.ShortID,
		Flow:        in.Server.Flow,
		Fingerprint: in.Server.Fingerprint,
	}
	friends := make([]share.Friend, 0, len(in.Friends))
	for _, f := range in.Friends {
		friends = append(friends, share.Friend{Label: f.Label, UUID: f.UUID})
	}
	bundles, err := share.Generate(profile, friends)
	if err != nil {
		fail("generate: %v", err)
	}

	if *dryRun {
		if *dryRunFull {
			fmt.Fprintln(os.Stderr, "WARNING: -dry-run-full-output echoes full client artefacts to stdout — avoid logging.")
			writeAll(os.Stdout, bundles)
			return
		}
		writeDryRunSummary(os.Stdout, bundles)
		return
	}

	if err := share.WriteFriendBundles(*outputDir, bundles, *forceOverwrite); err != nil {
		fail("write bundles: %v", err)
	}
}

func writeDryRunSummary(out io.Writer, bundles []share.Bundle) {
	for _, b := range bundles {
		fmt.Fprintf(out, "friend_label=%q\n", b.Label)
		fmt.Fprintf(out, "directory=%q\n", b.SafeDirectory)
		fmt.Fprintf(out, "uuid_hash=%s\n", b.Manifest.UUIDHash)
		fmt.Fprintf(out, "config_hash=%s\n", b.Manifest.ConfigHash)
		fmt.Fprintln(out, "---")
	}
}

func writeAll(out io.Writer, bundles []share.Bundle) {
	for _, b := range bundles {
		fmt.Fprintf(out, "== %s (%s) ==\n", b.Label, b.SafeDirectory)
		fmt.Fprintln(out, "client.json:")
		_, _ = out.Write(b.ClientJSON)
		fmt.Fprintln(out)
		fmt.Fprintln(out, "vless.uri:")
		fmt.Fprintln(out, b.VLESSURI)
		patchJSON, _ := json.MarshalIndent(b.ServerPatch, "", "  ")
		fmt.Fprintln(out, "server-patch.json:")
		_, _ = out.Write(patchJSON)
		fmt.Fprintln(out)
		manifestJSON, _ := json.MarshalIndent(b.Manifest, "", "  ")
		fmt.Fprintln(out, "manifest.json:")
		_, _ = out.Write(manifestJSON)
		fmt.Fprintln(out)
	}
}

func fail(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "0Spaggeties-share-reality: "+format+"\n", args...)
	os.Exit(1)
}
