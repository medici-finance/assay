package briefdoc

import "testing"

func TestLastVerdictReadsBlocked(t *testing.T) {
	cases := []struct {
		name, ev     string
		withBlocked  Verdict
		passFailOnly Verdict
	}{
		{"empty", "", VerdictNone, VerdictNone},
		{"pass", "**VERIFY: PASS**", VerdictPass, VerdictPass},
		{"fail then pass", "**VERIFY: FAIL**\n\n**VERIFY: PASS** — reworked", VerdictPass, VerdictPass},
		{"pass then blocked", "**VERIFY: PASS**\n\n**VERIFY: BLOCKED** — re-run, runner gone", VerdictBlocked, VerdictPass},
		{"blocked then fail", "VERIFY: BLOCKED\nVERIFY:FAIL", VerdictFail, VerdictFail},
		{"fail and blocked on one line", "VERIFY: FAIL, then VERIFY: BLOCKED", VerdictBlocked, VerdictFail},
		{"quoted", "> **VERIFY: BLOCKED**\n```\nVERIFY: FAIL\n```", VerdictNone, VerdictNone},
		{"struck", "~~**VERIFY: FAIL**~~ superseded", VerdictNone, VerdictNone},
		{"partial is neither", "**VERIFY: PARTIAL**", VerdictNone, VerdictNone},
	}
	for _, c := range cases {
		if got := LastVerdict(c.ev, true); got != c.withBlocked {
			t.Errorf("%s: LastVerdict(blocked) = %q, want %q", c.name, got, c.withBlocked)
		}
		if got := LastVerdict(c.ev, false); got != c.passFailOnly {
			t.Errorf("%s: LastVerdict(pass/fail) = %q, want %q", c.name, got, c.passFailOnly)
		}
	}
}

func TestWithoutSectionDropsEvidence(t *testing.T) {
	brief := "# B\n\n## Verify\n\n| 1 | `x` |\n\n## Evidence\n\n**VERIFY: FAIL**\n\n## Notes\n\nn\n"
	want := "# B\n\n## Verify\n\n| 1 | `x` |\n\n## Notes\n\nn\n"
	if got := WithoutSection(brief, "Evidence"); got != want {
		t.Fatalf("WithoutSection:\n%q\nwant\n%q", got, want)
	}
	appended := brief[:len("# B\n\n## Verify\n\n| 1 | `x` |\n\n## Evidence\n\n**VERIFY: FAIL**\n")] + "\n| 1 | again |\n" + brief[len("# B\n\n## Verify\n\n| 1 | `x` |\n\n## Evidence\n\n**VERIFY: FAIL**\n"):]
	if WithoutSection(appended, "Evidence") != want {
		t.Fatal("an Evidence-only edit changed the Evidence-less projection")
	}
	if WithoutSection("# B\n\n## Verify\n", "Evidence") != "# B\n\n## Verify\n" {
		t.Fatal("content without an Evidence section must be unchanged")
	}
	two := "# B\n## Evidence\na\n## Verify\nv\n## Evidence\nb\n"
	if got := WithoutSection(two, "Evidence"); got != "# B\n## Verify\nv\n" {
		t.Fatalf("both Evidence sections must go: %q", got)
	}
}
