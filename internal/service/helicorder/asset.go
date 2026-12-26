package helicorder

import (
	"fmt"
	"mime"
	"os"
	"path/filepath"
	"strings"

	"github.com/anyshake/observer/internal/service"
)

func (s *HelicorderServiceImpl) getAssetConfig() (string, string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.filePath, s.imageFormat
}

func (s *HelicorderServiceImpl) safeFileAccess(baseDir, imageFormat, assetId string) (string, error) {
	absFilePath, err := filepath.Abs(baseDir)
	if err != nil {
		return "", err
	}
	absFilePath = filepath.Clean(absFilePath)

	absAssetIdPath, err := filepath.Abs(assetId)
	if err != nil {
		return "", err
	}
	absAssetIdPath = filepath.Clean(absAssetIdPath)

	rel, err := filepath.Rel(absFilePath, absAssetIdPath)
	if err != nil ||
		rel == ".." ||
		strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("asset %s is not available on %s", assetId, ID)
	}

	if !strings.EqualFold(filepath.Ext(absAssetIdPath), fmt.Sprintf(".%s", imageFormat)) {
		return "", fmt.Errorf("asset %s is not available on %s", assetId, ID)
	}

	realFilePath, err := filepath.EvalSymlinks(absAssetIdPath)
	if err != nil {
		return "", err
	}
	realFilePath = filepath.Clean(realFilePath)

	rel, err = filepath.Rel(absFilePath, realFilePath)
	if err != nil ||
		rel == ".." ||
		strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("asset %s is not available on %s", assetId, ID)
	}

	return realFilePath, nil
}

func (s *HelicorderServiceImpl) GetAssetList() ([]service.Asset, error) {
	if !s.status.GetIsRunning() {
		return nil, nil
	}

	var assets []service.Asset
	filePath, imageFormat := s.getAssetConfig()
	_ = filepath.Walk(filePath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if !info.IsDir() && (strings.HasSuffix(info.Name(), imageFormat)) {
			assets = append(assets, service.Asset{
				FilePath:   path,
				FileName:   info.Name(),
				Size:       info.Size(),
				ModifiedAt: info.ModTime().UnixMilli(),
			})
		}

		return nil
	})

	return assets, nil
}

func (s *HelicorderServiceImpl) GetAssetData(assetId string) (*service.AssetData, error) {
	if !s.status.GetIsRunning() {
		return nil, fmt.Errorf("assets ID %s is not available on %s when service is not running", assetId, ID)
	}

	filePath, imageFormat := s.getAssetConfig()
	absPath, err := s.safeFileAccess(filePath, imageFormat, assetId)
	if err != nil {
		return nil, fmt.Errorf("failed to get safe file access for asset %s: %v", assetId, err)
	}

	info, err := os.Stat(absPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("asset file %s does not exist", assetId)
		}
		return nil, fmt.Errorf("failed to stat asset file %s: %v", assetId, err)
	}
	if info.IsDir() {
		return nil, fmt.Errorf("asset %s is a directory", assetId)
	}

	assetData := &service.AssetData{
		ContentType: mime.TypeByExtension(filepath.Ext(assetId)),
		FileName:    filepath.Base(assetId),
		FilePath:    absPath,
	}

	return assetData, nil
}
