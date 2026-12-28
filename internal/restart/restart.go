// Package restart 提供进程内自重启：以相同参数与环境变量原地重执行当前
// 二进制。容器内 PID 不变，Docker 无感知、不依赖 restart policy；config.yml
// 与启动期状态随新进程重新加载。文件锁随 O_CLOEXEC 在 exec 时释放。
package restart

import (
	"os"

	"golang.org/x/sys/unix"
)

// Self 以相同命令行参数与环境变量重执行当前二进制；成功时不返回。
// 调用方应确保响应已写出、需持久化的状态已提交——exec 不运行 defer。
func Self() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return unix.Exec(exe, os.Args, os.Environ())
}
