package main

import (
	_ "embed"
	"bytes"
	"encoding/json"
	"fmt"
	"image/jpeg"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"infrared_temp/internal/thermal"
)

//go:embed web/view.html
var viewerHTML string

var thermalParse = thermal.ParseDJI

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "--help" || os.Args[1] == "-h") {
		fmt.Println("用法:")
		fmt.Println("  红外温度解析.exe              弹出图形选择窗口（可拖拽文件）")
		fmt.Println("  红外温度解析.exe <图片路径>   直接解析并打开热力图（HoneyView 快捷键用）")
		return
	}

	dllPath := locateDLL()
	if dllPath == "" {
		showError("初始化失败", "找不到 libdirp.dll，请确认它与本程序在同一目录或 plugins/ 下。")
		os.Exit(1)
	}
	if err := thermal.Load(dllPath); err != nil {
		showError("初始化失败", "加载 DJI SDK 失败：\n"+err.Error())
		os.Exit(1)
	}

	if len(os.Args) >= 2 {
		input := filepath.Clean(os.Args[1])
		if err := runParseAndOpen(input); err != nil {
			showError("解析失败", fmt.Sprintf("文件：%s\n错误：%v", filepath.Base(input), err))
			os.Exit(3)
		}
		os.Exit(0)
	}

	runGUI()
}

func runParseAndOpen(input string) error {
	raw, err := os.ReadFile(input)
	if err != nil {
		return err
	}
	data, rows, cols, err := thermal.ParseDJI(raw)
	if err != nil {
		return err
	}
	exe, _ := os.Executable()
	workDir := filepath.Dir(exe)
	return writeViewer(workDir, input, data, rows, cols)
}

// extractPreview decodes the DJI R-JPEG's embedded RGB preview and re-encodes
// it as preview.jpg next to viewer.html. Returns preview dimensions.
func extractPreview(inputPath, outDir string) (int, int, error) {
	f, err := os.Open(inputPath)
	if err != nil {
		return 0, 0, err
	}
	defer f.Close()
	img, err := jpeg.Decode(f)
	if err != nil {
		return 0, 0, err
	}
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 88}); err != nil {
		return 0, 0, err
	}
	if err := os.WriteFile(filepath.Join(outDir, "preview.jpg"), buf.Bytes(), 0644); err != nil {
		return 0, 0, err
	}
	return w, h, nil
}

func writeViewer(workDir, input string, data []float32, rows, cols int) error {
	var minV, maxV float32 = data[0], data[0]
	for _, v := range data {
		if v < minV {
			minV = v
		}
		if v > maxV {
			maxV = v
		}
	}
	previewW, previewH, _ := extractPreview(input, workDir)
	if previewW == 0 {
		// fallback: no preview image
		previewW, previewH = cols, rows
	}
	resp := struct {
		OK       bool      `json:"ok"`
		Rows     int       `json:"rows"`
		Cols     int       `json:"cols"`
		PreviewW int       `json:"previewW"`
		PreviewH int       `json:"previewH"`
		Min      float32   `json:"min"`
		Max      float32   `json:"max"`
		Median   float32   `json:"median"`
		Data     []float32 `json:"data"`
	}{
		OK: true, Rows: rows, Cols: cols,
		PreviewW: previewW, PreviewH: previewH,
		Min: minV, Max: maxV, Median: quickselectMedian(data),
		Data: data,
	}
	buf, _ := json.Marshal(resp)
	js := "window.THERMAL_DATA = " + string(buf) + ";\n"
	if err := os.WriteFile(filepath.Join(workDir, "thermal_data.js"), []byte(js), 0644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(workDir, "viewer.html"), []byte(viewerHTML), 0644); err != nil {
		return err
	}
	url := "file:///" + filepath.ToSlash(filepath.Join(workDir, "viewer.html"))
	openBrowser(url)
	return nil
}

func openBrowser(url string) {
	switch runtime.GOOS {
	case "windows":
		_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	case "darwin":
		_ = exec.Command("open", url).Start()
	default:
		_ = exec.Command("xdg-open", url).Start()
	}
}

func showError(title, msg string) {
	if runtime.GOOS == "windows" {
		modalDialog(title, msg)
	} else {
		fmt.Println(title + ": " + msg)
	}
}

func quickselectMedian(arr []float32) float32 {
	n := len(arr)
	if n == 0 {
		return 0
	}
	a := make([]float32, n)
	copy(a, arr)
	if n%2 == 1 {
		return kth(a, n/2)
	}
	return (kth(a, n/2-1) + kth(a, n/2)) / 2
}

func kth(arr []float32, k int) float32 {
	lo, hi := 0, len(arr)-1
	for lo < hi {
		p := arr[(lo+hi)/2]
		i, j := lo, hi
		for i <= j {
			for arr[i] < p {
				i++
			}
			for arr[j] > p {
				j--
			}
			if i <= j {
				arr[i], arr[j] = arr[j], arr[i]
				i++
				j--
			}
		}
		if k <= j {
			hi = j
		} else if k >= i {
			lo = i
		} else {
			break
		}
	}
	return arr[k]
}

func locateDLL() string {
	candidates := []string{}
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		candidates = append(candidates, filepath.Join(exeDir, "libdirp.dll"))
		dir := exeDir
		for i := 0; i < 8; i++ {
			candidates = append(candidates,
				filepath.Join(dir, "plugins", "dji_thermal_sdk_v1.7_20241205", "windows", "release_x64", "libdirp.dll"),
			)
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return c
		}
	}
	return ""
}
