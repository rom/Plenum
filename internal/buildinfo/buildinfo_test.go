package buildinfo

import (
	"runtime"
	"runtime/debug"
	"strings"
	"testing"
)

func stub(t *testing.T, commit, date string, bi *debug.BuildInfo) {
	t.Helper()
	oc, od, orb := Commit, Date, readBuildInfo
	t.Cleanup(func() { Commit, Date, readBuildInfo = oc, od, orb })
	Commit, Date = commit, date
	readBuildInfo = func() (*debug.BuildInfo, bool) { return bi, bi != nil }
}

func TestGet_Stamped(t *testing.T) {
	// Linker values win over the toolchain's VCS settings.
	stub(t, "abc123", "1700000000", &debug.BuildInfo{Settings: []debug.BuildSetting{
		{Key: "vcs.revision", Value: "other"}, {Key: "vcs.time", Value: "2001-01-01T00:00:00Z"},
	}})
	in := Get("v0.7.0")
	if in.Version != "v0.7.0" || in.Commit != "abc123" || in.Date != "2023-11-14T22:13:20Z" || in.Modified {
		t.Fatalf("%+v", in)
	}
	if in.GoVersion != runtime.Version() || in.Platform != runtime.GOOS+"/"+runtime.GOARCH {
		t.Fatalf("%+v", in)
	}
	want := "plenum v0.7.0\ncommit: abc123\nbuilt:  2023-11-14T22:13:20Z\ngo:     " + runtime.Version() + " " + in.Platform + "\n"
	if s := in.String(); s != want {
		t.Fatalf("got %q want %q", s, want)
	}
}

func TestGet_VCSFallback(t *testing.T) {
	stub(t, "", "", &debug.BuildInfo{Settings: []debug.BuildSetting{
		{Key: "vcs.revision", Value: "deadbeef"}, {Key: "vcs.time", Value: "2026-12-01T10:00:00+01:00"},
		{Key: "vcs.modified", Value: "true"}, {Key: "GOOS", Value: "linux"},
	}})
	in := Get("")
	if in.Version != "dev" || in.Commit != "deadbeef" || in.Date != "2026-12-01T09:00:00Z" || !in.Modified {
		t.Fatalf("%+v", in)
	}
	if !strings.Contains(in.String(), "commit: deadbeef (modified)\n") {
		t.Fatal(in.String())
	}
}

func TestGet_Unknown(t *testing.T) {
	stub(t, "", "", nil)
	s := Get("1.2.3").String()
	if !strings.HasPrefix(s, "plenum 1.2.3\n") || !strings.Contains(s, "commit: unknown\n") || !strings.Contains(s, "built:  unknown\n") {
		t.Fatal(s)
	}
}

func TestNormDate_Rejects(t *testing.T) {
	for _, v := range []string{"", " ", "-5", "yesterday", "2026-13-01T00:00:00Z", "1e9", "<script>"} {
		if got := normDate(v); got != "" {
			t.Fatalf("normDate(%q) = %q", v, got)
		}
	}
	if got := normDate(" 0 "); got != "1970-01-01T00:00:00Z" {
		t.Fatal(got)
	}
}
