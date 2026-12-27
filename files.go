package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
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
func scanSearchDirectory(dir, query string, computeDirectorySizes bool, pluginColumns []pluginColumn, hiddenName func(string) bool, sizeCache *directorySizeCache, options entryLoadOptions) ([]entry, []string, error) {
	// Avoid recursively measuring every subdirectory at every search depth.
	// Only matching directory rows need a displayed size.
	options.directorySizes = false
	options.pluginColumns = nil
	entries, err := readEntries(dir, options)
	if err != nil {
		return nil, nil, err
	}
	var matches []entry
	var children []string
	for _, item := range entries {
		if item.isParent || item.isReturn || item.err != "" || hiddenName(item.name) {
			continue
		}
		if item.isDir && !item.isSymlink {
			children = append(children, item.path)
		}
		if len(filterEntries([]entry{item}, query)) > 0 {
			if item.isDir && computeDirectorySizes {
				var sizeErr error
				item.size, sizeErr = sizeCache.size(item.path)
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
	return readEntries(dir, entryLoadOptions{parent: true, stat: true, creation: true, rights: true, owner: true, directorySizes: computeDirectorySizes, pluginColumns: pluginColumns})
}

func fullEntryLoadOptions(columns []columnID, mode sortMode, useCreationTime bool, pluginColumns []pluginColumn) entryLoadOptions {
	options := entryLoadOptions{parent: true, stat: true, pluginColumns: pluginColumns}
	options.directorySizes = containsColumn(columns, columnSize)
	options.rights = containsColumn(columns, columnRights)
	options.owner = containsColumn(columns, columnOwner)
	options.creation = containsColumn(columns, columnCreation)
	if mode == sortByModified && useCreationTime {
		options.creation = true
	}
	return options
}

type entryLoadOptions struct {
	parent, stat, creation, rights, owner, directorySizes bool
	pluginColumns                                         []pluginColumn
	ignored                                               map[string]bool
	sizeCache                                             *directorySizeCache
}

func readEntries(dir string, options entryLoadOptions) ([]entry, error) {
	items, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	entries := make([]entry, 0, len(items)+1)
	var git *gitInfo
	if pluginNeedsGitStatus(options.pluginColumns) {
		git = newGitInfo(dir)
	}
	if options.parent {
		absoluteDir, absErr := filepath.Abs(dir)
		parent := filepath.Dir(absoluteDir)
		if absErr == nil && parent != absoluteDir {
			parentEntry := entry{name: "..", path: parent, isDir: true, isParent: true}
			if info, infoErr := os.Stat(parent); infoErr == nil {
				parentEntry.modTime = info.ModTime()
				if options.creation {
					parentEntry.creationTime, parentEntry.hasCreationTime = fileCreationTime(parent)
				}
				if options.rights {
					parentEntry.rights = fileRights(parent, info.Mode())
				}
				if options.owner {
					parentEntry.owner = fileOwner(info)
				}
			} else {
				parentEntry.err = infoErr.Error()
			}
			entries = append(entries, parentEntry)
		}
	}

	for _, item := range items {
		name := item.Name()
		if options.ignored[name] {
			continue
		}
		current := entry{name: name, isDir: item.IsDir(), isSymlink: item.Type()&os.ModeSymlink != 0}
		if !options.stat && !current.isSymlink {
			entries = append(entries, current)
			continue
		}
		path := filepath.Join(dir, name)
		current.path = path
		var info os.FileInfo
		if options.stat {
			var infoErr error
			info, infoErr = item.Info()
			if infoErr != nil {
				current.err = infoErr.Error()
				entries = append(entries, current)
				continue
			}
			current.isDir = info.IsDir()
			current.isSymlink = info.Mode()&os.ModeSymlink != 0
		}
		if current.isSymlink {
			current.symlinkTarget, _ = os.Readlink(path)
			targetInfo, targetErr := os.Stat(path)
			if targetErr != nil {
				current.err = targetErr.Error()
			} else {
				current.isDir = targetInfo.IsDir()
			}
		}
		if !options.stat {
			entries = append(entries, current)
			continue
		}
		current.modTime = info.ModTime()
		if options.creation {
			current.creationTime, current.hasCreationTime = fileCreationTime(path)
		}
		if options.rights {
			current.rights = fileRights(path, info.Mode())
		}
		if options.owner {
			current.owner = fileOwner(info)
		}
		if current.isSymlink {
			current.size = info.Size()
		} else if current.isDir && options.directorySizes {
			var infoErr error
			current.size, infoErr = options.sizeCache.size(path)
			if infoErr != nil {
				current.err = infoErr.Error()
			}
		} else if !current.isDir {
			current.size = info.Size()
		}
		entries = append(entries, current)
	}

	if len(options.pluginColumns) > 0 {
		applyPluginValues(entries, options.pluginColumns, git, dir)
	}

	return entries, nil
}

// A session keeps one cache until a recount replaces it. Directory loads and
// recursive searches can run at the same time and share completed totals.
type directorySizeCache struct {
	mu    sync.Mutex
	sizes map[string]int64
}

func (cache *directorySizeCache) size(root string) (int64, error) {
	var sizes map[string]int64
	if cache != nil {
		cache.mu.Lock()
		defer cache.mu.Unlock()
		if cache.sizes == nil {
			cache.sizes = make(map[string]int64)
		}
		sizes = cache.sizes
		if size, ok := sizes[root]; ok {
			return size, nil
		}
	}
	info, err := os.Lstat(root)
	if err != nil {
		return 0, fmt.Errorf("scan directory: %w", err)
	}
	if !info.IsDir() {
		return 0, nil
	}
	total, err := directorySize(root, sizes)
	if err != nil {
		return total, fmt.Errorf("scan directory: %w", err)
	}
	return total, nil
}

// Each successful subtree is saved as its recursion unwinds. Pass a nil map
// for one-off listings that do not need to keep directory totals.
func directorySize(root string, sizes map[string]int64) (int64, error) {
	if size, ok := sizes[root]; ok {
		return size, nil
	}
	items, err := os.ReadDir(root)
	if err != nil {
		return 0, err
	}
	var total int64
	for _, item := range items {
		if item.IsDir() {
			size, err := directorySize(filepath.Join(root, item.Name()), sizes)
			total += size
			if err != nil {
				return total, err
			}
		} else if item.Type().IsRegular() {
			info, err := item.Info()
			if err != nil {
				return total, err
			}
			if info.Mode().IsRegular() {
				total += info.Size()
			}
		}
	}
	if sizes != nil {
		sizes[root] = total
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
