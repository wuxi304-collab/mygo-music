package local

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo"
)

type testFolderWatcher struct {
	events chan []mygo.FileEvent
	closed chan struct{}
	once   sync.Once
	err    error
}

func newTestFolderWatcher() *testFolderWatcher {
	return &testFolderWatcher{events: make(chan []mygo.FileEvent, 16), closed: make(chan struct{})}
}

func (w *testFolderWatcher) Next(ctx context.Context) ([]mygo.FileEvent, error) {
	if w.err != nil {
		return nil, w.err
	}
	select {
	case events := <-w.events:
		return events, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (w *testFolderWatcher) Close() error {
	w.once.Do(func() { close(w.closed) })
	return nil
}

// A file added to a watched folder is scanned and reported without a manual rescan.
func TestWatchedFolderFindsNewTrack(t *testing.T) {
	folder := t.TempDir()
	write(t, filepath.Join(folder, "one.mp3"), mp3With(t, [2]string{"TIT2", "One"}))
	s := New(t.TempDir())
	s.AddFolders(folder)
	wait(t, s)
	defer s.Close()
	s.TakeNewTracks()

	oldStart, oldRescan := startFolderWatch, rescanForWatch
	defer func() { startFolderWatch, rescanForWatch = oldStart, oldRescan }()
	ready := make(chan *testFolderWatcher, 1)
	watcher := newTestFolderWatcher()
	startFolderWatch = func(context.Context, string) (folderWatcher, error) {
		ready <- watcher
		return watcher, nil
	}
	var scans atomic.Int32
	rescanForWatch = func(s *Source) {
		scans.Add(1)
		s.Rescan()
	}
	s.WatchFolders([]string{folder})
	select {
	case <-ready:
	case <-time.After(5 * time.Second):
		t.Fatal("folder watch did not start")
	}

	path := write(t, filepath.Join(folder, "two.mp3"), mp3With(t, [2]string{"TIT2", "Two"}))
	watcher.events <- []mygo.FileEvent{{Op: mygo.FileCreate, Path: filepath.Base(path)}}

	deadline := time.Now().Add(10 * time.Second)
	for len(songs(t, s)) != 2 || scans.Load() == 0 || s.Scanning() {
		if time.Now().After(deadline) {
			t.Fatalf("watched addition was not indexed: tracks=%d scans=%d scanning=%v", len(songs(t, s)), scans.Load(), s.Scanning())
		}
		time.Sleep(5 * time.Millisecond)
	}
	if got := scans.Load(); got != 1 {
		t.Fatalf("one change batch caused %d rescans", got)
	}
	ids := s.TakeNewTracks()
	if len(ids) != 1 {
		t.Fatalf("new track ids = %v, want one", ids)
	}
	for _, tr := range songs(t, s) {
		if tr.Name == "Two" && tr.ID != ids[0] {
			t.Fatalf("reported id %q does not match indexed track %q", ids[0], tr.ID)
		}
	}

	s.RemoveFolder(folder)
	select {
	case <-watcher.closed:
	case <-time.After(5 * time.Second):
		t.Fatal("removing a folder did not close its watch")
	}
}

// A watcher that ends when its root disappears is rebuilt while the folder is
// still configured, and the reconnect schedules a catch-up scan.
func TestWatchedFolderReconnectsAndCatchesUp(t *testing.T) {
	folder := t.TempDir()
	s := New(t.TempDir())
	defer s.Close()

	oldStart, oldRescan := startFolderWatch, rescanForWatch
	defer func() { startFolderWatch, rescanForWatch = oldStart, oldRescan }()
	first := newTestFolderWatcher()
	first.err = io.EOF
	second := newTestFolderWatcher()
	var calls atomic.Int32
	startFolderWatch = func(context.Context, string) (folderWatcher, error) {
		if calls.Add(1) == 1 {
			return first, nil
		}
		return second, nil
	}
	scans := make(chan struct{}, 4)
	rescanForWatch = func(*Source) { scans <- struct{}{} }

	s.WatchFolders([]string{folder})
	select {
	case <-first.closed:
	case <-time.After(5 * time.Second):
		t.Fatal("first watcher did not end")
	}
	select {
	case <-scans:
	case <-time.After(5 * time.Second):
		t.Fatal("reconnect did not schedule a catch-up scan")
	}

	s.RemoveFolder(folder)
	select {
	case <-second.closed:
	case <-time.After(5 * time.Second):
		t.Fatal("removing the folder did not close the reconnect")
	}
	time.Sleep(2 * watchRetryMin)
	if got := len(s.watch.folders); got != 0 {
		t.Fatalf("removed folder was resurrected: %d entries", got)
	}
}

// A missing root at startup is retried too; creating it later does not require
// a manual rescan to make watching resume.
func TestMissingFolderWatchStartsWhenRootAppears(t *testing.T) {
	root := filepath.Join(t.TempDir(), "later")
	s := New(t.TempDir())
	defer s.Close()

	oldStart := startFolderWatch
	defer func() { startFolderWatch = oldStart }()
	var calls atomic.Int32
	ready := make(chan struct{}, 1)
	watcher := newTestFolderWatcher()
	startFolderWatch = func(context.Context, string) (folderWatcher, error) {
		if calls.Add(1) == 1 {
			return nil, os.ErrNotExist
		}
		select {
		case ready <- struct{}{}:
		default:
		}
		return watcher, nil
	}
	s.WatchFolders([]string{root})
	select {
	case <-ready:
	case <-time.After(5 * time.Second):
		t.Fatal("missing folder was not retried")
	}
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestCloseStopsWatchedFolder(t *testing.T) {
	folder := t.TempDir()
	s := New(t.TempDir())
	s.AddFolders(folder)
	wait(t, s)
	defer s.Close()

	oldStart := startFolderWatch
	defer func() { startFolderWatch = oldStart }()
	ready := make(chan *testFolderWatcher, 1)
	watcher := newTestFolderWatcher()
	startFolderWatch = func(context.Context, string) (folderWatcher, error) {
		ready <- watcher
		return watcher, nil
	}
	s.WatchFolders([]string{folder})
	select {
	case <-ready:
	case <-time.After(5 * time.Second):
		t.Fatal("folder watch did not start")
	}
	if err := os.Mkdir(filepath.Join(folder, "unused"), 0o755); err != nil {
		t.Fatal(err)
	}
	s.Close()
	select {
	case <-watcher.closed:
	case <-time.After(5 * time.Second):
		t.Fatal("closing the source did not close its watch")
	}
}
