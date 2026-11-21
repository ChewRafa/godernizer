// SPDX-License-Identifier: GPL-3.0-or-later

package updater

type release struct {
	Version string        `json:"version"`
	Stable  bool          `json:"stable"`
	Files   []releaseFile `json:"files"`
}

type releaseFile struct {
	Filename string `json:"filename"`
	OS       string `json:"os"`
	Arch     string `json:"arch"`
	Version  string `json:"version"`
	SHA256   string `json:"sha256"`
	Size     int64  `json:"size"`
	Kind     string `json:"kind"`
}

type releaseInfo struct {
	Version  string
	Filename string
	SHA256   string
	Size     int64
}

func selectRelease(releases []release, osName, arch, want string) (releaseInfo, bool) {
	for _, rel := range releases {
		if want == "" && !rel.Stable {
			continue
		}
		if want != "" && rel.Version != want {
			continue
		}
		for _, file := range rel.Files {
			if file.OS != osName || file.Arch != arch || file.Kind != "archive" {
				continue
			}
			return releaseInfo{
				Version:  rel.Version,
				Filename: file.Filename,
				SHA256:   file.SHA256,
				Size:     file.Size,
			}, true
		}
	}
	return releaseInfo{}, false
}
