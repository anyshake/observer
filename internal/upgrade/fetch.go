package upgrade

import (
	"context"
	"os"
	"time"

	"github.com/anyshake/observer/pkg/semver"
	"golang.org/x/sync/errgroup"
)

func (h *Helper) FetchRelease(ctx context.Context, ver *semver.Version, timeout time.Duration) ([]byte, string, error) {
	return h.FetchReleaseWithProgress(ctx, ver, timeout, nil)
}

func (h *Helper) FetchReleaseWithProgress(ctx context.Context, ver *semver.Version, timeout time.Duration, progress func(read, total int64)) ([]byte, string, error) {
	releasePath, archiveUrl, err := h.FetchReleaseFileWithProgress(ctx, ver, timeout, progress)
	if err != nil {
		return nil, archiveUrl, err
	}
	defer os.Remove(releasePath)

	data, err := os.ReadFile(releasePath)
	if err != nil {
		return nil, archiveUrl, err
	}
	return data, archiveUrl, nil
}

func (h *Helper) FetchReleaseFile(ctx context.Context, ver *semver.Version, timeout time.Duration) (string, string, error) {
	return h.FetchReleaseFileWithProgress(ctx, ver, timeout, nil)
}

// FetchReleaseFileWithProgress downloads the release archive to a temporary
// file, streams the executable out of the zip while verifying its checksums,
// and returns the temporary executable path. Callers are responsible for
// removing the returned file when done.
func (h *Helper) FetchReleaseFileWithProgress(ctx context.Context, ver *semver.Version, timeout time.Duration, progress func(read, total int64)) (string, string, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	toolchain := h.currentBuild.GetToolchainId()

	digestUrl, err := h.buildReleaseUrl(ver, toolchain, true)
	if err != nil {
		return "", "", err
	}
	archiveUrl, err := h.buildReleaseUrl(ver, toolchain, false)
	if err != nil {
		return "", "", err
	}

	var (
		digestData  []byte
		archivePath string
	)

	g, ctx := errgroup.WithContext(ctx)

	g.Go(func() error {
		data, err := h.fetchDataFromUrl(ctx, digestUrl)
		if err != nil {
			return err
		}
		digestData = data
		return nil
	})

	g.Go(func() error {
		path, err := h.fetchToTempFileWithProgress(ctx, archiveUrl, progress)
		if err != nil {
			return err
		}
		archivePath = path
		return nil
	})

	err = g.Wait()
	if archivePath != "" {
		defer os.Remove(archivePath)
	}
	if err != nil {
		return "", archiveUrl, err
	}

	digestMap := make(map[string]any)
	if err := h.unmarshallKvPair(string(digestData), "\n", &digestMap); err != nil {
		return "", archiveUrl, err
	}

	releasePath, err := h.extractAndVerifyExecutableFromZipFile(archivePath, RELEASE_EXECUTABLE_NAME, digestMap)
	if err != nil {
		return "", archiveUrl, err
	}

	return releasePath, archiveUrl, nil
}
