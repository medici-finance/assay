// Command assay-record saves real runs of the desk commands, with secrets removed, for the rebuild's comparer.
//
// It stands in front of the real commands on PATH. Each call runs the real, unchanged command with the caller's own
// arguments, input, output and exit code. While recording is on, a copy of what the command could observe is cleaned and
// saved on this machine. Nothing is ever sent anywhere. Whatever goes wrong in the recorder, the command still runs.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Config is written by install, and read by every shim call.
type Config struct {
	owners *[]string // of the listed repositories, and of those the settings name
	Store  string    `json:"store"`
	Real   string    `json:"real"`  // directory of the real commands
	Shim   string    `json:"shim"`  // directory of links to this program
	Repos  []string  `json:"repos"` // public repositories whose runs may be saved, as owner/name
	Hosts  []string  `json:"hosts"` // forge hosts whose traffic may be read
	Until  time.Time `json:"until"` // recording stops by itself
	Max    int       `json:"max"`   // most saved runs per command
}

// Commands that are never recorded: they handle keys or clusters, replace the binaries, or start sessions that outlive them.
var never = []string{"cellctl", "deskapps", "deskboot", "deskdispatch", "deskinstall", "deskkube", "deskrun", "desksupervise", "desktoken", "muhar", "upgrade-assay",
	"kubectl", "flux", "helm", "talosctl", "k9s"}

const usage = `assay-record: save real runs of the desk commands, with secrets removed.

  assay-record install --real DIR --shim DIR --repo OWNER/NAME [--repo ...] [--host HOST] [--days 5] [--max 200]
  assay-record on | off | status
  assay-record list               one line per saved run
  assay-record show ID            everything that was saved for one run
  assay-record drop ID...         delete saved runs
  assay-record pack DIR           write two archives: runs for the builders, and runs to keep sealed
  assay-record uninstall          remove the links (saved runs stay)

Then put the shim directory first on PATH in the desk's shell. Without "on", every call goes straight to the real command.
`

var storeDir string // set from the settings beside the links

func store() string {
	if storeDir != "" {
		return storeDir
	}
	if d := os.Getenv("ASSAY_RECORD_DIR"); d != "" {
		return d
	}
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".local/state/assay-record")
}

func main() {
	name := filepath.Base(os.Args[0])
	if !strings.HasPrefix(name, "assay-record") {
		shim()
	}
	if f := strings.Fields(os.Getenv(role)); len(f) == 2 && f[0] == "launch" {
		relaunch(f[1])
	} else if len(f) == 3 && f[0] == "serve" {
		pid, _ := strconv.Atoi(f[1])
		serve(pid, f[2])
		return
	}
	if err := verb(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "assay-record:", err)
		os.Exit(1)
	}
}

func readConfig() (Config, error) {
	var c Config
	b, err := os.ReadFile(filepath.Join(store(), "config.json"))
	if err == nil {
		err = json.Unmarshal(b, &c)
	}
	return c, err
}

func isOn(c Config) bool {
	_, err := os.Lstat(filepath.Join(store(), "ON"))
	return err == nil && time.Now().Before(c.Until)
}

type list []string

func (l *list) take(args []string, i *int) error {
	if *i++; *i >= len(args) {
		return errors.New(args[*i-1] + " needs a value")
	}
	*l = append(*l, args[*i])
	return nil
}

func verb(args []string) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" {
		fmt.Print(usage)
		return nil
	}
	runs := filepath.Join(store(), "runs")
	switch args[0] {
	case "install":
		return install(args[1:])
	case "uninstall":
		c, err := readConfig()
		if err != nil {
			return err
		}
		os.Remove(filepath.Join(store(), "ON"))
		return unlink(c.Shim)
	case "on":
		c, err := readConfig()
		if err != nil {
			return errors.New("install first")
		}
		if time.Now().After(c.Until) {
			return errors.New("the recording period is over; install again to start a new one")
		}
		if err := os.WriteFile(filepath.Join(store(), "ON"), nil, 0o600); err != nil {
			return err
		}
		fmt.Printf("Recording is on until %s. Turn it off with: assay-record off\n", c.Until.Local().Format("2 Jan 15:04"))
	case "off":
		if err := os.Remove(filepath.Join(store(), "ON")); err != nil && !os.IsNotExist(err) {
			return err
		}
		fmt.Println("Recording is off. The commands run as if the recorder were not there.")
	case "status":
		c, err := readConfig()
		if err != nil {
			return errors.New("not installed")
		}
		ids := saved(runs)
		fmt.Printf("on: %v\nuntil: %s\nreal commands: %s\nlinks: %s\nrepositories: %s\nforge hosts: %s\nsaved runs: %d\n", isOn(c), c.Until.Format(time.RFC3339), c.Real, c.Shim,
			strings.Join(c.Repos, ", "), strings.Join(c.Hosts, ", "), len(ids))
		if b, err := os.ReadFile(filepath.Join(store(), "log")); err == nil {
			n := map[string]int{}
			for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
				if _, why, ok := strings.Cut(l, "\t"); ok {
					n[why]++
				}
			}
			for _, k := range slices.Sorted(keysOf(n)) {
				fmt.Printf("not saved, %s: %d\n", k, n[k])
			}
		}
	case "list":
		for _, id := range saved(runs) {
			c, err := load(filepath.Join(runs, id+".json.gz"))
			if err != nil {
				return err
			}
			fmt.Printf("%s  requests %d  %s %.100q\n", id, len(c.Tape), c.Tool, c.Args)
		}
	case "show":
		for _, id := range args[1:] {
			c, err := load(filepath.Join(runs, filepath.Base(id)+".json.gz"))
			if err != nil {
				return err
			}
			e := json.NewEncoder(os.Stdout)
			e.SetIndent("", "  ")
			e.SetEscapeHTML(false)
			if err := e.Encode(c); err != nil {
				return err
			}
		}
	case "drop":
		for _, id := range args[1:] {
			if err := os.Remove(filepath.Join(runs, filepath.Base(id)+".json.gz")); err != nil {
				return err
			}
		}
	case "pack":
		if len(args) != 2 {
			return errors.New("pack needs one directory")
		}
		return pack(runs, args[1])
	default:
		return fmt.Errorf("unknown verb %q; see assay-record help", args[0])
	}
	return nil
}
