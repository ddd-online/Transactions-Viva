package notedoc

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
)

// pdfFontSet is the CJK-capable face pair a PDF uses. fpdf embeds only TTF
// data, not TTC collections, so the candidates below are deliberately single
// TTF files. A pair without a separate bold file is still usable: the writer
// synthesizes bold with fill-and-stroke text so bold marks and headings remain
// visible.
type pdfFontSet struct {
	Regular       string
	Bold          string
	Mono          string
	SyntheticBold bool
}

type fontPair struct{ regular, bold string }

func findPDFFonts() (pdfFontSet, error) {
	var pairs []fontPair
	var monoCandidates []string
	switch runtime.GOOS {
	case "windows":
		windir := os.Getenv("WINDIR")
		if windir == "" {
			windir = os.Getenv("SystemRoot")
		}
		if windir == "" {
			windir = `C:\Windows`
		}
		fonts := filepath.Join(windir, "Fonts")
		pairs = append(pairs,
			fontPair{filepath.Join(fonts, "Deng.ttf"), filepath.Join(fonts, "Dengb.ttf")},
			fontPair{filepath.Join(fonts, "NotoSansSC-Regular.ttf"), filepath.Join(fonts, "NotoSansSC-Bold.ttf")},
			fontPair{filepath.Join(fonts, "simhei.ttf"), filepath.Join(fonts, "simhei.ttf")},
			fontPair{filepath.Join(fonts, "simfang.ttf"), filepath.Join(fonts, "simhei.ttf")},
			fontPair{filepath.Join(fonts, "NotoSansSC-VF.ttf"), filepath.Join(fonts, "NotoSansSC-VF.ttf")},
		)
		monoCandidates = []string{
			filepath.Join(fonts, "consola.ttf"),
			filepath.Join(fonts, "CascadiaMono.ttf"),
		}
	case "darwin":
		pairs = append(pairs,
			fontPair{"/System/Library/Fonts/Supplemental/Arial Unicode.ttf", "/System/Library/Fonts/Supplemental/Arial Unicode.ttf"},
			fontPair{"/Library/Fonts/Arial Unicode.ttf", "/Library/Fonts/Arial Unicode.ttf"},
		)
		monoCandidates = []string{
			"/System/Library/Fonts/Supplemental/Courier New.ttf",
			"/System/Library/Fonts/Supplemental/Andale Mono.ttf",
		}
	default:
		pairs = append(pairs,
			fontPair{"/usr/share/fonts/truetype/noto/NotoSansSC-Regular.ttf", "/usr/share/fonts/truetype/noto/NotoSansSC-Bold.ttf"},
			fontPair{"/usr/share/fonts/truetype/noto/NotoSansSC-VF.ttf", "/usr/share/fonts/truetype/noto/NotoSansSC-VF.ttf"},
			fontPair{"/usr/share/fonts/truetype/arphic/uming.ttf", "/usr/share/fonts/truetype/arphic/uming.ttf"},
		)
		monoCandidates = []string{
			"/usr/share/fonts/truetype/dejavu/DejaVuSansMono.ttf",
		}
	}
	mono := firstExisting(monoCandidates...)
	var fallback string
	for _, pair := range pairs {
		if !exists(pair.regular) {
			continue
		}
		if exists(pair.bold) {
			if mono == "" {
				mono = pair.regular
			}
			return pdfFontSet{
				Regular: pair.regular, Bold: pair.bold, Mono: mono,
				SyntheticBold: sameFile(pair.regular, pair.bold),
			}, nil
		}
		if fallback == "" {
			fallback = pair.regular
		}
	}
	if fallback == "" {
		return pdfFontSet{}, errors.New("未找到可用的中文字体（PDF 导出需要 TTF 字体）")
	}
	if mono == "" {
		mono = fallback
	}
	return pdfFontSet{Regular: fallback, Bold: fallback, Mono: mono, SyntheticBold: true}, nil
}

func firstExisting(paths ...string) string {
	for _, candidate := range paths {
		if exists(candidate) {
			return candidate
		}
	}
	return ""
}

func exists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func sameFile(a, b string) bool {
	if a == b {
		return true
	}
	left, err := os.Stat(a)
	if err != nil {
		return false
	}
	right, err := os.Stat(b)
	return err == nil && os.SameFile(left, right)
}
