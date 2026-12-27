package notedoc

import (
	"bytes"
	"fmt"
	"image"
	"image/png"

	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"

	_ "golang.org/x/image/webp"

	"transactions/internal/domain"
)

// ImageLoader reads one image referenced by a note. The path is the block's
// stored path relative to the workspace's data/assets directory; the shell owns
// the workspace, so it supplies the bytes and this package never knows where
// the workspace lives.
type ImageLoader func(relative string) ([]byte, error)

// loadedImages maps each distinct stored image path to its original bytes.
func loadImages(doc Document, load ImageLoader) (map[string][]byte, error) {
	images := make(map[string][]byte)
	for _, block := range doc.Blocks {
		if block.Kind != domain.NoteBlockImage {
			continue
		}
		if _, seen := images[block.Image]; seen {
			continue
		}
		if load == nil {
			return nil, fmt.Errorf("读取笔记图片失败：没有图片读取器")
		}
		data, err := load(block.Image)
		if err != nil {
			return nil, fmt.Errorf("读取笔记图片失败：%w", err)
		}
		if len(data) == 0 {
			return nil, fmt.Errorf("读取笔记图片失败：%s 是空文件", block.Image)
		}
		images[block.Image] = data
	}
	return images, nil
}

// preparedImage is a note image in a form every embedded document writer can
// use: JPEG or PNG bytes with their pixel dimensions.
type preparedImage struct {
	Data          []byte
	Extension     string
	ContentType   string
	Width, Height int
}

// prepareImage keeps JPEG and PNG files byte for byte and converts the other
// display formats (GIF, WebP) to PNG. PDF and DOCX both accept the two common
// formats everywhere; keeping a JPEG as JPEG also keeps its file size.
func prepareImage(data []byte) (preparedImage, error) {
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return preparedImage{}, fmt.Errorf("解码图片失败：%w", err)
	}
	switch format {
	case "jpeg":
		return preparedImage{Data: data, Extension: "jpg", ContentType: "image/jpeg", Width: config.Width, Height: config.Height}, nil
	case "png":
		return preparedImage{Data: data, Extension: "png", ContentType: "image/png", Width: config.Width, Height: config.Height}, nil
	}
	picture, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return preparedImage{}, fmt.Errorf("解码图片失败：%w", err)
	}
	var out bytes.Buffer
	if err := png.Encode(&out, picture); err != nil {
		return preparedImage{}, fmt.Errorf("转换图片格式失败：%w", err)
	}
	bounds := picture.Bounds()
	return preparedImage{
		Data: out.Bytes(), Extension: "png", ContentType: "image/png",
		Width: bounds.Dx(), Height: bounds.Dy(),
	}, nil
}
