// The module set of the witness skew baseline: the statusgen commit
// statusgen/fetch-baseline.sh pins. Its one package, skewbaseline.go, only
// imports those modules, so the root builds and vets like every other. It is a
// root in images/verify-runner/go-module-roots.txt so an offline lane's module
// cache holds what the skew tests need to build that baseline from source
// when SG_OLD_BIN is unset. TestSkewBaselineModSet keeps go.mod and go.sum
// equal to the baseline's.
module github.com/medici-finance/assay/statusgen/testdata/skewbaseline

go 1.27.0

require (
	golang.org/x/sys v0.46.0
	gopkg.in/yaml.v3 v3.0.1
)
