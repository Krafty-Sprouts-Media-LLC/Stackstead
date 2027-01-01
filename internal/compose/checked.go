// The checks an imported app goes through before it is stored, and how an
// import again merges a file's settings into the ones Stackstead already has.
package compose

import (
	"encoding/json"
	"reflect"
	"strconv"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

// checkPlanned runs on an imported app the checks service.create runs on a new
// one: the image name and the settings (health path, ports, limits). The plan
// only warns about a problem so the person can read the whole report; storing
// it would make an app that cannot deploy, so the import stops here and says
// which service and what to change (#108). It returns the image and the
// settings with their defaults filled in.
// before is the part's stored settings (empty for a new part): only a
// deploy says which volumes were adopted (#227).
func checkPlanned(ps PlannedService, before services.Settings) (string, services.Settings, error) {
	// An app built from its repository has no image until its first build.
	image := ps.Image
	if image != "" {
		var err error
		if image, err = services.CheckImage(image); err != nil {
			return "", ps.Settings, actions.Invalid(ps.Name + ": " + err.Error())
		}
	}
	st := ps.Settings
	st.KeepDeployFacts(before)
	if err := st.Check(); err != nil {
		return "", ps.Settings, actions.Invalid(ps.Name + ": " + err.Error())
	}
	return image, st, nil
}

// cores turns the CPU limit Compose holds (a 32-bit number of cores, so 0.1 is
// really 0.10000000149) into the cores written in the file (#108).
func cores(n float32) float64 {
	f, err := strconv.ParseFloat(strconv.FormatFloat(float64(n), 'f', -1, 32), 64)
	if err != nil {
		return float64(n)
	}
	return f
}

// mergeSettings is the settings an import again stores: what the file says
// replaces what is there, and what the file does not mention stays as it is,
// so a port or health check set in Stackstead survives (#127). A plan starts
// from the defaults, so a field still at its default is one the file did not
// mention. The one thing this cannot tell is a file that says exactly the
// default (replicas: 1) over a value set here; that keeps the value set here.
func mergeSettings(have, file services.Settings) services.Settings {
	def := services.Defaults()
	out := have
	v := reflect.ValueOf(&out).Elem()
	f := reflect.ValueOf(file)
	d := reflect.ValueOf(def)
	for i := range v.NumField() {
		if !reflect.DeepEqual(f.Field(i).Interface(), d.Field(i).Interface()) {
			v.Field(i).Set(f.Field(i))
		}
	}
	// Which settings follow a variable is the file's to say: one it now
	// writes as a plain value, or no longer writes, follows none (#1236).
	out.FromVars = file.FromVars
	// Whether the command and entrypoint are filled in follows the file
	// whenever it writes them (#1427); one set in Stackstead stays as it is.
	if len(file.Command) > 0 {
		out.FillCommand, out.CommandLine = file.FillCommand, file.CommandLine
	}
	if len(file.Entrypoint) > 0 || file.NoEntrypoint {
		// One or the other: an entrypoint the file now writes runs, also after
		// it said "" before, and the other way round (#2292).
		out.Entrypoint, out.NoEntrypoint = file.Entrypoint, file.NoEntrypoint
		out.FillEntrypoint, out.EntrypointLine = file.FillEntrypoint, file.EntrypointLine
	}
	return out
}

// sameSettings tells whether two settings store the same JSON.
func sameSettings(a, b services.Settings) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}
