module github.com/medici-finance/assay/fleet

go 1.27.0

toolchain go1.27.5

require (
	github.com/jackc/pgx/v5 v5.13.0
	github.com/medici-finance/assay/deskcore v0.0.0-00010101000000-000000000000
	github.com/medici-finance/assay/statusgen v0.0.0-00010101000000-000000000000
	github.com/medici-finance/assay/tools/desk v0.0.0-00010101000000-000000000000
	golang.org/x/sync v0.25.0
	gopkg.in/yaml.v3 v3.0.1
)

require (
	dario.cat/mergo v1.0.1 // indirect
	github.com/Microsoft/go-winio v0.6.3 // indirect
	github.com/ProtonMail/go-crypto v1.1.6 // indirect
	github.com/aymanbagabas/go-osc52/v2 v2.0.1 // indirect
	github.com/cli/go-gh/v2 v2.13.0 // indirect
	github.com/cli/safeexec v1.0.0 // indirect
	github.com/cli/shurcooL-graphql v0.0.4 // indirect
	github.com/cloudflare/circl v1.6.3 // indirect
	github.com/cyphar/filepath-securejoin v0.6.1 // indirect
	github.com/emirpasic/gods v1.18.1 // indirect
	github.com/go-git/gcfg v1.5.1-0.20230307220236-3a3c6141e376 // indirect
	github.com/go-git/go-billy/v5 v5.9.2 // indirect
	github.com/go-git/go-git/v5 v5.19.5 // indirect
	github.com/golang/groupcache v0.0.0-20241129210726-2c02b8208cf8 // indirect
	github.com/google/go-querystring v1.2.0 // indirect
	github.com/hashicorp/go-cleanhttp v0.5.2 // indirect
	github.com/hashicorp/go-retryablehttp v0.7.8 // indirect
	github.com/henvic/httpretty v0.0.6 // indirect
	github.com/jackc/pgpassfile v1.0.0 // indirect
	github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 // indirect
	github.com/jackc/puddle/v2 v2.2.3 // indirect
	github.com/jbenet/go-context v0.0.0-20150711004518-d14ea06fba99 // indirect
	github.com/kevinburke/ssh_config v1.2.0 // indirect
	github.com/lucasb-eyer/go-colorful v1.2.0 // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	github.com/medici-finance/assay/forgeread v0.0.0 // indirect
	github.com/medici-finance/assay/gitcore v0.0.0-00010101000000-000000000000 // indirect
	github.com/medici-finance/assay/perfrec v0.0.0-00010101000000-000000000000 // indirect
	github.com/medici-finance/assay/workflow v0.0.0 // indirect
	github.com/muesli/termenv v0.16.0 // indirect
	github.com/pjbgf/sha1cd v0.8.0 // indirect
	github.com/rivo/uniseg v0.4.7 // indirect
	github.com/rogpeppe/go-internal v1.16.0 // indirect
	github.com/sergi/go-diff v1.3.2-0.20230802210424-5b0b94c5c0d3 // indirect
	github.com/skeema/knownhosts v1.3.1 // indirect
	github.com/thlib/go-timezone-local v0.0.0-20210907160436-ef149e42d28e // indirect
	github.com/xanzy/ssh-agent v0.3.3 // indirect
	gitlab.com/gitlab-org/api/client-go v1.46.0 // indirect
	golang.org/x/crypto v0.60.0 // indirect
	golang.org/x/net v0.64.0 // indirect
	golang.org/x/oauth2 v0.34.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
	golang.org/x/term v0.48.0 // indirect
	golang.org/x/text v0.44.0 // indirect
	golang.org/x/time v0.14.0 // indirect
	gopkg.in/warnings.v0 v0.1.2 // indirect
)

replace github.com/medici-finance/assay/statusgen => ../statusgen

replace github.com/medici-finance/assay/deskcore => ../deskcore

replace github.com/medici-finance/assay/forgeread => ../forgeread

replace github.com/medici-finance/assay/gitcore => ../gitcore

replace github.com/medici-finance/assay/gitquiet => ../gitquiet

replace github.com/medici-finance/assay/tools/desk => ../tools/desk

replace github.com/medici-finance/assay/comms => ../comms

replace github.com/medici-finance/assay/perfrec => ../perfrec

replace github.com/medici-finance/assay/workflow => ../workflow

replace github.com/medici-finance/assay/loopadmin => ../loopadmin

replace github.com/medici-finance/assay/workspace => ../workspace
