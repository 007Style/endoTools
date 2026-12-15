package tui

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/007Style/endoTools/internal/install"
	"github.com/007Style/endoTools/internal/manifest"
)

// jobItem is one tool and what to do to it: install, upgrade, remove or rollback.
type jobItem struct {
	tool   *manifest.Tool
	action string
}

type jobState int

const (
	jobWaiting jobState = iota
	jobRunning
	jobDone
	jobFailed
	jobSkipped
)

type jobResult struct {
	state jobState
	msg   string // the failing step and cause, or the skip reason
}

// jobRun is a queue of jobs run one after another in a goroutine. The goroutine
// sends evMsg and jobDoneMsg on ch, and a tea.Cmd turns each into a message.
type jobRun struct {
	items   []jobItem
	results []jobResult
	cur     int
	ev      install.Event
	started time.Time
	stop    atomic.Bool // set by Esc: finish the current tool, then stop
	ch      chan tea.Msg
	over    bool
}

type evMsg struct {
	idx int
	ev  install.Event
}

// jobDoneMsg reports one finished item, or, when final is set, the end of the queue.
type jobDoneMsg struct {
	idx   int
	err   error
	final bool
}

// startJobs begins a queue and shows the progress screen.
func (m *Model) startJobs(items []jobItem) tea.Cmd {
	if len(items) == 0 {
		m.note = "nothing to do"
		return nil
	}
	j := &jobRun{items: items, results: make([]jobResult, len(items)), ch: make(chan tea.Msg, 64), started: time.Now()}
	m.jobs = j
	if m.scr != scrJobs {
		m.push(scrJobs)
	}
	b := m.b
	go func() {
		defer close(j.ch)
		for i, it := range items {
			if j.stop.Load() {
				for k := i; k < len(items); k++ {
					j.ch <- jobDoneMsg{idx: k, err: errCancelled}
				}
				break
			}
			var err error
			ctx := context.Background()
			switch it.action {
			case "install", "upgrade":
				err = b.Install(ctx, it.tool, func(ev install.Event) { j.ch <- evMsg{i, ev} })
			case "remove":
				j.ch <- evMsg{i, install.Event{Step: "remove"}}
				err = b.Remove(it.tool)
			case "rollback":
				j.ch <- evMsg{i, install.Event{Step: "rollback"}}
				err = b.Rollback(it.tool)
			}
			j.ch <- jobDoneMsg{idx: i, err: err}
		}
		j.ch <- jobDoneMsg{final: true}
	}()
	return m.waitJob()
}

var errCancelled = fmt.Errorf("cancelled")

// waitJob reads the next message the goroutine sent.
func (m *Model) waitJob() tea.Cmd {
	j := m.jobs
	if j == nil {
		return nil
	}
	ch := j.ch
	return func() tea.Msg {
		if msg, ok := <-ch; ok {
			return msg
		}
		return nil
	}
}

func (m *Model) onEvent(e evMsg) tea.Cmd {
	j := m.jobs
	if j == nil {
		return nil
	}
	j.cur = e.idx
	j.ev = e.ev
	if j.results[e.idx].state == jobWaiting {
		j.results[e.idx].state = jobRunning
	}
	return m.waitJob()
}

func (m *Model) onJobDone(d jobDoneMsg) tea.Cmd {
	j := m.jobs
	if j == nil {
		return nil
	}
	if d.final {
		j.over = true
		m.reload()
		return nil
	}
	r := &j.results[d.idx]
	switch {
	case d.err == nil:
		r.state = jobDone
	case d.err == errCancelled:
		r.state, r.msg = jobSkipped, "cancelled"
	case isSkip(d.err):
		r.state, r.msg = jobSkipped, d.err.Error()
	default:
		r.state, r.msg = jobFailed, d.err.Error()
	}
	return m.waitJob()
}

// counts returns done, failed and skipped.
func (j *jobRun) counts() (done, failed, skipped int) {
	for _, r := range j.results {
		switch r.state {
		case jobDone:
			done++
		case jobFailed:
			failed++
		case jobSkipped:
			skipped++
		}
	}
	return
}

func (m *Model) jobsKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	j := m.jobs
	switch k.String() {
	case "esc", "q":
		if j == nil || j.over {
			m.jobs = nil
			m.pop()
			return m, nil
		}
		j.stop.Store(true)
		m.note = "stopping after the current tool"
	case "enter":
		if j != nil && j.over {
			m.jobs = nil
			m.pop()
		}
	}
	return m, nil
}

// busy reports whether a queue is still running.
func (m *Model) busy() bool { return m.jobs != nil && !m.jobs.over }
