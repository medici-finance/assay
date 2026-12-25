package main

import (
	"context"
	"crypto/rsa"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/medici-finance/assay/deskcore/verdict"

	"github.com/medici-finance/assay/verifyctl/api/v1alpha1"
	"github.com/medici-finance/assay/verifyctl/publish"
	"github.com/medici-finance/assay/verifyctl/record"
	"github.com/medici-finance/assay/verifyctl/token"
)

// outside holds the flags for everything that leaves the cluster: the App that mints
// tokens, the records repository and the Check Runs.
type outside struct {
	api, appKey                          string
	appID, installation                  int64
	recordsRepo, recordsBranch, webURL   string
	oldKeys, checkRepos, checkName, from string
	interval                             time.Duration
	writes                               int
}

func (o *outside) register(fl *flag.FlagSet) {
	fl.StringVar(&o.api, "github-api", "https://api.github.com", "GitHub API that tokens are minted at and Check Runs posted to")
	fl.Int64Var(&o.appID, "app-id", 0, "GitHub App; without it sources are fetched without a credential and nothing is published")
	fl.Int64Var(&o.installation, "installation-id", 0, "the App's installation")
	fl.StringVar(&o.appKey, "app-key", "", "mounted PEM file with the App's private key")
	fl.StringVar(&o.recordsRepo, "records-repo", "", "owner/name of the repository records are pushed to; empty keeps them in -records only")
	fl.StringVar(&o.recordsBranch, "records-branch", "main", "branch of the records repository; it has to exist")
	fl.StringVar(&o.webURL, "records-base-url", "https://github.com", "forge the records repository is on")
	fl.StringVar(&o.oldKeys, "old-record-keys", "", "comma-separated PEM files with public keys that earlier records were signed with")
	fl.StringVar(&o.from, "records-author", "verifyctl <verifyctl@localhost>", "author of the commits that add records")
	fl.StringVar(&o.checkRepos, "check-run-repos", "", "comma-separated owner/name list of repositories that get Check Runs; empty posts none")
	fl.StringVar(&o.checkName, "check-run-name", "assay/verify", "name of the Check Run")
	fl.DurationVar(&o.interval, "publish-interval", time.Minute, "time between two passes over what is not published yet")
	fl.IntVar(&o.writes, "writes-per-hour", 50, "most writes an hour to one repository, pushes included; at most 100")
}

func commas(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return r == ',' })
}

// recordKeys is the current key and the ones that earlier records were signed with.
func (o *outside) recordKeys(current *rsa.PublicKey) ([]*rsa.PublicKey, error) {
	keys := []*rsa.PublicKey{current}
	for _, f := range commas(o.oldKeys) {
		raw, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		k, err := verdict.ParseRSAPublicKeyPEM(raw)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
		keys = append(keys, k)
	}
	return keys, nil
}

// app returns nil when no App is configured, and refuses half a configuration.
func (o *outside) app() (*token.App, error) {
	if o.recordsRepo == "" && o.checkRepos != "" {
		return nil, errors.New("-check-run-repos needs -records-repo: a Check Run links to published records")
	}
	if o.appID == 0 && o.installation == 0 && o.appKey == "" {
		if o.recordsRepo != "" {
			return nil, errors.New("-records-repo needs -app-id, -installation-id and -app-key")
		}
		return nil, nil
	}
	if o.appID <= 0 || o.installation <= 0 || o.appKey == "" {
		return nil, errors.New("-app-id, -installation-id and -app-key go together")
	}
	api, err := token.NewClient(o.api, time.Now)
	if err != nil {
		return nil, err
	}
	key, err := record.LoadKey(o.appKey)
	if err != nil {
		return nil, fmt.Errorf("the App key: %w", err)
	}
	return &token.App{Client: api, ID: o.appID, Installation: o.installation, Key: key}, nil
}

// publisher returns nil when there is no records repository.
func (o *outside) publisher(app *token.App, records, namespace string, signer *record.Signer, c client.Client) (*publish.Publisher, error) {
	if o.recordsRepo == "" {
		return nil, nil
	}
	if owner, name, ok := strings.Cut(o.recordsRepo, "/"); !ok || owner == "" || name == "" || !strings.HasPrefix(o.webURL, "https://") {
		return nil, fmt.Errorf("records repository %q at %q is not owner/name on an https forge", o.recordsRepo, o.webURL)
	}
	state := filepath.Join(records, ".publish")
	if err := os.MkdirAll(state, 0o700); err != nil {
		return nil, err
	}
	keys, err := o.recordKeys(signer.Public())
	if err != nil {
		return nil, err
	}
	budget, err := publish.NewBudget(filepath.Join(state, "writes.json"), o.writes, time.Now)
	if err != nil {
		return nil, err
	}
	web := strings.TrimSuffix(o.webURL, "/") + "/" + o.recordsRepo
	push := &publish.Tokens{App: app, Want: token.WriteRecords, Now: time.Now}
	p := &publish.Publisher{Budget: budget, Interval: o.interval, Now: time.Now,
		Records: &publish.Records{Out: record.Dir(records), State: state, Remote: web + ".git", Repo: o.recordsRepo, Branch: o.recordsBranch, Keys: keys,
			Token:  func(ctx context.Context) (token.Token, error) { return push.Get(ctx, o.recordsRepo) },
			Budget: budget, Author: o.from, Now: time.Now},
		Named: func(ctx context.Context) (map[string]string, error) {
			runs := &v1alpha1.VerifyRunList{}
			err := c.List(ctx, runs, client.InNamespace(namespace))
			named := map[string]string{}
			for _, r := range runs.Items {
				if r.Status.RecordDigest != "" {
					named[r.Status.RecordDigest] = r.Name
				}
			}
			return named, err
		}}
	if repos := commas(o.checkRepos); len(repos) > 0 {
		post := &publish.Tokens{App: app, Want: token.WriteChecks, Now: time.Now}
		p.Checks = &publish.Checks{API: app.Client, Token: post.Get, Forget: post.Forget, AppID: app.ID, Name: o.checkName,
			RecordsURL: web + "/blob/" + o.recordsBranch, Repos: repos, Budget: budget, File: filepath.Join(state, "checks.json"), Now: time.Now}
	}
	return p, nil
}
