package kit

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func TestMutateBeaconRefuses(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	path, err := MutateBeacon("s", nil)
	if !IsUnverifiable(err) || !strings.Contains(err.Error(), "roster beacon mutation requires a callback") {
		t.Error(err)
	}
	if _, err := os.Stat(path); err == nil {
		t.Error("wrote a beacon")
	}
	_, err = MutateBeacon("s", func(Beacon) (BeaconAction, error) { return BeaconAction(99), nil })
	if !IsUnverifiable(err) || !strings.Contains(err.Error(), "invalid roster beacon mutation action") {
		t.Error(err)
	}
	if _, err := MutateBeacon("s", func(Beacon) (BeaconAction, error) { return BeaconKeep, nil }); err != nil {
		t.Error(err)
	}
	for raw, want := range map[string]string{"[]": "must contain a JSON object", `{"a":1,"a":2}`: `duplicate beacon field "a"`, `{1:2}`: ""} {
		if _, err := decodeBeacon([]byte(raw)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", raw, err)
		}
	}
}

func TestMeterMustAgreeWithItsGate(t *testing.T) {
	over := RateLimitedAfter("refused", time.Minute)
	m, b := meter{tier: "hourly", target: "o/r", limit: 3}, meter{tier: "failures", limit: 3, breaker: true}
	for _, c := range []struct {
		m       meter
		used    int
		over    bool
		refusal error
		want    string
	}{
		{m, 2, false, nil, ""},
		{m, 3, true, over, ""},
		{b, 5, false, nil, ""}, // past its cooldown
		{m, 2, false, over, "the hourly meter on o/r counts 2 against limit 3 but its gate refuses"},
		{m, 3, true, nil, "but its gate admits"},
		{m, 2, true, over, "but its gate refuses"},
		{m, 4, false, nil, "but its gate admits"},
		{b, 1, true, over, "but its gate refuses"},
		{m, 2, false, errors.New("other"), "other"},
	} {
		err := c.m.agrees(c.used, c.over, c.refusal)
		if c.want == "" && err != nil || c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
			t.Errorf("%+v: %v", c, err)
		}
	}
}

func TestOldNames(t *testing.T) {
	var v struct{ N int }
	err := OldNames(json.Unmarshal([]byte(`{"N":"x"}`), &v), "string", "text")
	if err == nil || !strings.Contains(err.Error(), "cannot unmarshal text") {
		t.Error(err)
	}
	if OldNames(nil, "a", "b") != nil {
		t.Error("made an error of none")
	}
}

func TestIsolatedGitEnv(t *testing.T) {
	t.Setenv("GIT_DIR", "/elsewhere")
	t.Setenv("SSH_ASKPASS", "/bin/x")
	t.Setenv("KEPT", "1")
	env := "\n" + strings.Join(IsolatedGitEnv(), "\n") + "\n"
	if strings.Contains(env, "\nGIT_DIR=") || strings.Contains(env, "\nSSH_ASKPASS=") || !strings.Contains(env, "\nKEPT=1\n") {
		t.Error(env)
	}
}
