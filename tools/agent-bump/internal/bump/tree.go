package bump

func FilePaths(tree []TreeEntry) []string {
	var paths []string
	for _, e := range tree {
		if !e.Dir {
			paths = append(paths, e.Path)
		}
	}
	return paths
}

func DirHashes(tree []TreeEntry) map[string]string {
	dirs := map[string]string{}
	for _, e := range tree {
		if e.Dir {
			dirs[e.Path] = e.SHA
		}
	}
	return dirs
}

func NeedsPluginManifest(version string, local bool) bool { return version == "" && local }
