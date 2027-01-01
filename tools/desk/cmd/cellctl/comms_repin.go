package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/cellreader"
)

const (
	// readerPinPrefix precedes the Codex version in a native reader's version pin.
	readerPinPrefix = "cellctl-contained-reader-v1+"
	repinHint       = "review the installed Codex, then run `cellctl comms <cell> init --repin-reader`"
)

// codexProbe is the Codex on PATH as a reader pins it.
type codexProbe struct{ binary, sha256, version string }

func probeCodex() (codexProbe, error) {
	binary, err := exec.LookPath("codex")
	if err != nil {
		return codexProbe{}, fmt.Errorf("native reader requires codex on PATH: %w", err)
	}
	binary, err = filepath.EvalSymlinks(binary)
	if err != nil {
		return codexProbe{}, err
	}
	b, err := os.ReadFile(binary)
	if err != nil {
		return codexProbe{}, err
	}
	sum := sha256.Sum256(b)
	version, err := exec.Command(binary, "--version").Output()
	if err != nil {
		return codexProbe{}, err
	}
	return codexProbe{binary, hex.EncodeToString(sum[:]), strings.TrimSpace(string(version))}, nil
}

// nativeReader is a stored decider whose command is cellctl's own contained reader. codex and
// sha are the indexes in cmd of the two values a re-pin replaces.
type nativeReader struct {
	fields     map[string]json.RawMessage
	cmd        []string
	pin        string
	codex, sha int
}

// parseNativeReader returns nil for an external reader, whose executable cellctl did not pin.
func parseNativeReader(decider json.RawMessage) (*nativeReader, error) {
	var r nativeReader
	if err := json.Unmarshal(decider, &r.fields); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(r.fields["cmd"], &r.cmd); err != nil {
		return nil, err
	}
	if len(r.cmd) < 2 || r.cmd[1] != "comms-reader" {
		return nil, nil
	}
	if err := json.Unmarshal(r.fields["pin"], &r.pin); err != nil {
		return nil, err
	}
	// comms-reader reads its options as pairs, and the last of a repeated one wins.
	for i := 2; i+1 < len(r.cmd); i += 2 {
		switch r.cmd[i] {
		case "--codex":
			r.codex = i + 1
		case "--sha256":
			r.sha = i + 1
		}
	}
	if r.codex == 0 || r.sha == 0 {
		return nil, fmt.Errorf("the stored reader command names no Codex executable or hash")
	}
	return &r, nil
}

// checkReaderPin makes the reader's own start-up check on a stored native reader.
func checkReaderPin(decider json.RawMessage) error {
	r, err := parseNativeReader(decider)
	if err != nil || r == nil {
		return err
	}
	if err := cellreader.CheckPin(r.cmd[r.codex], r.cmd[r.sha]); err != nil {
		return fmt.Errorf("%w; %s", err, repinHint)
	}
	return nil
}

// repinReader points an existing native reader at the Codex now on PATH. It is reached only
// through --repin-reader, and replaces three values in the manifest: the executable, its hash
// and the version pin.
func (c *Cell) repinReader(path string, cfg *deskCommsConfig) error {
	r, err := parseNativeReader(cfg.Decider)
	if err != nil {
		return err
	}
	if r == nil {
		return fmt.Errorf("this cell uses an external reader; --repin-reader applies only to the native Codex reader")
	}
	codex, err := probeCodex()
	if err != nil {
		return err
	}
	fmt.Printf("[comms] reader Codex pinned now: %q sha256=%s\n", strings.TrimPrefix(r.pin, readerPinPrefix), r.cmd[r.sha])
	fmt.Printf("[comms] reader Codex on PATH:    %q sha256=%s\n", codex.version, codex.sha256)
	pin := readerPinPrefix + codex.version
	if r.cmd[r.codex] == codex.binary && r.cmd[r.sha] == codex.sha256 && r.pin == pin {
		fmt.Println("[comms] the reader already pins this Codex; nothing changed")
		return nil
	}
	if c.Env.Get("DRY_RUN") == "1" {
		fmt.Println("[dry-run] comms init: would re-pin the reader; nothing changed")
		return nil
	}
	r.cmd[r.codex], r.cmd[r.sha] = codex.binary, codex.sha256
	if r.fields["cmd"], err = json.Marshal(r.cmd); err != nil {
		return err
	}
	if r.fields["pin"], err = json.Marshal(pin); err != nil {
		return err
	}
	next := *cfg
	if next.Decider, err = json.Marshal(r.fields); err != nil {
		return err
	}
	b, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return err
	}
	if err := writeFileAtomic(path, append(b, '\n'), 0600); err != nil {
		return err
	}
	fmt.Println("[comms] reader re-pinned; key, trust store, role bindings and queue unchanged; restart a running comms service to use it")
	return nil
}
