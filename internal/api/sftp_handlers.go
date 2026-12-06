package api

// The SFTP card of the Files tab (#815, decision 0021): one volume's SFTP,
// turned on (which shows its sign-in once) and off.

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/filesvc"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/sftpaccess"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// sftpView is what the card shows.
type sftpView struct {
	On       bool   `json:"on"`
	CanTurn  bool   `json:"canTurn"`            // the person may turn it on or off (owner, admin)
	Helper   bool   `json:"helper"`             // the server's helper runs SFTP
	Host     string `json:"host,omitempty"`     // the server's address
	ReadOnly bool   `json:"readOnly"`           // the volume is read-only for this part
	Port     int    `json:"port,omitempty"`     // when on
	User     string `json:"user,omitempty"`     // when on
	Auth     string `json:"auth,omitempty"`     // key or password
	Until    string `json:"until,omitempty"`    // RFC 3339, when on
	Since    string `json:"since,omitempty"`    // RFC 3339, when on
	HostKey  string `json:"hostKey,omitempty"`  // the host key's SHA256 fingerprint
	Running  *bool  `json:"running,omitempty"`  // what the helper last said, when it said
	Problem  string `json:"problem,omitempty"`  // why it is not running
	Lasts    string `json:"lasts"`              // how long it stays on
	RunsAs   string `json:"runsAs"`             // who files are made as
	Firewall string `json:"firewall,omitempty"` // what the server's firewall does
	// Closing says SFTP was turned off but the server may still answer it:
	// its helper has not removed it yet, or is not connected.
	Closing string `json:"closing,omitempty"`
}

func (s *server) mountSFTP(h func(string, http.HandlerFunc)) {
	ws := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireAuth(s.requireWorkspace(fn)) }
	base := "/api/v1/workspaces/{ws}/services/{id}/files/sftp"
	h("GET "+base, ws(s.sftpState))
	h("POST "+base, ws(s.sftpOn))
	h("DELETE "+base, ws(s.sftpOff))
}

func (s *server) sftpHelper(server uuid.UUID) bool {
	if s.Files == nil {
		return false
	}
	hellos, ok := s.Files.Hub.(filesvc.Helloer)
	if !ok {
		return false
	}
	h, ok := hellos.Hello(server)
	return ok && h.SupportsSFTP()
}

func (s *server) sftpView(r *http.Request, t filesvc.Target) (sftpView, error) {
	now := time.Now()
	if s.Now != nil {
		now = s.Now()
	}
	v := sftpView{CanTurn: actorFrom(r).Role.AtLeast(tenancy.RoleAdmin), Helper: s.sftpHelper(t.Server), ReadOnly: t.ReadOnly,
		Lasts:    "7 days",
		RunsAs:   "the owner of the volume's top folder, with no other rights",
		Firewall: "Docker opens the port only while SFTP is on. A firewall in front of the server, such as a cloud security group, must allow it too."}
	if err := s.Pool.QueryRow(r.Context(), `select coalesce(public_ip::text, hostname, '') from servers where id = $1`, t.Server).Scan(&v.Host); err != nil {
		return v, err
	}
	a, err := sftpaccess.On(r.Context(), s.Pool, workspaceFrom(r), t.Service.ID, t.Name, now)
	if err != nil {
		return v, err
	}
	if a == nil {
		v.Closing, err = s.sftpClosing(r, t, now)
		return v, err
	}
	v.On, v.Port, v.User, v.Auth, v.HostKey = true, a.Port, a.User, a.Auth, a.Fingerprint
	v.Until, v.Since = a.Until.UTC().Format(time.RFC3339), a.Since.UTC().Format(time.RFC3339)
	if s.Engine != nil {
		if act, ok := s.Engine.Actual(t.Server); ok {
			for _, st := range act.SFTP {
				if st.ID == a.ID.String() {
					running := st.Running
					v.Running, v.Problem = &running, st.Problem
				}
			}
			// The server said what it runs, a while after this was turned
			// on, and this is not in it.
			if v.Running == nil && now.Sub(a.Since) > sftpStartGrace {
				v.Running, v.Problem = new(bool), "the server has not started it"
			}
		}
	}
	// A part held stopped has its volume left off the server's list, so
	// SFTP does not run there however long it stays on.
	if t.Service.LiveSettings != nil && t.Service.LiveSettings.Paused {
		v.Running, v.Problem = new(bool), "the part is stopped, so SFTP does not answer until it runs again"
	}
	return v, nil
}

// sftpStartGrace is how long the server is given to say SFTP runs after
// it was turned on, before the card says it has not started it.
const sftpStartGrace = 2 * time.Minute

// sftpClosing says when SFTP turned off may still answer on the server.
func (s *server) sftpClosing(r *http.Request, t filesvc.Target, now time.Time) (string, error) {
	last, err := sftpaccess.LastOff(r.Context(), s.Pool, workspaceFrom(r), t.Service.ID, t.Name, now)
	if err != nil || last == nil {
		return "", err
	}
	until := last.Until.UTC().Format("2 Jan 15:04 UTC")
	if !s.sftpConnected(t.Server) {
		return "The server's helper is not connected, so SFTP may still answer there until it connects again. It ends by itself at " + until + ".", nil
	}
	if s.Engine != nil {
		if act, ok := s.Engine.Actual(t.Server); ok {
			for _, st := range act.SFTP {
				if st.ID == last.ID.String() && st.Running {
					return "Turning off on the server.", nil
				}
			}
		}
	}
	return "", nil
}

func (s *server) sftpConnected(server uuid.UUID) bool {
	if s.Files == nil {
		return false
	}
	hellos, ok := s.Files.Hub.(filesvc.Helloer)
	if !ok {
		return false
	}
	_, ok = hellos.Hello(server)
	return ok
}

// sftpState is the card: SFTP off, or on with its connection details (never
// its key or password, which are shown once, when it is turned on).
func (s *server) sftpState(w http.ResponseWriter, r *http.Request) {
	t, ok := s.fileTarget(w, r)
	if !ok {
		return
	}
	v, err := s.sftpView(r, t)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, v)
}

// sftpOn turns SFTP on for 7 days with a new sign-in, shown in this answer
// only: a private key to download, or a password.
func (s *server) sftpOn(w http.ResponseWriter, r *http.Request) {
	t, ok := s.fileTarget(w, r)
	if !ok {
		return
	}
	var body struct {
		Auth string `json:"auth"`
	}
	if r.ContentLength != 0 {
		if err := decode(r, &body); err != nil {
			WriteError(w, err, s.Logf)
			return
		}
	}
	raw, err := json.Marshal(map[string]any{"serviceId": t.Service.ID, "volume": t.Name, "auth": body.Auth})
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	out, err := s.Actions.Execute(r.Context(), "sftp.on", callFor(r, raw))
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	v, err := s.sftpView(r, t)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	res := map[string]any{"sftp": v}
	if m, ok := out.(map[string]any); ok {
		if k, ok := m["privateKey"]; ok {
			res["privateKey"] = k
		}
		if p, ok := m["password"]; ok {
			res["password"] = p
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 201, res)
}

// sftpOff turns SFTP off at once: its container goes, and every open
// session with it.
func (s *server) sftpOff(w http.ResponseWriter, r *http.Request) {
	x, ok := s.pathService(w, r)
	if !ok {
		return
	}
	raw, err := json.Marshal(map[string]any{"serviceId": x.ID, "volume": r.URL.Query().Get("volume")})
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	if _, err := s.Actions.Execute(r.Context(), "sftp.off", callFor(r, raw)); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	out := map[string]any{"ok": true}
	// The card as it is now: it says so when the server may still answer.
	if t, err := filesvc.Resolve(r.Context(), s.Pool, x, r.URL.Query().Get("volume")); err == nil {
		if v, err := s.sftpView(r, t); err == nil {
			out["sftp"] = v
		}
	}
	writeJSON(w, 200, out)
}
