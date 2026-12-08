package main

import (
	"testing"

	"openend/internal/process"
)

func TestProcessListViewSendsOnlyUnknownIcons(t *testing.T) {
	rows := []process.Info{
		{PID: 10, IconDataURL: "data:image/png;base64,A", ApplicationIconDataURL: "data:image/png;base64,A"},
		{PID: 20, IconDataURL: "data:image/png;base64,B", ApplicationIconDataURL: "data:image/png;base64,A"},
	}
	first := compactProcessList(rows, nil)
	if len(first.Icons) != 2 || first.Rows[0].IconID != first.Rows[1].ApplicationIconID ||
		first.Rows[0].IconID == first.Rows[1].IconID || first.Rows[0].IconDataURL != "" ||
		first.Icons[first.Rows[1].IconID] != rows[1].IconDataURL || rows[0].IconDataURL == "" {
		t.Fatalf("unexpected first view: %+v", first)
	}
	second := compactProcessList(rows, []string{first.Rows[0].IconID})
	if len(second.Icons) != 1 || second.Icons[first.Rows[0].IconID] != "" || second.Rows[0].IconID != first.Rows[0].IconID {
		t.Fatalf("unexpected repeat view: %+v", second)
	}
}
