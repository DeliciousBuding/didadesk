package ui

import (
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/plugins/render"
	mygoui "github.com/egoist/mygo/ui"
)

type visualScene struct {
	name  string
	dark  bool
	setup func(*Model)
}

func syntheticVisualModel(t *testing.T, dark bool) *Model {
	t.Helper()
	model, _ := newTestModel(t)
	if dark {
		model.appearance = "dark"
	} else {
		model.appearance = "light"
	}
	model.appearanceChoice = appearanceLabel(model.appearance)
	if task, ok := model.findTaskByID("task-rrule"); ok {
		model.selectTask(task, false)
	}
	return model
}

func renderDirFromEnv() string {
	if dir := os.Getenv("DIDADESK_RENDER_DIR"); dir != "" {
		return dir
	}
	return os.Getenv("DIDADESC_RENDER_DIR")
}

func TestVisualRenderHierarchyAndSnapshots(t *testing.T) {
	outDir := renderDirFromEnv()
	if outDir == "" {
		// Lightweight dark & light hierarchy pixel smoke checks in normal test runs.
		for _, dark := range []bool{true, false} {
			model := syntheticVisualModel(t, dark)
			img, err := render.Still(render.Composition{
				Width: 1160, Height: 740, Scale: 1, Frames: 2, FPS: 60, Dark: dark, Locale: "zh-Hans",
				View: func(c *mygoui.Context, _ render.Frame) { model.View(c) },
			}, 1, render.Options{Renderer: render.Auto})
			if err != nil {
				t.Fatalf("render dark=%v: %v", dark, err)
			}
			if img.Bounds().Dx() != 1160 || img.Bounds().Dy() != 740 {
				t.Fatalf("unexpected render bounds: %v", img.Bounds())
			}
			// Sidebar chrome vs main content canvas luminance hierarchy check.
			chrome := img.RGBAAt(20, 420)
			canvas := img.RGBAAt(520, 420)
			chromeLum := int(chrome.R) + int(chrome.G) + int(chrome.B)
			canvasLum := int(canvas.R) + int(canvas.G) + int(canvas.B)
			if canvasLum <= chromeLum {
				t.Fatalf("dark=%v: canvas should be brighter than outer chrome: chrome=%v canvas=%v", dark, chrome, canvas)
			}
		}
		return
	}

	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", outDir, err)
	}

	scenes := []visualScene{
		{
			name: "main-dark.png",
			dark: true,
		},
		{
			name: "main-light.png",
			dark: false,
		},
		{
			name: "reschedule-single-occurrence-dark.png",
			dark: true,
			setup: func(m *Model) {
				if task, ok := m.findTaskByID("task-rrule"); ok {
					m.selectTask(task, false)
					m.OpenRescheduleDialog(task)
					m.runReschedule(true) // Populate Dry-Run preview card for visual inspection
				}
			},
		},
		{
			name: "command-palette-dark.png",
			dark: true,
			setup: func(m *Model) {
				m.commandOpen = true
				m.commandQuery = ""
				m.commandIndex = 2
			},
		},
	}

	for _, sc := range scenes {
		model := syntheticVisualModel(t, sc.dark)
		if sc.setup != nil {
			sc.setup(model)
		}
		img, err := render.Still(render.Composition{
			Width: 1740, Height: 1110, Scale: 1.5, Frames: 2, FPS: 60,
			Dark: sc.dark, Locale: "zh-Hans",
			View: func(c *mygoui.Context, _ render.Frame) { model.View(c) },
		}, 1, render.Options{Renderer: render.Auto})
		if err != nil {
			t.Fatalf("render %s: %v", sc.name, err)
		}
		dst := filepath.Join(outDir, sc.name)
		f, err := os.Create(dst)
		if err != nil {
			t.Fatalf("create %s: %v", dst, err)
		}
		if err := png.Encode(f, img); err != nil {
			_ = f.Close()
			t.Fatalf("encode %s: %v", dst, err)
		}
		if err := f.Close(); err != nil {
			t.Fatalf("close %s: %v", dst, err)
		}
	}

	// Render 5th scene: standalone Liquid Glass QuickCapture floating launcher (dark).
	launcherSvc := newFakeAppService(t)
	launcher := NewQuickCaptureView(launcherSvc)
	launcher.nowFn = fixedTestNow
	launcher.SetAppearance("dark")
	launcher.title = "准备下周 MyGo 0.10 原生 UI 评审演示"
	launcher.priority = 5
	launcher.todayMode = true
	launcher.projectLabel = "研发冲刺"
	launcherImg, err := render.Still(render.Composition{
		Width: int(float32(quickCaptureWidth) * 1.5), Height: int(float32(quickCaptureHeight) * 1.5),
		Scale: 1.5, Frames: 2, FPS: 60, Dark: true, Locale: "zh-Hans",
		View: func(c *mygoui.Context, _ render.Frame) { launcher.View(c) },
	}, 1, render.Options{Renderer: render.Auto})
	if err != nil {
		t.Fatalf("render quick-capture-dark.png: %v", err)
	}
	launcherDst := filepath.Join(outDir, "quick-capture-dark.png")
	lf, err := os.Create(launcherDst)
	if err != nil {
		t.Fatalf("create %s: %v", launcherDst, err)
	}
	if err := png.Encode(lf, launcherImg); err != nil {
		_ = lf.Close()
		t.Fatalf("encode %s: %v", launcherDst, err)
	}
	if err := lf.Close(); err != nil {
		t.Fatalf("close %s: %v", launcherDst, err)
	}

	// Render 1600x1000 (<300 KB) MyGo Showcase JPEG (dark, synthetic data only).
	showcaseModel := syntheticVisualModel(t, true)
	showcaseImg, err := render.Still(render.Composition{
		Width: 1600, Height: 1000, Scale: 1.25, Frames: 2, FPS: 60,
		Dark: true, Locale: "zh-Hans",
		View: func(c *mygoui.Context, _ render.Frame) { showcaseModel.View(c) },
	}, 1, render.Options{Renderer: render.Auto})
	if err != nil {
		t.Fatalf("render didadesk-showcase.jpg: %v", err)
	}
	showcaseDst := filepath.Join(outDir, "didadesk-showcase.jpg")
	sf, err := os.Create(showcaseDst)
	if err != nil {
		t.Fatalf("create %s: %v", showcaseDst, err)
	}
	if err := jpeg.Encode(sf, showcaseImg, &jpeg.Options{Quality: 88}); err != nil {
		_ = sf.Close()
		t.Fatalf("encode %s: %v", showcaseDst, err)
	}
	if err := sf.Close(); err != nil {
		t.Fatalf("close %s: %v", showcaseDst, err)
	}
}
