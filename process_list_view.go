package main

import (
	"crypto/sha256"
	"encoding/hex"

	"openend/internal/process"
)

type ProcessListRow struct {
	process.Info
	IconID            string `json:"iconId,omitempty"`
	ApplicationIconID string `json:"applicationIconId,omitempty"`
}

type ProcessListView struct {
	Rows  []ProcessListRow  `json:"rows"`
	Icons map[string]string `json:"icons"`
}

// GetProcessListWithIcons sends each image once, or just its ID when the
// current WebView already has it. Process rows use the shared scan snapshot.
func (a *App) GetProcessListWithIcons(knownIcons []string) (ProcessListView, error) {
	rows, err := a.GetProcessList()
	if err != nil {
		return ProcessListView{}, err
	}
	return compactProcessList(rows, knownIcons), nil
}

func compactProcessList(rows []process.Info, knownIcons []string) ProcessListView {
	view := ProcessListView{Rows: make([]ProcessListRow, 0, len(rows)), Icons: make(map[string]string)}
	known := make(map[string]bool, len(knownIcons))
	for _, id := range knownIcons {
		known[id] = true
	}
	idsByImage := make(map[string]string)
	iconID := func(image string) string {
		if image == "" {
			return ""
		}
		if id, ok := idsByImage[image]; ok {
			return id
		}
		hash := sha256.Sum256([]byte(image))
		id := hex.EncodeToString(hash[:])
		idsByImage[image] = id
		if !known[id] {
			view.Icons[id] = image
		}
		return id
	}
	for _, row := range rows {
		icon, appIcon := iconID(row.IconDataURL), iconID(row.ApplicationIconDataURL)
		row.IconDataURL, row.ApplicationIconDataURL = "", ""
		view.Rows = append(view.Rows, ProcessListRow{Info: row, IconID: icon, ApplicationIconID: appIcon})
	}
	return view
}
