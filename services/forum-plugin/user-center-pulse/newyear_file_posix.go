//go:build !windows

package pulse_user_center

import "os"

func privateNewYearFile(_ *os.File, info os.FileInfo) bool {
	return info.Mode().IsRegular() && info.Mode().Perm()&0077 == 0
}
