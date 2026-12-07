package policy

import "fmt"

// FormatCaptureFailure builds a status/log line for a failed window or display
// capture. It deliberately omits window titles and filesystem paths so agents
// and production code cannot leak them through the shared helper.
func FormatCaptureFailure(app string, err error) string {
	what := "截图失败"
	if app != "" {
		what = "截取 " + app + " 失败"
	}
	if err == nil {
		return what
	}
	return fmt.Sprintf("%s：%v", what, err)
}
