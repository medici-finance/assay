package tree

import "testing"

func TestOriginNamesTheRepositoryOfThisForge(t *testing.T) {
	const at = "@" + "github.com"
	github, gitlab := &Config{forges: []string{"github"}}, &Config{forges: []string{"gitlab"}}
	for raw, want := range map[string]string{
		"https://github.com/o/one.git":                        "o/one",
		"https://github.com:443/o/one":                        "o/one",
		"https://x:y" + at + "/o/one":                         "o/one",
		"git" + at + ":o/one.git":                             "o/one",
		"github.com:o/one":                                    "o/one",
		"ssh:" + "//git" + at + ":22/o/one":                   "o/one",
		"http://127.0.0.1:4000/git/o/one":                     "o/one",
		"http://x" + "@127.0.0.1:4000/git/o/one":              "o/one",
		"http://other.example/git/o/one":                      "",
		"http://127.0.0.1:4000/o/one":                         "",
		"http://github.com/o/one":                             "",
		"https://other.example/o/one.git":                     "",
		"https://github.com:8443/o/one":                       "",
		"https://x:y" + "@other.example/o/one":                "",
		"https://github.com.other.example/o/one":              "",
		"git" + "@other.example:o/one.git":                    "",
		"[other.example]" + at + ":o/one.git":                 "",
		"a%5Bb" + at + ":o/one":                               "",
		"ssh:" + "//git" + at + "/o/one?" + "@other.example/": "",
		"ssh:" + "//git" + at + "/o/one#x":                    "",
		"./dir/git" + at + ":o/one":                           "",
		"https://github.com/group/o/one":                      "",
		"https://github.com/o/..":                             "",
		"https://gitlab.com/o/one":                            "",
		"/srv/o/one":                                          "",
		"":                                                    "",
	} {
		if got := github.repoOf(raw + "\n"); got != want {
			t.Errorf("%q is %q, want %q", raw, got, want)
		}
	}
	if got := (&Config{}).repoOf("https://gitlab.com/o/one"); got != "o/one" {
		t.Errorf("without a roster either forge may be meant: %q", got)
	}
	t.Setenv("GITLAB_API_BASE", "https://gitlab.example/api/v4")
	for raw, want := range map[string]string{
		"https://gitlab.example/group/sub/one.git": "group/sub/one",
		"https://gitlab.example/group/../one.git":  "",
		"https://gitlab.com/o/one":                 "",
		"https://github.com/o/one":                 "",
	} {
		if got := gitlab.repoOf(raw); got != want {
			t.Errorf("%q is %q, want %q", raw, got, want)
		}
	}
}
