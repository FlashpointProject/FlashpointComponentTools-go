package gui

import (
	"testing"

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
