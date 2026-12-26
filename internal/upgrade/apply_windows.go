package upgrade

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/anyshake/observer/pkg/semver"
	"golang.org/x/sys/windows"
)

func (u *Helper) ApplyUpgrade(version *semver.Version, release []byte) error {
	return u.applyUpgradeFromReader(version, bytes.NewReader(release))
}

func (u *Helper) ApplyUpgradeFile(version *semver.Version, releasePath string) error {
	src, err := os.Open(releasePath)
	if err != nil {
		return err
	}
	defer src.Close()
	return u.applyUpgradeFromReader(version, src)
}

func (u *Helper) applyUpgradeFromReader(version *semver.Version, release io.Reader) error {
	executableFilesMu.Lock()
	defer executableFilesMu.Unlock()
	u.mu.Lock()
	defer u.mu.Unlock()

	if version == nil {
		return fmt.Errorf("version is nil")
	}
	if u.appliedVer != nil {
		if version.Equal(u.appliedVer) {
			return nil
		}
	}

	sysTime := time.Now().UTC().Format("20060102150405")
	basename := strings.TrimSuffix(u.currentExePath, filepath.Ext(u.currentExePath))
	tmp := fmt.Sprintf("%s.%s.new", basename, sysTime)
	old := fmt.Sprintf("%s.%s.exe", basename, sysTime)

	dst, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(dst, release); err != nil {
		_ = dst.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := dst.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}

	// exe -> old
	if err := windows.MoveFileEx(
		windows.StringToUTF16Ptr(u.currentExePath),
		windows.StringToUTF16Ptr(old),
		windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH,
	); err != nil {
		_ = os.Remove(tmp)
		return err
	}

	// tmp -> exe
	if err := windows.MoveFileEx(
		windows.StringToUTF16Ptr(tmp),
		windows.StringToUTF16Ptr(u.currentExePath),
		windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH,
	); err != nil {
		_ = windows.MoveFileEx(
			windows.StringToUTF16Ptr(old),
			windows.StringToUTF16Ptr(u.currentExePath),
			windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH,
		)
		return err
	}

	u.appliedVer = version
	return nil
}
