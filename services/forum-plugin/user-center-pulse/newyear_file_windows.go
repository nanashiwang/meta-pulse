package pulse_user_center

import (
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Windows synthesizes 0444 for every read-only file. Require the producer's
// protected single-user ACL on the opened handle, not those synthetic bits.
func privateNewYearFile(f *os.File, info os.FileInfo) bool {
	if !info.Mode().IsRegular() || info.Mode().Perm()&0200 != 0 {
		return false
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return false
	}
	desc, err := windows.GetSecurityInfo(windows.Handle(f.Fd()), windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return false
	}
	owner, _, err := desc.Owner()
	if err != nil || owner == nil || !(owner.Equals(user.User.Sid) || owner.IsWellKnown(windows.WinBuiltinAdministratorsSid) || owner.IsWellKnown(windows.WinLocalSystemSid)) {
		return false
	}
	acl, _, err := desc.DACL()
	if err != nil || acl == nil || acl.AceCount != 1 {
		return false
	}
	var ace *windows.ACCESS_ALLOWED_ACE
	if windows.GetAce(acl, 0, &ace) != nil || ace == nil || ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE {
		return false
	}
	// SidStart is the first word of the variable-length SID in the Windows ACE.
	return (*windows.SID)(unsafe.Pointer(&ace.SidStart)).Equals(user.User.Sid)
}
