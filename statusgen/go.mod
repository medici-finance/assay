module github.com/medici-finance/assay/statusgen

go 1.27.0

toolchain go1.27.5

require (
	github.com/medici-finance/assay/deskcore v0.0.0-00010101000000-000000000000
	github.com/medici-finance/assay/forgeread v0.0.0-00010101000000-000000000000
	github.com/medici-finance/assay/gitquiet v0.0.0-00010101000000-000000000000
	golang.org/x/sys v0.50.0
	gopkg.in/yaml.v3 v3.0.1
)

require (
	github.com/kr/pretty v0.3.1 // indirect
	github.com/rogpeppe/go-internal v1.14.1 // indirect
	gopkg.in/check.v1 v1.0.0-20201130134442-10cb98267c6c // indirect
)

replace github.com/medici-finance/assay/forgeread => ../forgeread

replace github.com/medici-finance/assay/gitquiet => ../gitquiet

replace github.com/medici-finance/assay/deskcore => ../deskcore

replace github.com/medici-finance/assay/gitcore => ../gitcore
