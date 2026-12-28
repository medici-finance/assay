package priority

import (
	"context"
	"fmt"
	"github.com/medici-finance/assay/deskd/internal/adapter"
	"github.com/medici-finance/assay/deskd/internal/domain"
	"testing"
	"time"
)

func TestRank(t *testing.T) {
	now := time.Now()
	roster := Roster{Ratifier: "operator", Apps: []string{"desk"}, Trusted: []string{"operator", "desk[bot]"}}
	eligible := map[string]Candidate{}
	res := adapter.FetchResult{Health: adapter.RepoHealth{CheckedAt: now, Assessment: domain.Clean(domain.Probe{})}}
	options := "## Options\n1. Keep it\n2. Change it"
	for i, body := range []string{
		options + "\nUnblocks: #9, #10, #10", options + "\n<!-- decision-gate: project/02 -->", "Options:\n1. Yes\n2. No", options, options, options, options, options,
		"## Options\n1. Only", "default: ship\ncaught-by: merge\n" + options, options, options, options, "class: irreversible\ndefault: ship\ncaught-by: merge\n" + options, options} {
		u := fmt.Sprint(i)
		iss := adapter.RawIssue{URL: u, Title: u, CreatedAt: now.Add(-time.Duration(i+1) * time.Hour), Body: body, Author: "desk", AuthorBot: true, Labels: []string{"needs-decision"}}
		switch i {
		case 2:
			iss.Labels = append(iss.Labels, "urgent")
		case 3, 4, 5, 10, 11, 12:
			c := adapter.RawComment{Login: "operator", Body: "Option 1", Edited: i == 4}
			if i == 5 {
				c.Body = "Hold?"
			}
			if i == 3 {
				c.Login = "desk"
				c.AuthorBot = true
			}
			iss.Comments = []adapter.RawComment{c}
			iss.CommentCount = 1
			if i == 11 {
				iss.CommentCount = 25
			}
			if i == 12 {
				iss.Comments = append(iss.Comments, adapter.RawComment{Login: "desk", AuthorBot: true, Body: "new ask"})
				iss.CommentCount++
			}
		case 6:
			iss.Author = "visitor"
			iss.AuthorBot = false
		}
		if i != 14 {
			eligible[u] = Candidate{URL: u, Title: u}
		}
		res.Issues = append(res.Issues, iss)
	}
	f := &Feed{}
	f.Observe("owner/repo", res)
	list := f.Rank(context.Background(), now, roster, eligible)
	if list.Unavailable || list.Ruled != 1 || list.Unknown != 1 || list.Single != 1 || list.Default != 1 || list.Prepare != 3 || list.Ready != 7 || len(list.Picks) != 5 {
		t.Fatalf("%+v", list)
	}
	for i, u := range []string{"0", "1", "2", "13", "12"} {
		if list.Picks[i].URL != u {
			t.Errorf("position %d got %s expected %s", i, list.Picks[i].URL, u)
		}
	}
	if old := f.Rank(context.Background(), now.Add(time.Hour), roster, eligible); old.Unknown != len(eligible) || old.Ready != 0 {
		t.Fatal("stale items promoted")
	}
}

func TestExcerpt(t *testing.T) {
	for input, want := range map[string]string{
		"## Impact\nThe change holds two deliveries. More details.": "The change holds two deliveries.",
		"## Why now\r\n\r\nThe report is due tomorrow.":             "The report is due tomorrow.",
		"<!-- gate -->\n\n## Options\n1. One\n2. Two":               "",
	} {
		if got := excerpt(input); got != want {
			t.Errorf("excerpt %q, want %q", got, want)
		}
	}
}
