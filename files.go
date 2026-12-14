package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/djherbis/times"
)

type sortMode string

const (
	sortByName     sortMode = "name"
	sortByModified sortMode = "modified"
	sortByType     sortMode = "type"
	sortBySize     sortMode = "size"
)

type entry struct {
	name            string
	path            string
	size            int64
	modTime         time.Time
	creationTime    time.Time
	hasCreationTime bool
	isDir           bool
	isParent        bool
	isReturn        bool
	isSymlink       bool
	symlinkTarget   string
	isSearchHeader  bool
	searchDepth     int
	rights          string
	owner           string
	pluginValues    map[columnID]string
	err             string
}

func parseSortMode(value string) (sortMode, bool) {
	mode := sortMode(strings.ToLower(value))
	switch mode {
	case sortByName, sortByModified, sortByType, sortBySize:
		return mode, true
	default:
		return "", false
	}
}

func filterEntries(entries []entry, query string) []entry {
	filtered := make([]entry, 0, len(entries))
	lowerQuery := strings.ToLower(query)
	useGlob := strings.ContainsAny(query, "*?[")
	for _, item := range entries {
		name := strings.ToLower(item.name)
		if useGlob {
			matched, err := filepath.Match(lowerQuery, name)
			if err != nil || !matched {
				continue
			}
		} else if !strings.Contains(name, lowerQuery) {
			continue
		}
		filtered = append(filtered, item)
	}
	return filtered
}

// scanSearchDirectory loads one directory for a recursive search. It returns
// matching entries and child directories separately so the UI can show each
// directory's results as soon as that directory has been scanned.
func scanSearchDirectory(dir, query string, computeDirectorySizes bool, pluginColumns []pluginColumn, ignored map[string]bool) ([]entry, []string, error) {
	// Avoid recursively measuring every subdirectory at every search depth.
	// Only matching directory rows need a displayed size.
	entries, err := loadEntries(dir, false, nil)
	if err != nil {
		return nil, nil, err
	}
	var matches []entry
	var children []string
	for _, item := range entries {
		if item.isParent || item.isReturn || item.err != "" {
			continue
		}
		if item.isDir && !item.isSymlink && !ignored[item.name] {
			children = append(children, item.path)
		}
		if ignored[item.name] {
			continue
		}
		if len(filterEntries([]entry{item}, query)) > 0 {
			if item.isDir && computeDirectorySizes {
				var sizeErr error
				item.size, sizeErr = directorySize(item.path)
				if sizeErr != nil {
					item.err = sizeErr.Error()
				}
			}
			matches = append(matches, item)
		}
	}
	if len(matches) > 0 && len(pluginColumns) > 0 {
		var git *gitInfo
		if pluginNeedsGitStatus(pluginColumns) {
			git = newGitInfo(dir)
		}
		applyPluginValues(matches, pluginColumns, git, dir)
	}
	return matches, children, nil
}

func loadEntries(dir string, computeDirectorySizes bool, pluginColumns []pluginColumn) ([]entry, error) {
	items, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	entries := make([]entry, 0, len(items)+1)
	var git *gitInfo
	if pluginNeedsGitStatus(pluginColumns) {
		git = newGitInfo(dir)
	}
	absoluteDir, absErr := filepath.Abs(dir)
	parent := filepath.Dir(absoluteDir)
	if absErr == nil && parent != absoluteDir {
		parentEntry := entry{name: "..", path: parent, isDir: true, isParent: true}
		if info, infoErr := os.Stat(parent); infoErr == nil {
			parentEntry.modTime = info.ModTime()
			parentEntry.creationTime, parentEntry.hasCreationTime = fileCreationTime(parent)
			parentEntry.rights = fileRights(parent, info.Mode())
			parentEntry.owner = fileOwner(info)
		} else {
			parentEntry.err = infoErr.Error()
		}
		entries = append(entries, parentEntry)
	}

	for _, item := range items {
		path := filepath.Join(dir, item.Name())
		info, infoErr := item.Info()
		current := entry{name: item.Name(), path: path, isSymlink: item.Type()&os.ModeSymlink != 0}
		if infoErr != nil {
			current.err = infoErr.Error()
			entries = append(entries, current)
			continue
		}

		current.isSymlink = current.isSymlink || info.Mode()&os.ModeSymlink != 0
		if current.isSymlink {
			current.symlinkTarget, _ = os.Readlink(path)
		}
		current.modTime = info.ModTime()
		current.creationTime, current.hasCreationTime = fileCreationTime(path)
		current.isDir = info.IsDir()
		if current.isSymlink {
			targetInfo, targetErr := os.Stat(path)
			if targetErr != nil {
				current.err = targetErr.Error()
			} else {
				current.isDir = targetInfo.IsDir()
			}
		}
		current.rights = fileRights(path, info.Mode())
		current.owner = fileOwner(info)
		if current.isSymlink {
			current.size = info.Size()
		} else if current.isDir && computeDirectorySizes {
			current.size, infoErr = directorySize(path)
		} else if !current.isDir {
			current.size = info.Size()
		}
		if infoErr != nil {
			current.err = infoErr.Error()
		}
		entries = append(entries, current)
	}

	applyPluginValues(entries, pluginColumns, git, dir)

	return entries, nil
}

func directorySize(root string) (int64, error) {
	var total int64
	err := filepath.WalkDir(root, func(path string, item os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == root || item.IsDir() {
			return nil
		}
		info, err := item.Info()
		if err != nil {
			return err
		}
		if info.Mode().IsRegular() {
			total += info.Size()
		}
		return nil
	})
	if err != nil {
		return total, fmt.Errorf("scan directory: %w", err)
	}
	return total, nil
}

func sortEntries(entries []entry, mode sortMode, reverse bool) {
	sortEntriesWithDateSource(entries, mode, reverse, false)
}

func sortEntriesWithDateSource(entries []entry, mode sortMode, reverse, useCreationTime bool) {
	sort.SliceStable(entries, func(i, j int) bool {
		left, right := entries[i], entries[j]
		if left.isReturn != right.isReturn {
			return left.isReturn
		}
		if left.isParent != right.isParent {
			return left.isParent
		}
		if mode == sortByModified {
			return dateEntryLess(left, right, reverse, useCreationTime)
		}

		var less bool
		switch mode {
		case sortByType:
			leftExt, rightExt := strings.ToLower(fileExtension(left.name)), strings.ToLower(fileExtension(right.name))
			if leftExt == rightExt {
				less = strings.ToLower(left.name) < strings.ToLower(right.name)
			} else {
				less = leftExt < rightExt
			}
		case sortBySize:
			less = left.size > right.size
		default:
			less = strings.ToLower(left.name) < strings.ToLower(right.name)
		}
		if reverse {
			return !less && !entriesEqual(left, right, mode)
		}
		return less
	})
}

func dateEntryLess(left, right entry, reverse, useCreationTime bool) bool {
	leftDate, leftAvailable := entryDate(left, useCreationTime)
	rightDate, rightAvailable := entryDate(right, useCreationTime)
	if leftAvailable != rightAvailable {
		return leftAvailable
	}
	if !leftAvailable || leftDate.Equal(rightDate) {
		return false
	}
	if reverse {
		return leftDate.Before(rightDate)
	}
	return leftDate.After(rightDate)
}

func entryDate(item entry, useCreationTime bool) (time.Time, bool) {
	if useCreationTime {
		return item.creationTime, item.hasCreationTime
	}
	return item.modTime, !item.modTime.IsZero()
}

func fileCreationTime(path string) (time.Time, bool) {
	fileTimes, err := times.Lstat(path)
	if err != nil || !fileTimes.HasBirthTime() {
		return time.Time{}, false
	}
	return fileTimes.BirthTime(), true
}

func entriesEqual(left, right entry, mode sortMode) bool {
	switch mode {
	case sortByModified:
		return left.modTime.Equal(right.modTime)
	case sortByType:
		return strings.EqualFold(fileExtension(left.name), fileExtension(right.name)) &&
			strings.EqualFold(left.name, right.name)
	case sortBySize:
		return left.size == right.size
	default:
		return strings.EqualFold(left.name, right.name)
	}
}

func fileExtension(name string) string {
	extension := filepath.Ext(name)
	if extension == name {
		return ""
	}
	return extension
}

func formatSize(size int64) string {
	const unit = 1024
	if size < unit {
		return fmt.Sprintf("%d  B", size)
	}
	value := float64(size)
	units := []string{"KB", "MB", "GB", "TB", "PB", "EB"}
	for _, suffix := range units {
		value /= unit
		if value < unit || suffix == units[len(units)-1] {
			return fmt.Sprintf("%.1f %s", value, suffix)
		}
	}
	return fmt.Sprintf("%.1f EB", value)
}
