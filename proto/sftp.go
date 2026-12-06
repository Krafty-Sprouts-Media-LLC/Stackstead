package proto

// SFTP access to one volume (issue #815, decision 0021).

// TypeSFTPEvent is helper -> brain: one sign-in, refused sign-in or change
// made over SFTP.
const TypeSFTPEvent = "sftpEvent"

// SFTPAccess is one volume this server answers SFTP for. The helper runs
// a container of its own for each, publishing Port, and removes the
// containers of those no longer listed.
type SFTPAccess struct {
	// ID is the access's id: its container is stackstead-sftp-<ID>.
	ID string `json:"id"`
	// Volume is the Docker volume served, and nothing else.
	Volume   string `json:"volume"`
	ReadOnly bool   `json:"readOnly,omitempty"`
	// Port is the server's port Docker publishes (2222 to 2299).
	Port int `json:"port"`
	// User is the one user name accepted.
	User string `json:"user"`
	// AuthorizedKey (authorized_keys form) or PasswordHash (bcrypt): one
	// of them, never the private key or the password itself.
	AuthorizedKey string `json:"authorizedKey,omitempty"`
	PasswordHash  string `json:"passwordHash,omitempty"`
	// HostKey is the server identity's private key (PEM), made for this
	// access by the control server.
	HostKey string `json:"hostKey"`
	// Until is when it ends by itself (unix seconds): the program inside
	// stops then, even if the helper never hears that it was turned off.
	Until int64 `json:"until"`
}

// SFTPEvent is what one SFTP container said, for Activity.
type SFTPEvent struct {
	AccessID string `json:"accessId"`
	Kind     string `json:"kind"` // signin, refused, change
	Remote   string `json:"remote,omitempty"`
	Op       string `json:"op,omitempty"` // write, mkdir, rename, delete, rmdir, setstat
	Path     string `json:"path,omitempty"`
	To       string `json:"to,omitempty"`
	At       int64  `json:"at"` // unix seconds
}

// SFTPPortFirst and SFTPPortLast bound the server ports SFTP is published on.
const (
	SFTPPortFirst = 2222
	SFTPPortLast  = 2299
)

// SFTPContainerName is the container of access id.
func SFTPContainerName(id string) string { return "stackstead-sftp-" + id }

// SupportsSFTP reports whether the helper runs SFTP for a volume
// (HelperCaps.SFTP). The control server turns SFTP on only where it does.
func (h Hello) SupportsSFTP() bool { return h.Caps != nil && h.Caps.SFTP }

// SFTPState is one listed SFTP access on the server: running, or why not.
type SFTPState struct {
	ID      string `json:"id"`
	Running bool   `json:"running"`
	Problem string `json:"problem,omitempty"`
}
