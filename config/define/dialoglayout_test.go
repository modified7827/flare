package define

import (
	"strings"
	"testing"
)

// body 内联变量发布：win（默认）发射 --dialog-confirm-order:-1（确定类按钮视觉居左），
// mac 不发射该变量（DOM 顺序即目标顺序）；恢复 win 后重新出现。
func TestDialogLayoutBodyStyleEmission(t *testing.T) {
	defer SetDialogLayout("win")
	SetDialogLayout("win")
	if !strings.Contains(string(GetAppBodyStyle()), "--dialog-confirm-order:-1") {
		t.Fatalf("win layout must emit --dialog-confirm-order:-1, got %q", GetAppBodyStyle())
	}
	SetDialogLayout("mac")
	if strings.Contains(string(GetAppBodyStyle()), "--dialog-confirm-order") {
		t.Fatalf("mac layout must not emit --dialog-confirm-order, got %q", GetAppBodyStyle())
	}
	// 非法值回落 win。
	SetDialogLayout("garbage")
	if DialogLayoutCurrent != "win" {
		t.Fatalf("invalid layout must fall back to win, got %q", DialogLayoutCurrent)
	}
}
