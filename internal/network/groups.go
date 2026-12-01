package network

import (
	"path/filepath"
	"strconv"
	"strings"

	"openend/internal/process"
)

type Group struct {
	Counters
	Key          string     `json:"key"`
	Kind         string     `json:"kind"`
	Name         string     `json:"name"`
	Path         string     `json:"path"`
	IconDataURL  string     `json:"iconDataURL"`
	ProcessCount int        `json:"processCount"`
	Rows         []GroupRow `json:"rows"`
}

// GroupRow contains only the fields used in the expanded network table.
type GroupRow struct {
	Counters
	ID          uint64 `json:"id"`
	PID         int32  `json:"pid"`
	Exited      bool   `json:"exited"`
	Name        string `json:"name"`
	Path        string `json:"path"`
	CommandLine string `json:"commandLine"`
	IconDataURL string `json:"iconDataURL"`
}

type View struct {
	Snapshot
	Groups []Group `json:"groups"`
}

func (m *Monitor) View(query string, expanded []string) View {
	query = strings.ToLower(strings.TrimSpace(query))
	showRows := make(map[string]bool, len(expanded))
	for _, key := range expanded {
		showRows[key] = true
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	view := View{Snapshot: m.summary(), Groups: []Group{}}
	byKey := make(map[string]int)
	matching := make(map[string]bool)
	for _, e := range m.entries {
		if !e.Counters.hasTraffic() {
			continue
		}
		key, kind := groupIdentity(e.Info)
		i, found := byKey[key]
		if !found {
			i = len(view.Groups)
			byKey[key] = i
			view.Groups = append(view.Groups, newGroup(e.Info, key, kind))
		}
		group := &view.Groups[i]
		if group.IconDataURL == "" && kind == "application" {
			group.IconDataURL = applicationIcon(e.Info)
		}
		group.ProcessCount++
		group.Counters.add(e.Counters)
		if showRows[key] {
			group.Rows = append(group.Rows, GroupRow{
				Counters: e.Counters, ID: e.ID, PID: e.PID, Exited: e.Exited,
				Name: e.Name, Path: e.Path, CommandLine: e.CommandLine, IconDataURL: e.IconDataURL,
			})
		}
		if query != "" && !matching[key] {
			matching[key] = strings.Contains(strings.ToLower(group.Name+" "+group.Path), query) ||
				strings.Contains(strings.ToLower(e.Name+" "+strconv.FormatInt(int64(e.PID), 10)+" "+e.CommandLine), query)
		}
	}
	if query != "" {
		groups := view.Groups[:0]
		for _, group := range view.Groups {
			if matching[group.Key] {
				groups = append(groups, group)
			}
		}
		clear(view.Groups[len(groups):])
		view.Groups = groups
	}
	return view
}

func (c *Counters) add(other Counters) {
	c.DownloadBytes += other.DownloadBytes
	c.UploadBytes += other.UploadBytes
	c.LocalDownloadBytes += other.LocalDownloadBytes
	c.LocalUploadBytes += other.LocalUploadBytes
	c.DownloadRate += other.DownloadRate
	c.UploadRate += other.UploadRate
}

func groupIdentity(info process.Info) (key, kind string) {
	if info.ProjectPath != "" {
		return normalizedGroupPath(info.ProjectPath), "project"
	}
	if info.ApplicationPath != "" {
		return "app:" + normalizedGroupPath(info.ApplicationPath), "application"
	}
	return "", "unknown"
}

func newGroup(info process.Info, key, kind string) Group {
	group := Group{Key: key, Kind: kind, Rows: []GroupRow{}}
	switch kind {
	case "project":
		group.Path, group.Name = info.ProjectPath, info.ProjectName
	case "application":
		group.Path, group.Name = info.ApplicationPath, info.ApplicationName
		group.IconDataURL = applicationIcon(info)
	}
	if group.Path != "" && group.Name == "" {
		group.Name = filepath.Base(group.Path)
	}
	return group
}

func applicationIcon(info process.Info) string {
	if info.ApplicationIconDataURL != "" {
		return info.ApplicationIconDataURL
	}
	if normalizedGroupPath(info.Path) == normalizedGroupPath(info.ApplicationPath) {
		return info.IconDataURL
	}
	return ""
}

func normalizedGroupPath(path string) string {
	return strings.ToLower(strings.TrimSuffix(strings.ReplaceAll(path, "\\", "/"), "/"))
}
