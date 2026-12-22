package deploy

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"fmt"
	"math"
)

// maxArchive mirrors the platform's default, so that a project over it is
// refused before anything is uploaded.
const maxArchive = 50 << 20

// checkArchiveSize names the largest file and says what to change. The same
// project is refused every time, so it does not suggest trying again.
func checkArchiveSize(archive []byte, limit int) error {
	if len(archive) <= limit {
		return nil
	}
	largest := ""
	if gz, err := gzip.NewReader(bytes.NewReader(archive)); err == nil {
		var size int64
		var name string
		for tr := tar.NewReader(gz); ; {
			h, err := tr.Next()
			if err != nil {
				break
			}
			if h.Size > size {
				name, size = h.Name, h.Size
			}
		}
		if name != "" {
			largest = fmt.Sprintf(" The largest file is %q (%.1f MB unpacked).", name, float64(size)/(1<<20))
		}
	}
	return fmt.Errorf("the project is %.1f MB when packed, and the limit is %d MB.%s Leave out what the app does not need, such as build output, or move large files to a storage bucket", math.Ceil(float64(len(archive))/(1<<20)*10)/10, limit>>20, largest)
}
