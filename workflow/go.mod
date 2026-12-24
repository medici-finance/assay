module github.com/medici-finance/assay/workflow

go 1.27.0

toolchain go1.27.5

require (
	github.com/jackc/pgx/v5 v5.12.0
	github.com/medici-finance/assay/forgeread v0.0.0
	github.com/medici-finance/assay/statusgen v0.0.0-00010101000000-000000000000
	github.com/pressly/goose/v3 v3.29.0
	gopkg.in/yaml.v3 v3.0.1
)

require (
	github.com/jackc/pgpassfile v1.0.0 // indirect
	github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 // indirect
	github.com/jackc/puddle/v2 v2.2.3 // indirect
	github.com/kr/pretty v0.3.1 // indirect
	github.com/medici-finance/assay/deskcore v0.0.0-00010101000000-000000000000 // indirect
	github.com/mfridman/interpolate v0.0.2 // indirect
	github.com/rogpeppe/go-internal v1.14.1 // indirect
	github.com/sethvargo/go-retry v0.5.0 // indirect
	go.uber.org/multierr v1.11.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
	golang.org/x/text v0.44.0 // indirect
)

replace github.com/medici-finance/assay/forgeread => ../forgeread

replace github.com/medici-finance/assay/statusgen => ../statusgen

replace github.com/medici-finance/assay/deskcore => ../deskcore

replace github.com/medici-finance/assay/gitcore => ../gitcore

replace github.com/medici-finance/assay/gitquiet => ../gitquiet

replace github.com/medici-finance/assay/perfrec => ../perfrec
