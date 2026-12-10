//go:build windows

package pdfdoc

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"golang.org/x/sys/windows"
)

func TestOpenPreservesCallerThreadForOLE(t *testing.T) {
	pdfPath := filepath.Join(t.TempDir(), "sample.pdf")
	if err := os.WriteFile(pdfPath, buildSamplePDF(t), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	errCh := make(chan error, 1)
	go func() {
		// Lock this goroutine to a fresh OS thread and intentionally keep it
		// locked so Go tears down the thread when the goroutine exits.
		runtime.LockOSThread()

		doc, err := Open(pdfPath)
		if err != nil {
			errCh <- fmt.Errorf("Open: %w", err)
			return
		}
		doc.Close()

		ole32 := windows.NewLazySystemDLL("ole32.dll")
		procOleInitialize := ole32.NewProc("OleInitialize")
		procOleUninitialize := ole32.NewProc("OleUninitialize")
		hr, _, _ := procOleInitialize.Call(0)
		if int32(hr) < 0 {
			errCh <- fmt.Errorf("OleInitialize failed after pdfdoc.Open (HRESULT %#08x)", uint32(hr))
			return
		}
		_, _, _ = procOleUninitialize.Call()
		errCh <- nil
	}()

	if err := <-errCh; err != nil {
		t.Fatal(err)
	}
}
