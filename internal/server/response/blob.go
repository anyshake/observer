package response

import (
	"bytes"
	"fmt"
	"net/http"
	"os"

	"github.com/gin-gonic/gin"
)

func Blob(ctx *gin.Context, fileName, contentType string, dataBytes []byte) {
	ctx.DataFromReader(
		http.StatusOK,
		int64(len(dataBytes)),
		contentType,
		bytes.NewReader(dataBytes),
		map[string]string{"Content-Disposition": fmt.Sprintf("attachment; filename=%s", fileName)},
	)
}

func BlobFile(ctx *gin.Context, fileName, contentType, filePath string) error {
	file, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return err
	}
	if contentType != "" {
		ctx.Header("Content-Type", contentType)
	}
	ctx.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%s", fileName))
	http.ServeContent(ctx.Writer, ctx.Request, fileName, info.ModTime(), file)
	return nil
}
