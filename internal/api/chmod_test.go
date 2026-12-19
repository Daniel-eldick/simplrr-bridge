package api

import "os"

func chmodDir(dir string, mode os.FileMode) error { return os.Chmod(dir, mode) }
