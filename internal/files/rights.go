// Who may do what in the Files tab (issue #815): the role table, and which
// operations change a volume (so a read-only volume refuses them).
package files

import "github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"

// Op is one thing the Files tab can do to a file or folder.
type Op int

// The operations, in the order the API lists them.
const (
	OpList Op = iota
	OpRead
	OpDownload
	OpWrite
	OpUpload
	OpMkdir
	OpRename
	OpDelete
)

// Allowed reports whether a person with role may do op to path. Listing is
// open to everyone who sees the app. Reading, downloading and changing need
// developer or up. A secret-looking path needs admin or owner for everything
// but listing. Read-only volumes are a separate check (Writable).
func Allowed(role tenancy.Role, op Op, path string) bool {
	if op == OpList {
		return role.AtLeast(tenancy.RoleViewer)
	}
	if IsSecret(path) {
		return role.AtLeast(tenancy.RoleAdmin)
	}
	return role.AtLeast(tenancy.RoleDeveloper)
}

// Writable reports whether op changes something. A read-only volume takes
// none of these.
func Writable(op Op) bool {
	switch op {
	case OpWrite, OpUpload, OpMkdir, OpRename, OpDelete:
		return true
	}
	return false
}
