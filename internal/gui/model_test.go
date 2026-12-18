package gui

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/FlashpointProject/FlashpointComponentTools-go/internal/engine"
	"github.com/FlashpointProject/FlashpointComponentTools-go/internal/manifest"
	"github.com/FlashpointProject/FlashpointComponentTools-go/internal/plan"
	"github.com/FlashpointProject/FlashpointComponentTools-go/internal/state"
)

func TestSummaryUsesActionWording(t *testing.T) {
	p := &plan.Plan{
		Install: []*manifest.Component{{ID: "a"}},
		Remove:  []*state.Record{{ID: "b"}, {ID: "c"}},
	}
	if got, _ := summary(p, false); got != "Will install 1 component and remove 2 components" {
		t.Errorf("summary = %q", got)
	}
	if got, _ := summary(&plan.Plan{Remove: []*state.Record{{ID: "old"}}}, true); got != "Will remove 1 obsolete component" {
		t.Errorf("obsolete summary = %q", got)
	}
}

func TestUpToDateRowsHaveNoStatusBadge(t *testing.T) {
	n := &node{Status: plan.UpToDate, Rec: &state.Record{}, Want: true}
	if got := rowBadges(n, nil, false); len(got) != 0 {
		t.Errorf("installed row badges = %v, want none", got)
	}

	n.Want = false
	if got := rowBadges(n, nil, false); len(got) != 1 || got[0].text != "Will be removed" {
		t.Errorf("removal row badges = %v, want only Will be removed", got)
	}
}

func TestCategoryCountsSeparateTotalAndInstalledSize(t *testing.T) {
	n := &node{IsCat: true, Kids: []*node{
		{Comp: &manifest.Component{InstallSize: 100}, Rec: &state.Record{InstallSize: 75}},
		{Comp: &manifest.Component{InstallSize: 200}},
	}}
	leaves, installed, totalSize, installedSize := n.counts()
	if leaves != 2 || installed != 1 || totalSize != 300 || installedSize != 75 {
		t.Errorf("counts = (%d, %d, %d, %d)", leaves, installed, totalSize, installedSize)
	}
}

func TestInstalledSizeAfterComponentChanges(t *testing.T) {
	n := &node{IsCat: true, Kids: []*node{
		{Comp: &manifest.Component{InstallSize: 120}, Rec: &state.Record{InstallSize: 100}, Want: true},
		{Comp: &manifest.Component{InstallSize: 200}, Want: true},
		{Comp: &manifest.Component{InstallSize: 80}, Rec: &state.Record{InstallSize: 50}},
	}}
	m := &model{}
	if got := m.installedSizeAfter(n); got != 300 {
		t.Errorf("installed size after changes = %d, want 300", got)
	}
}

func TestRunRowsPrioritizeActiveWork(t *testing.T) {
	extracting := &runRow{ID: "extracting", St: rsExtracting}
	r := &run{
		rows: []*runRow{
			{ID: "remove", Verb: "Remove", St: rsWaiting},
			{ID: "extracted", St: rsExtracted},
			{ID: "verified", St: rsDownloaded},
			{ID: "waiting", St: rsWaiting},
			{ID: "validating", St: rsDownloading, Done: 100, Total: 100, Size: 100},
			{ID: "retrying", St: rsRetrying},
			{ID: "downloading", St: rsDownloading, Done: 50, Total: 100, Size: 100},
			extracting,
		},
		extracting: extracting,
	}
	var got []string
	for _, row := range r.orderedRows() {
		got = append(got, row.ID)
	}
	want := []string{"extracting", "downloading", "retrying", "validating", "waiting", "verified", "extracted", "remove"}
	if !slices.Equal(got, want) {
		t.Errorf("row order = %v, want %v", got, want)
	}
}

func TestRunTracksExtractionProgress(t *testing.T) {
	row := &runRow{ID: "a", Size: 100, ExtractTotal: 100}
	r := &run{rows: []*runRow{row}, byID: map[string]*runRow{"a": row}}
	r.event(engine.Event{Kind: engine.Extracting, ID: "a"})
	r.event(engine.Event{Kind: engine.ExtractProgress, ID: "a", Done: 40, Total: 100})
	if r.extracting != row || row.ExtractDone != 40 || row.ExtractTotal != 100 || r.fraction() != 0.4 {
		t.Errorf("extraction progress: current %v, %d/%d, fraction %v", r.extracting, row.ExtractDone, row.ExtractTotal, r.fraction())
	}
	r.event(engine.Event{Kind: engine.Extracted, ID: "a"})
	if r.extracting != nil || row.St != rsExtracted || r.fraction() != 1 {
		t.Errorf("extraction complete: current %v, state %d, fraction %v", r.extracting, row.St, r.fraction())
	}
}

func TestRowTextShowsExtractionProgress(t *testing.T) {
	row := &runRow{ID: "a", Size: 100, ExtractTotal: 4 << 20}
	r := &run{rows: []*runRow{row}, byID: map[string]*runRow{"a": row}}
	r.event(engine.Event{Kind: engine.Extracting, ID: "a"})
	r.event(engine.Event{Kind: engine.ExtractProgress, ID: "a", Done: 1 << 20, Total: 4 << 20})
	want := "Extracting " + size(1<<20) + " of " + size(4<<20)
	if got, _ := r.rowText(row); got != want {
		t.Errorf("row text = %q, want %q", got, want)
	}
	row.ExtractTotal = 0
	if got, _ := r.rowText(row); got != "Extracting…" {
		t.Errorf("row text without a total = %q, want %q", got, "Extracting…")
	}
}

func TestRunStatusTotalsExtraction(t *testing.T) {
	a := &runRow{ID: "a", Size: 100, ExtractTotal: 3 << 20}
	b := &runRow{ID: "b", Size: 100, ExtractTotal: 1 << 20}
	r := &run{rows: []*runRow{a, b}, byID: map[string]*runRow{"a": a, "b": b}}
	if got := r.status(); got != "Preparing…" && !strings.HasPrefix(got, "Downloaded") {
		t.Errorf("before extraction, status = %q", got)
	}
	r.event(engine.Event{Kind: engine.Extracting, ID: "a"})
	r.event(engine.Event{Kind: engine.ExtractProgress, ID: "a", Done: 1 << 20, Total: 3 << 20})
	want := "Extracting " + size(1<<20) + " of " + size(4<<20)
	if got := r.status(); got != want || r.fraction() != 0.25 {
		t.Errorf("status = %q (want %q), fraction = %v (want 0.25)", got, want, r.fraction())
	}
	// Between two components nothing is extracting, but the total stays.
	r.event(engine.Event{Kind: engine.Extracted, ID: "a"})
	want = "Extracting " + size(3<<20) + " of " + size(4<<20)
	if got := r.status(); got != want || r.fraction() != 0.75 {
		t.Errorf("between components: status = %q (want %q), fraction = %v (want 0.75)", got, want, r.fraction())
	}
}

func TestOpenLauncherShowsStartingState(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	u := newUI(Options{OpenLauncher: func() error {
		close(started)
		<-release
		return nil
	}}, nil)
	defer u.shutdown()

	u.openLauncher()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("launcher start did not begin")
	}
	if !u.launching || !u.busy || u.quit {
		t.Fatalf("while starting: launching=%v busy=%v quit=%v", u.launching, u.busy, u.quit)
	}

	close(release)
	select {
	case done := <-u.inbox:
		done()
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for launcher completion")
	}
	if u.launching || u.busy || !u.quit {
		t.Errorf("after start: launching=%v busy=%v quit=%v", u.launching, u.busy, u.quit)
	}
}

func TestOpenLauncherReportsStartError(t *testing.T) {
	u := newUI(Options{OpenLauncher: func() error { return errors.New("start failed") }}, nil)
	defer u.shutdown()

	u.openLauncher()
	select {
	case done := <-u.inbox:
		done()
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for launcher error")
	}
	if u.launching || u.busy || u.quit || u.modal == nil || u.modal.title != "Could not start Flashpoint" {
		t.Errorf("after failed start: launching=%v busy=%v quit=%v modal=%v", u.launching, u.busy, u.quit, u.modal)
	}
}
