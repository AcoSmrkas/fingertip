package proc

import (
	"bufio"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// resolverConfig is for Unbound, the resolver inside hnsd. hnsd denies an
// unknown TLD with an NSEC record that covers the whole root zone, so Unbound
// must not use it to deny other names.
const (
	resolverConfig     = "server:\n  aggressive-nsec: no\n"
	resolverConfigFile = "unbound.conf"
)

type HNSProc struct {
	path           string
	args           []string
	resolverAddr   string
	rootAddr       string
	cmd            *exec.Cmd
	Verbose        bool
	procStarted    bool
	status         chainStatus
	statusInterval time.Duration
	stopPolling    chan struct{}
	retryCount     int
	lastRetry      time.Time
	sync.RWMutex
}

// NewHNSProc prepares an hnsd process. hnsd keeps its chain checkpoint in
// dataDir, which must exist, so that it doesn't sync from scratch every time.
func NewHNSProc(procPath string, rootAddr, recursiveAddr, dataDir string) (*HNSProc, error) {
	configPath := filepath.Join(dataDir, resolverConfigFile)
	if err := os.WriteFile(configPath, []byte(resolverConfig), 0644); err != nil {
		return nil, fmt.Errorf("failed writing resolver config: %v", err)
	}

	args := []string{"--ns-host", rootAddr, "--rs-host", recursiveAddr, "--pool-size", "4",
		"--checkpoint", "--prefix", dataDir, "--rs-config", configPath}

	if !strings.HasSuffix(procPath, processExtension) {
		procPath += processExtension
	}

	p := &HNSProc{
		path:           procPath,
		args:           args,
		resolverAddr:   recursiveAddr,
		rootAddr:       rootAddr,
		Verbose:        true,
		statusInterval: time.Second,
	}

	return p, nil
}

func (h *HNSProc) SetUserAgent(agent string) {
	extra := []string{"--user-agent", agent}
	h.args = append(h.args, extra...)
}

// startProcess starts hnsd and reports on stopErr when it exits. The process is
// known to Stop once this returns. Callers must hold the lock, and may be the
// ones reading stopErr, so it must not be written to from here.
func (h *HNSProc) startProcess(stopErr chan<- error) {
	cmd := exec.Command(h.path, h.args...)
	cmd.SysProcAttr = processAttributes
	h.cmd = cmd

	pipe, err := cmd.StdoutPipe()
	if err == nil {
		cmd.Stderr = cmd.Stdout
		err = cmd.Start()
	}
	if err != nil {
		go func() { stopErr <- err }()
		return
	}

	go h.monitor(cmd, pipe, stopErr)
}

func (h *HNSProc) monitor(cmd *exec.Cmd, pipe io.ReadCloser, stopErr chan<- error) {
	sc := bufio.NewScanner(pipe)
	for sc.Scan() {
		if h.Verbose {
			log.Printf("[INFO] hns: %s", sc.Text())
		}
	}

	if h.Verbose {
		log.Printf("[INFO] hns: closing process %v", sc.Err())
	}

	if err := cmd.Wait(); err != nil {
		stopErr <- fmt.Errorf("process exited %v", err)
		return
	}

	stopErr <- fmt.Errorf("process exited 0")
}

func (h *HNSProc) killProcess() error {
	if h.cmd == nil || h.cmd.Process == nil {
		return nil
	}

	if err := h.cmd.Process.Kill(); err != nil {
		return err
	}

	return nil
}

func (h *HNSProc) Started() bool {
	h.RLock()
	defer h.RUnlock()

	return h.procStarted
}

func (h *HNSProc) SetStarted(s bool) {
	h.Lock()
	defer h.Unlock()

	h.procStarted = s
}

func (h *HNSProc) Retries() int {
	h.RLock()
	defer h.RUnlock()

	return h.retryCount
}

func (h *HNSProc) maybeResetRetries() {
	h.Lock()
	defer h.Unlock()

	if time.Since(h.lastRetry) > 10*time.Minute {
		h.retryCount = 0
		h.lastRetry = time.Time{}
	}
}

func (h *HNSProc) IncrementRetries() {
	h.Lock()
	defer h.Unlock()

	h.retryCount += 1
	h.lastRetry = time.Now()
}

// pollStatus keeps the chain status up to date until stop is closed.
func (h *HNSProc) pollStatus(stop <-chan struct{}) {
	ticker := time.NewTicker(h.statusInterval)
	defer ticker.Stop()

	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
		}

		// keep the last known status if hnsd doesn't answer
		status, err := queryChainStatus(h.rootAddr)
		if err != nil {
			continue
		}

		h.setStatus(status, stop)
		// hnsd is up and answering so we may want
		// to reset retry count
		h.maybeResetRetries()
	}
}

// setStatus records status unless polling stopped while it was being queried.
func (h *HNSProc) setStatus(status chainStatus, stop <-chan struct{}) {
	h.Lock()
	defer h.Unlock()

	select {
	case <-stop:
	default:
		h.status = status
	}
}

func (h *HNSProc) GetHeight() uint64 {
	h.RLock()
	defer h.RUnlock()

	return h.status.height
}

// GetProgress returns how much of the chain is synced, from 0 to 1.
func (h *HNSProc) GetProgress() float64 {
	h.RLock()
	defer h.RUnlock()

	return h.status.progress
}

// Synced reports whether hnsd considers its chain fully synced.
func (h *HNSProc) Synced() bool {
	h.RLock()
	defer h.RUnlock()

	return h.status.synced
}

func (h *HNSProc) Start(stopErr chan<- error) {
	if h.Started() {
		return
	}

	h.Lock()
	defer h.Unlock()

	h.startProcess(stopErr)
	h.stopPolling = make(chan struct{})
	go h.pollStatus(h.stopPolling)
	h.procStarted = true
}

func (h *HNSProc) Stop() {
	h.Lock()
	defer h.Unlock()
	h.killProcess()
	if h.stopPolling != nil {
		close(h.stopPolling)
		h.stopPolling = nil
	}
	h.procStarted = false
	h.status = chainStatus{}
}
