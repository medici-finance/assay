// Positive control for TestNoUnscopedHelperInCellctl: one planted helper on the unscoped key.
// Under testdata/, so the go tool never builds it.
package credscope

var planted = []string{"-c", "credential.helper=", "-c", `credential.helper=!f(){ echo username=fixture; }; f`}
