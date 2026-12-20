package proc

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/miekg/dns"
)

const fakeStateEnv = "FINGERTIP_TEST_FAKE_HNSD"

// TestMain lets the test binary stand in for hnsd: HNSProc starts it with
// hnsd's own arguments and it answers hnsd's chain status queries.
func TestMain(m *testing.M) {
	if state := os.Getenv(fakeStateEnv); state != "" {
		runFakeHnsd(state)
		return
	}
	os.Exit(m.Run())
}

// runFakeHnsd serves "<height> <progress> <synced>" from the state file the way
// hnsd does: TXT records of class HS below chain.hnsd.
func runFakeHnsd(state string) {
	var addr string
	for i, arg := range os.Args {
		if arg == "--ns-host" {
			addr = os.Args[i+1]
		}
	}

	handler := dns.HandlerFunc(func(w dns.ResponseWriter, req *dns.Msg) {
		res := new(dns.Msg)
		res.SetReply(req)
		b, err := os.ReadFile(state)
		fields := strings.Fields(string(b))
		if err != nil || len(fields) != 3 || req.Question[0].Qclass != dns.ClassHESIOD ||
			req.Question[0].Name != "chain.hnsd." {
			res.Rcode = dns.RcodeServerFailure
			w.WriteMsg(res)
			return
		}
		for i, name := range []string{"height.tip.chain.hnsd.", "progress.chain.hnsd.", "synced.chain.hnsd."} {
			res.Answer = append(res.Answer, &dns.TXT{
				Hdr: dns.RR_Header{Name: name, Rrtype: dns.TypeTXT, Class: dns.ClassHESIOD},
				Txt: []string{fields[i]},
			})
		}
		w.WriteMsg(res)
	})

	fmt.Println((&dns.Server{Addr: addr, Net: "udp", Handler: handler}).ListenAndServe())
	os.Exit(1)
}

type fakeHnsd struct {
	t     *testing.T
	state string
}

func (f fakeHnsd) report(height uint64, progress float64, synced bool) {
	f.t.Helper()
	tmp := f.state + ".tmp"
	if err := os.WriteFile(tmp, []byte(fmt.Sprintf("%d %f %v", height, progress, synced)), 0600); err != nil {
		f.t.Fatal(err)
	}
	if err := os.Rename(tmp, f.state); err != nil {
		f.t.Fatal(err)
	}
}

func (f fakeHnsd) stopAnswering() {
	f.t.Helper()
	if err := os.Remove(f.state); err != nil {
		f.t.Fatal(err)
	}
}

func freeUDPAddr(t *testing.T) string {
	t.Helper()
	c, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	return c.LocalAddr().String()
}

func startWithFakeHnsd(t *testing.T) (*HNSProc, fakeHnsd) {
	t.Helper()
	fake := fakeHnsd{t, filepath.Join(t.TempDir(), "state")}
	t.Setenv(fakeStateEnv, fake.state)

	p, err := NewHNSProc(os.Args[0], freeUDPAddr(t), freeUDPAddr(t), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	p.Verbose = false
	p.statusInterval = 10 * time.Millisecond
	fake.report(100, 0.25, false)
	p.Start(make(chan error, 1))
	t.Cleanup(p.Stop)
	return p, fake
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("timed out waiting for %s", what)
}

// dataDirWithSpace is like the real one on macOS, in "Application Support".
func dataDirWithSpace(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "data dir")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	return dir
}

func argAfter(args []string, name string) string {
	for i, arg := range args {
		if arg == name && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}

func TestHnsdResumesFromSavedCheckpoint(t *testing.T) {
	dir := dataDirWithSpace(t)
	p, err := NewHNSProc("hnsd", "127.0.0.1:1", "127.0.0.1:2", dir)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(p.args, "|"), "|--checkpoint|") {
		t.Errorf("hnsd args %q do not contain --checkpoint", p.args)
	}
	if got := argAfter(p.args, "--prefix"); got != dir {
		t.Errorf("--prefix = %q, want %q", got, dir)
	}
}

// hnsd denies an unknown TLD with an NSEC record that covers the whole root
// zone. If Unbound may reuse it, one mistyped name makes other TLDs disappear.
func TestUnknownTLDCannotDenyOtherNames(t *testing.T) {
	p, err := NewHNSProc("hnsd", "127.0.0.1:1", "127.0.0.1:2", dataDirWithSpace(t))
	if err != nil {
		t.Fatal(err)
	}
	conf, err := os.ReadFile(argAfter(p.args, "--rs-config"))
	if err != nil {
		t.Fatalf("hnsd has no resolver config: %v", err)
	}
	// Unbound only accepts the option inside a server section
	if got := strings.Fields(string(conf)); strings.Join(got, " ") != "server: aggressive-nsec: no" {
		t.Errorf("resolver config = %q", conf)
	}
}

func TestMissingDataDirIsAnError(t *testing.T) {
	if _, err := NewHNSProc("hnsd", "127.0.0.1:1", "127.0.0.1:2", filepath.Join(t.TempDir(), "gone")); err == nil {
		t.Error("no error for a missing data dir")
	}
}

func TestSyncedOnlyWhenHnsdSaysSo(t *testing.T) {
	p, fake := startWithFakeHnsd(t)

	eventually(t, "height 100", func() bool { return p.GetHeight() == 100 })
	if p.Synced() {
		t.Fatal("synced while hnsd is still syncing")
	}
	if got := p.GetProgress(); got != 0.25 {
		t.Fatalf("progress = %v, want 0.25", got)
	}

	// all but done is still not synced
	fake.report(199, 0.9999, false)
	eventually(t, "height 199", func() bool { return p.GetHeight() == 199 })
	if p.Synced() {
		t.Fatal("synced before hnsd said so")
	}

	fake.report(200, 1, true)
	eventually(t, "synced", p.Synced)
}

func TestStaysSyncedWhenAStatusQueryFails(t *testing.T) {
	p, fake := startWithFakeHnsd(t)
	fake.report(200, 1, true)
	eventually(t, "synced", p.Synced)

	fake.stopAnswering()
	time.Sleep(10 * p.statusInterval)
	if !p.Synced() || p.GetHeight() != 200 {
		t.Fatalf("synced = %v, height = %d after failed queries, want true, 200", p.Synced(), p.GetHeight())
	}
}

func TestStopForgetsSyncState(t *testing.T) {
	p, fake := startWithFakeHnsd(t)
	fake.report(200, 1, true)
	eventually(t, "synced", p.Synced)

	p.Stop()
	for i := 0; i < 20; i++ {
		if p.Synced() || p.GetHeight() != 0 || p.GetProgress() != 0 {
			t.Fatalf("synced = %v, height = %d, progress = %v after stop", p.Synced(), p.GetHeight(), p.GetProgress())
		}
		time.Sleep(p.statusInterval)
	}
}

func TestRestartReportsTheNewProcess(t *testing.T) {
	p, fake := startWithFakeHnsd(t)
	fake.report(200, 1, true)
	eventually(t, "synced", p.Synced)

	p.Stop()
	fake.report(150, 0.5, false)
	p.Start(make(chan error, 1))
	eventually(t, "height 150", func() bool { return p.GetHeight() == 150 })
	if p.Synced() {
		t.Fatal("synced carried over from the previous process")
	}
}

func TestStopRightAfterStartLeavesNothingRunning(t *testing.T) {
	fake := fakeHnsd{t, filepath.Join(t.TempDir(), "state")}
	t.Setenv(fakeStateEnv, fake.state)
	p, err := NewHNSProc(os.Args[0], freeUDPAddr(t), freeUDPAddr(t), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	p.Verbose = false
	t.Cleanup(p.Stop)

	exited := make(chan error, 1)
	p.Start(exited)
	p.Stop()
	select {
	case <-exited:
	case <-time.After(5 * time.Second):
		t.Fatal("hnsd still running after stop")
	}
}

func TestStartReportsAMissingHnsd(t *testing.T) {
	p, err := NewHNSProc(filepath.Join(t.TempDir(), "hnsd"), freeUDPAddr(t), freeUDPAddr(t), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Stop)

	// the app starts hnsd from the loop that reads this channel
	failed := make(chan error)
	p.Start(failed)
	select {
	case err := <-failed:
		if !os.IsNotExist(errors.Unwrap(err)) && !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("err = %v, want not exist", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no error for a missing hnsd")
	}
}
