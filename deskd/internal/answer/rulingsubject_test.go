package answer

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/deskd/internal/contract"
	"github.com/medici-finance/assay/deskd/internal/domain"
)

// gateIssue is a decision-gate issue as the desk tools' composer files it: their golden file.
func gateIssue(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("../../../tools/desk/internal/deskkit/testdata/decisionreply/plain/body.golden")
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSuffix(string(raw), "\n")
}

// On a decision-gate issue both composers keep the issue's own subject line, on its own line.
// The desk tools feed the same golden comments to the ruling gate (TestConsoleReplyGate).
//
// regression: #9628
func TestDecisionBodyRulingSubject(t *testing.T) {
	loaded := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	compose := map[string]func(*Service) error{
		"console": func(s *Service) error {
			req := testReq()
			req.Option, req.LastSeenUpdatedAt = "1", loaded
			_, err := s.Answer(context.Background(), liveSession(t), req)
			return err
		},
		"signed": func(s *Service) error {
			at := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
			act := &SignedAct{login: "operator", keyID: "example-key", fingerprint: "SHA256:example", nonce: "example-nonce",
				signed: contract.SignedIntent{Login: "operator", OptionID: "1", OptionsRev: strings.Repeat("a", 40), IssuedAt: at, ExpiresAt: at.Add(time.Minute)}}
			req := testReq()
			req.Option, req.Text, req.LastSeenUpdatedAt = "1", "", loaded
			_, err := s.commit(context.Background(), req, act)
			return err
		},
	}
	for name, post := range compose {
		t.Run(name, func(t *testing.T) {
			w := &fakeWriter{state: IssueState{Body: gateIssue(t), UpdatedAt: loaded}}
			if err := post(NewService(w, nil, nil, time.Now)); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains("\n"+w.lastComment+"\n", "\nsdlc/18: 1\nRuling-Subject: example:ex:sdlc:b-18@2 card=none\n") {
				t.Errorf("the comment lacks the issue's reply pair:\n%s", w.lastComment)
			}
			if name == "signed" {
				if rec, state := contract.ParseAnswerRecord(w.lastComment); state != contract.Answered || rec.OptionID != "1" {
					t.Errorf("the answer record no longer parses: %+v %v", rec, state)
				}
			}
			golden := filepath.Join("testdata", "rulingsubject", name+".golden")
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Error(err)
			}
			if w.lastComment+"\n" != string(want) {
				t.Errorf("comment differs from %s:\n%s", golden, w.lastComment)
			}
		})
	}
}

// Where the comment could not be a ruling, nothing is posted, the issue stays open, the draft
// is kept and the person is told what to do. Other issues keep the plain comment.
//
// regression: #9628
func TestDecisionBodyNoSubject(t *testing.T) {
	const marker = "<!-- decision-gate: example:ex:sdlc:18 -->\n"
	const pair = "```text\nsdlc/18: <option>\nRuling-Subject: example:ex:sdlc:b-18@2 card=none\n```\n"
	const ask = "deskdecision ensure <brief-file> --at spec --dry-run. Then comment on the GitHub issue itself with both lines"
	for _, tc := range []struct{ name, body, option, text, want string }{
		{"older issue", marker, "1", "", ask},
		{"two lines", marker + pair + "\n> ruling subject: other\n", "1", "", ask},
		{"line of another brief", marker + strings.ReplaceAll(pair, "18", "19"), "1", "", ask},
		{"subject of another brief", marker + strings.Replace(pair, "b-18", "b-19", 1), "1", "", ask},
		{"board id of another brief", marker + strings.Replace(pair, "sdlc/18", "sdlc/19", 1), "1", "", ask},
		{"line in a comment", marker + "<!--\n" + pair + "-->\n", "1", "", ask},
		{"no option", marker + pair, "", "keep it", "choosing one of its options"},
		{"option of two lines", marker + pair, "1\nx", "", "choosing one of its options"},
		{"text with a line", marker + pair, "1", "ok\n Ruling-Subject: other", "leave it out"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := &fakeWriter{state: IssueState{Body: tc.body}}
			svc := NewService(w, nil, nil, time.Now)
			sess := liveSession(t)
			req := testReq()
			req.Option, req.Text = domain.OptionID(tc.option), tc.text
			_, err := svc.Answer(context.Background(), sess, req)
			if !errors.Is(err, ErrNoRulingSubject) || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want ErrNoRulingSubject with %q", err, tc.want)
			}
			if w.comments != 0 || w.closes != 0 {
				t.Errorf("comments=%d closes=%d, want none", w.comments, w.closes)
			}
			if _, ok, _ := svc.LoadDraft(sess, req.ID); !ok {
				t.Error("the draft was dropped")
			}
			if got := StatusForError(err); got != http.StatusUnprocessableEntity {
				t.Errorf("status %d", got)
			}
		})
	}
	for _, body := range []string{"", "<!-- decision-gate: DR-example -->\n"} {
		w := &fakeWriter{state: IssueState{Body: body}}
		if _, err := NewService(w, nil, nil, time.Now).Answer(context.Background(), liveSession(t), testReq()); err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(w.lastComment, "Decision: `keep-it`") {
			t.Errorf("%q changed the plain comment: %s", body, w.lastComment)
		}
	}
}

type bodyCred struct{}

func (bodyCred) Token() (string, error) { return "example", nil }
func (bodyCred) TokenActor() string     { return humanActor() }
func (bodyCred) Present() bool          { return true }

// The issue text the rule reads is the platform's.
//
// regression: #9628
func TestCurrentStateBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{"state": "open", "body": "text"})
	}))
	defer srv.Close()
	st, err := NewHumanWriter(srv.URL, bodyCred{}).CurrentState(context.Background(), testRef)
	if err != nil || st.Body != "text" {
		t.Fatalf("%+v %v", st, err)
	}
}
