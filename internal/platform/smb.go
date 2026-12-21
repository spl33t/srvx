package platform

import "os"

// SMBWriter writes a Windows path relative to the root of C$.
type SMBWriter func(string, []byte, os.FileMode) error
