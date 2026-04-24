package objstore

import (
	"fmt"
	"strings"
)

func validateRelativePath(path string) error {
	if path == "" {
		return fmt.Errorf("objstore: path is empty")
	}
	if strings.HasPrefix(path, "/") {
		return fmt.Errorf("objstore: path must be relative (no leading slash): %q", path)
	}
	for _, seg := range strings.Split(path, "/") {
		if seg == ".." {
			return fmt.Errorf("objstore: path must not contain '..' segment: %q", path)
		}
	}
	return nil
}
