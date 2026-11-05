# 0001: Helper transport is WebSocket + JSON over mutually authenticated TLS

**Context.** The helper on each server must keep one long-lived, two-way connection to the control server (commands now; logs and terminal later), with no inbound ports on app servers. The design left the transport to the builder.

**Decision.**
- The helper dials out to a dedicated helper port (7443) over TLS 1.3, using a client certificate issued by the control server's internal CA at join.
- Messages are versioned JSON envelopes (the `proto` package) over a WebSocket.
- At join, the helper downloads the CA certificate and refuses to continue unless its SHA-256 matches the fingerprint in the join command. From then on, standard TLS verification applies. `InsecureSkipVerify` is never used.

**Rejected.** gRPC. Protobuf code generation adds toolchain friction on Windows development machines and in AI-agent workflows, for little gain at our message volume.

**Consequences.** Messages are human-readable and easy to debug, at the cost of hand-written message types. Binary streams (the terminal) will use separate WebSocket frames later.
