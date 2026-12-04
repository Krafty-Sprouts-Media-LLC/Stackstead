package apps

import "testing"

// #1195 low items: where the release step runs, read from the Dockerfile.
// Files of the folder copied one by one into where it works put the
// folder's contents there, so no `cd web &&` is added.
func TestRunsIn(t *testing.T) {
	for _, c := range []struct {
		name, dockerfile string
		want             bool
	}{
		{"works in it", "FROM node:22\nCOPY . /app\nWORKDIR /app/web\n", true},
		{"copies only it", "FROM node:22\nWORKDIR /app\nCOPY web/ .\n", true},
		{"whole context", "FROM node:22\nWORKDIR /app\nCOPY . .\n", false},
		{"into its own folder", "FROM node:22\nWORKDIR /app\nCOPY web ./web\n", false},
		{"piecemeal", "FROM node:22\nWORKDIR /app\nCOPY web/package.json web/package-lock.json ./\nRUN npm ci\nCOPY web/prisma ./prisma\nCOPY web/src ./src\n", true},
		{"piecemeal, then the whole context", "FROM node:22\nWORKDIR /app\nCOPY web/package.json ./\nCOPY . .\n", false},
		{"a file of it elsewhere", "FROM node:22\nWORKDIR /app\nCOPY . .\nCOPY web/nginx.conf /etc/nginx/conf.d/nginx.conf\n", false},
		{"files into a folder of it", "FROM node:22\nWORKDIR /app\nCOPY web/package.json web/package.json\nCOPY web/prisma ./web/prisma\n", false},
		{"piecemeal, then into its own folder", "FROM node:22\nWORKDIR /app\nCOPY web/package.json ./\nRUN npm ci\nCOPY web ./web\n", false},
		{"one file of it over the whole context", "FROM node:22\nWORKDIR /app\nCOPY . .\nCOPY web/.env ./\n", false},
		{"one named file of it over the whole context", "FROM node:22\nWORKDIR /app\nCOPY . .\nCOPY web/nginx.conf ./nginx.conf\n", false},
		{"only it over the whole context", "FROM node:22\nWORKDIR /app\nCOPY . .\nCOPY web/ .\n", true},
		{"piecemeal by full path", "FROM node:22\nWORKDIR /app\nCOPY web/src /app/src\n", true},
	} {
		if got := runsIn(c.dockerfile, "", "web"); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}
