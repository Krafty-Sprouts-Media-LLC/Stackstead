// Gives the external tests (package variables_test) the deploy's own
// filling-in, so they can compare it with services.Interpolate, which this
// package's internal tests cannot import (services imports variables).
package variables

// ExpandRefs is expandRefs, for tests.
var ExpandRefs = expandRefs
