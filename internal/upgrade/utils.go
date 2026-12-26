package upgrade

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"net/http"
	"os"
	"path"
	"strings"
	"text/template"

	"github.com/anyshake/observer/pkg/semver"
	"github.com/samber/lo"
)

func (h *Helper) unmarshallKvPair(metadata, sep string, v *map[string]any) error {
	if v == nil {
		return errors.New("nil map provided")
	}
	if *v == nil {
		*v = make(map[string]any)
	}

	pairs := strings.Split(metadata, sep)
	if len(pairs) == 0 {
		return nil
	}

	for _, pair := range pairs {
		kv := strings.SplitN(pair, "=", 2)
		if len(kv) != 2 {
			continue
		}
		key := kv[0]
		value := kv[1]
		(*v)[key] = value
	}

	return nil
}

func (h *Helper) buildReleaseUrl(ver *semver.Version, toolchain string, digest bool) (string, error) {
	tpl, err := template.New("url").Parse(h.releaseFetchUrl)
	if err != nil {
		return "", err
	}

	var buf bytes.Buffer
	err = tpl.Execute(&buf, map[string]string{
		"Version":       ver.String(),
		"ToolchainName": toolchain,
		"Extension":     lo.Ternary(digest, "dgst", "zip"),
	})
	if err != nil {
		return "", err
	}

	return buf.String(), nil
}

func (h *Helper) fetchDataFromUrl(ctx context.Context, url string) ([]byte, error) {
	return h.fetchDataFromUrlWithProgress(ctx, url, nil)
}

func (h *Helper) fetchDataFromUrlWithProgress(ctx context.Context, url string, progress func(read, total int64)) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("failed to fetch url %s: status %s", url, resp.Status)
	}

	if progress == nil || resp.ContentLength <= 0 {
		return io.ReadAll(resp.Body)
	}

	var data bytes.Buffer
	buf := make([]byte, 32*1024)
	var read int64
	for {
		n, err := resp.Body.Read(buf)
		if n > 0 {
			_, _ = data.Write(buf[:n])
			read += int64(n)
			progress(read, resp.ContentLength)
		}
		if err == io.EOF {
			return data.Bytes(), nil
		}
		if err != nil {
			return nil, err
		}
	}
}

func (h *Helper) verifyChecksum(data []byte, expect map[string]any) error {
	// mandatory verification algorithm: SHA-256
	if _, ok := expect["SHA2-256"]; !ok {
		return errors.New("SHA2-256 checksum missing")
	}

	algos := map[string]func([]byte) []byte{
		"MD5": func(b []byte) []byte {
			h := md5.Sum(b)
			return h[:]
		},
		"SHA1": func(b []byte) []byte {
			h := sha1.Sum(b)
			return h[:]
		},
		"SHA2-256": func(b []byte) []byte {
			h := sha256.Sum256(b)
			return h[:]
		},
		"SHA2-512": func(b []byte) []byte {
			h := sha512.Sum512(b)
			return h[:]
		},
	}

	for name, algo := range algos {
		exp, ok := expect[name]
		if !ok {
			continue
		}
		actual := hex.EncodeToString(algo(data))
		expVal, ok := exp.(string)
		if !ok {
			return fmt.Errorf("invalid expected %s checksum format", name)
		}
		if !strings.EqualFold(actual, expVal) {
			return fmt.Errorf("integrity check failed: at %s checksum, expect %s got %s", name, expVal, actual)
		}
	}

	return nil
}

func (h *Helper) extractExecutableFromZip(archive []byte, fileName string) ([]byte, error) {
	r, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return nil, err
	}

	for _, f := range r.File {
		name := path.Base(f.Name)
		if name != fileName {
			continue
		}

		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		defer rc.Close()

		return io.ReadAll(rc)
	}

	return nil, fmt.Errorf("file %s not found in zip", fileName)
}

func (h *Helper) fetchToTempFileWithProgress(ctx context.Context, url string, progress func(read, total int64)) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("failed to fetch url %s: status %s", url, resp.Status)
	}

	tempFile, err := os.CreateTemp("", "anyshake-upgrade-*.zip")
	if err != nil {
		return "", err
	}
	tempPath := tempFile.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = tempFile.Close()
			_ = os.Remove(tempPath)
		}
	}()

	buf := make([]byte, 32*1024)
	var read int64
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, writeErr := tempFile.Write(buf[:n]); writeErr != nil {
				return "", writeErr
			}
			read += int64(n)
			if progress != nil && resp.ContentLength > 0 {
				progress(read, resp.ContentLength)
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return "", readErr
		}
	}

	if err := tempFile.Close(); err != nil {
		return "", err
	}
	cleanup = false
	return tempPath, nil
}

func (h *Helper) extractAndVerifyExecutableFromZipFile(archivePath, fileName string, expect map[string]any) (string, error) {
	reader, err := zip.OpenReader(archivePath)
	if err != nil {
		return "", err
	}
	defer reader.Close()

	var target *zip.File
	for _, f := range reader.File {
		if path.Base(f.Name) == fileName {
			target = f
			break
		}
	}
	if target == nil {
		return "", fmt.Errorf("file %s not found in zip", fileName)
	}

	if _, ok := expect["SHA2-256"]; !ok {
		return "", errors.New("SHA2-256 checksum missing")
	}

	hashConstructors := map[string]func() hash.Hash{
		"MD5":      md5.New,
		"SHA1":     sha1.New,
		"SHA2-256": sha256.New,
		"SHA2-512": sha512.New,
	}

	expectedHashes := make(map[string]string)
	activeHashes := make(map[string]hash.Hash)
	for name, ctor := range hashConstructors {
		exp, ok := expect[name]
		if !ok {
			continue
		}
		expVal, ok := exp.(string)
		if !ok {
			return "", fmt.Errorf("invalid expected %s checksum format", name)
		}
		expectedHashes[name] = expVal
		activeHashes[name] = ctor()
	}

	rc, err := target.Open()
	if err != nil {
		return "", err
	}

	outFile, err := os.CreateTemp("", "anyshake-upgrade-bin-*")
	if err != nil {
		_ = rc.Close()
		return "", err
	}
	outPath := outFile.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = outFile.Close()
			_ = os.Remove(outPath)
		}
	}()

	writers := make([]io.Writer, 0, len(activeHashes)+1)
	writers = append(writers, outFile)
	for _, hw := range activeHashes {
		writers = append(writers, hw)
	}

	_, copyErr := io.Copy(io.MultiWriter(writers...), rc)
	closeRcErr := rc.Close()
	closeOutErr := outFile.Close()
	if copyErr != nil {
		return "", copyErr
	}
	if closeRcErr != nil {
		return "", closeRcErr
	}
	if closeOutErr != nil {
		return "", closeOutErr
	}

	for name, expVal := range expectedHashes {
		actual := hex.EncodeToString(activeHashes[name].Sum(nil))
		if !strings.EqualFold(actual, expVal) {
			return "", fmt.Errorf("integrity check failed: at %s checksum, expect %s got %s", name, expVal, actual)
		}
	}

	cleanup = false
	return outPath, nil
}

func (u *Helper) isEligibleForUpdate(latestVer, requiredVer *semver.Version) bool {
	eligible, _ := u.updateStatus(latestVer, requiredVer)
	return eligible
}

func (u *Helper) updateStatus(latestVer, requiredVer *semver.Version) (eligible, applied bool) {
	u.mu.Lock()
	defer u.mu.Unlock()

	applied = u.appliedVer != nil && latestVer.Equal(u.appliedVer)
	if !u.currentVer.IsCompatible(latestVer) {
		return false, applied
	}
	if u.currentVer.GreaterThanOrEqual(latestVer) || u.currentVer.LessThan(requiredVer) {
		return false, applied
	}

	if u.appliedVer != nil {
		if u.appliedVer.GreaterThanOrEqual(latestVer) {
			return false, applied
		}
	}

	return true, applied
}
