//go:build !windows
// +build !windows

package upgrade

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/anyshake/observer/pkg/semver"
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

	// Check for write permission
	dir := filepath.Dir(u.currentExePath)
	probe, err := os.CreateTemp(dir, ".upgrade-perm-*")
	if err != nil {
		return err
	}
	probe.Close()
	_ = os.Remove(probe.Name())

	ts := time.Now().UTC().Format("20060102150405")
	tmp := fmt.Sprintf("%s.%s.new", u.currentExePath, ts)
	old := fmt.Sprintf("%s.%s", u.currentExePath, ts)

	st, _ := os.Stat(u.currentExePath)
	mode := os.FileMode(0755)
	if st != nil {
		mode = st.Mode().Perm()
	}

	dst, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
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

	if err := os.Rename(u.currentExePath, old); err != nil {
		_ = os.Remove(tmp)
		return err
	}

	if err := os.Rename(tmp, u.currentExePath); err != nil {
		_ = os.Rename(old, u.currentExePath)
		_ = os.Remove(tmp)
		return err
	}

	u.appliedVer = version
	return nil
}
