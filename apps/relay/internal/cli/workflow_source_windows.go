package cli

import "os"

func openUploadSource(path string) (*os.File, error) { return os.Open(path) }
