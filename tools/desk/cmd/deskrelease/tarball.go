package main

import (
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/medici-finance/assay/tools/desk/internal/cli"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

const tarballManifest = "MANIFEST.sha256"

var manifestFn = runManifest

func manifestCommand(out, errw io.Writer) *cobra.Command {
	usage := func(*cobra.Command, []string) error {
		fmt.Fprintln(errw, "usage: desk_manifest write|check <dir>")
		return exitErr(cli.ExitUsage)
	}
	group := &cobra.Command{
		Use: "manifest", Short: "write or check a desk-tools tarball's MANIFEST.sha256",
		Version: versionLine(),
		RunE:    usage,
	}
	for _, verb := range []string{"write", "check"} {
		group.AddCommand(&cobra.Command{
			Use: verb + " <dir>", Short: verb + " MANIFEST.sha256 for every regular file under <dir>",
			Version: versionLine(),
			RunE: func(cmd *cobra.Command, args []string) error {
				if len(args) != 1 {
					return usage(cmd, args)
				}
				return codeErr(manifestFn(cmd.Name(), args[0], out, errw))
			},
		})
	}
	// The Python module starts at this group, so expose help here as well.
	group.AddCommand(&cobra.Command{Use: "help [verb]", Hidden: true, Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			target, rest, err := group.Find(args)
			if err != nil || len(rest) != 0 {
				fmt.Fprintln(errw, "usage: desk_manifest help [write|check]")
				return exitErr(cli.ExitUsage)
			}
			return target.Help()
		}})
	return group
}

func runManifest(verb, dir string, out, errw io.Writer) int {
	fail := func(err error) int {
		fmt.Fprintf(errw, "desk_manifest: could not %s: %v\n", verb, err)
		return cli.ExitUsage
	}
	// Let the OS resolve the operand. Cleaning "link/.." before
	// opening it can silently select a different staging tree.
	operand := dir
	if dir == "" {
		dir = "."
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		if verb == "check" {
			if err == nil {
				err = errors.New("not a directory")
			}
			return fail(manifestReadError(dir, err))
		}
		return fail(fmt.Errorf("%s: not a directory", displayPath(dir)))
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		if verb == "check" {
			return fail(manifestReadError(dir, err))
		}
		return fail(err)
	}
	defer root.Close()
	if verb == "check" {
		// Report a missing manifest before inspecting other entries.
		if _, err := root.Lstat(tarballManifest); err != nil {
			return fail(manifestReadError(dir, err))
		}
	}
	files, err := tarballFiles(root)
	if err != nil {
		return fail(err)
	}
	if verb == "write" {
		if err := writeTarballManifest(root, files); err != nil {
			return fail(err)
		}
		fmt.Fprintf(out, "desk_manifest: wrote %s (%d files)\n", displayPath(dir, tarballManifest), len(files))
		return 0
	}
	problems, err := checkTarballManifest(root, files)
	if err != nil {
		return fail(err)
	}
	if len(problems) != 0 {
		for _, problem := range problems {
			fmt.Fprintln(errw, "desk_manifest: "+problem)
		}
		return 1
	}
	fmt.Fprintf(out, "desk_manifest: %s: every file matches %s\n", operand, tarballManifest)
	return 0
}

// Inspect the manifest itself before opening it too. In particular a FIFO
// must be refused without waiting for a writer.
func tarballFiles(root *os.Root) ([]string, error) {
	var files []string
	err := fs.WalkDir(root.FS(), ".", func(rel string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		switch {
		case entry.Type()&fs.ModeSymlink != 0:
			return fmt.Errorf("%s: symlink; the manifest covers regular files only", rel)
		case !entry.Type().IsRegular():
			return fmt.Errorf("%s: not a regular file", rel)
		case strings.ContainsAny(rel, "\n\\"):
			return fmt.Errorf("%s: a path the manifest format cannot carry", manifestRepr(rel))
		case rel != tarballManifest:
			files = append(files, rel)
		}
		return nil
	})
	slices.Sort(files)
	return files, err
}

// Match pathlib's display of paths without resolving ".." across a symlink.
func displayPath(dir string, suffix ...string) string {
	volume := filepath.VolumeName(dir)
	path := filepath.ToSlash(dir[len(volume):])
	prefix := ""
	if strings.HasPrefix(path, "/") {
		prefix = "/"
		if strings.HasPrefix(path, "//") && !strings.HasPrefix(path, "///") {
			prefix = "//"
		}
	}
	var parts []string
	for part := range strings.SplitSeq(path, "/") {
		if part != "" && part != "." {
			parts = append(parts, part)
		}
	}
	parts = append(parts, suffix...)
	if volume == "" && prefix == "" && len(parts) == 0 {
		return "."
	}
	return volume + filepath.FromSlash(prefix+strings.Join(parts, "/"))
}

func manifestReadError(dir string, err error) error {
	var pathErr *os.PathError
	if errors.As(err, &pathErr) {
		err = pathErr.Err
	}
	msg := err.Error()
	return fmt.Errorf("%s: %s%s", displayPath(dir, tarballManifest), strings.ToUpper(msg[:1]), msg[1:])
}

// Python's repr prefers single quotes unless double quotes avoid an escape.
func manifestRepr(rel string) string {
	quoted := strconv.Quote(rel)
	if strings.Contains(rel, "'") && !strings.Contains(rel, `"`) {
		return quoted
	}
	body := strings.ReplaceAll(quoted[1:len(quoted)-1], `\"`, `"`)
	return "'" + strings.ReplaceAll(body, "'", `\'`) + "'"
}

func tarballDigest(root *os.Root, rel string) (string, error) {
	f, err := root.Open(rel)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func writeTarballManifest(root *os.Root, files []string) error {
	if len(files) == 0 {
		return fmt.Errorf("%s: no files to describe", displayPath(root.Name()))
	}
	var text strings.Builder
	for _, rel := range files {
		digest, err := tarballDigest(root, rel)
		if err != nil {
			return err
		}
		fmt.Fprintf(&text, "%s  %s\n", digest, rel)
	}
	// Use ordinary file creation permissions so the caller's umask applies.
	name := tarballManifest + "." + rand.Text()
	tmp, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
	if err != nil {
		return err
	}
	defer root.Remove(name)
	_, err = tmp.WriteString(text.String())
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return root.Rename(name, tarballManifest)
}

func checkTarballManifest(root *os.Root, files []string) ([]string, error) {
	raw, err := root.ReadFile(tarballManifest)
	if err != nil {
		return nil, manifestReadError(root.Name(), err)
	}
	var problems, names []string
	listed := make(map[string]string)
	number := 0
	// Match the Python reader's universal newlines, preserving blank records.
	text := strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(string(raw))
	for line := range strings.Lines(text) {
		number++
		digest, rel, _ := strings.Cut(strings.TrimSuffix(line, "\n"), "  ")
		if !deskkit.ValidSHA256Hex(digest) || rel == "" {
			problems = append(problems, fmt.Sprintf("line %d: not \"<sha256>  <path>\"", number))
			continue
		}
		if _, ok := listed[rel]; ok {
			problems = append(problems, rel+": listed twice")
		} else {
			names = append(names, rel)
		}
		listed[rel] = digest
	}
	// Only hash names found by the walk. A manifest line alone never
	// authorizes opening a path outside the staged files.
	slices.Sort(names)
	for _, rel := range names {
		if _, present := slices.BinarySearch(files, rel); !present {
			problems = append(problems, rel+": listed but not present")
			continue
		}
		digest, err := tarballDigest(root, rel)
		if err != nil {
			return nil, err
		}
		if digest != listed[rel] {
			problems = append(problems, rel+": sha256 does not match the manifest")
		}
	}
	for _, rel := range files {
		if _, ok := listed[rel]; !ok {
			problems = append(problems, rel+": present but not listed")
		}
	}
	return problems, nil
}
