package agent

// RsyncImage copies files from a Dokploy server during a move: an Alpine
// image with rsync and the OpenSSH client, pinned by digest the way
// ResticImage is, run on the target server with the target volume mounted.
const RsyncImage = "instrumentisto/rsync-ssh:alpine3.22@sha256:19f45502e651157313313b50ef54fc18f5c969f00752189a40d940f079d2d1bf"
