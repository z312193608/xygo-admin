package gencodes

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gfile"

	"xygo/internal/model/input/adminin"
)

// 热重载（gf run）在第一个 .go 文件变化 1.5 秒后开始编译，编译期间的后续变化会被丢弃。
// 生成一个模块要跑 gf gen dao / gf gen service，耗时超过这个窗口，于是会编到写了一半的文件：
// 要么编译失败后不再重编，要么起来一个缺少新模块的进程。
//
// 这里分两步保证最终一定基于完整文件编译：
//  1. 生成期间在 internal/logic 放一个无法通过加载的锁文件，期间启动的编译必然失败，旧进程保持运行。
//  2. 生成结束删除锁文件，并持续触发文件变化直到本进程被新进程替换。

const (
	buildLockFile = "codegen_lock.go"
	nudgeInterval = 2 * time.Second
	nudgeRounds   = 30
)

const buildLockSource = `// 代码生成器正在写入文件，生成结束后本文件会自动删除。
// 它故意让项目暂时无法编译，避免热重载在文件写到一半时启动一个不完整的进程。
// 如果生成被强行中断导致本文件残留，直接删除即可。

package logic

import _ "xygo/internal/logic/codegen_in_progress"
`

// bootID 标识当前进程，前端据此判断后端是否已经换成新进程。
var bootID = strconv.FormatInt(time.Now().UnixNano(), 36)

var nudgeSeq atomic.Int64

// Runtime 返回当前后端进程标识
func (s *sGenCodes) Runtime(ctx context.Context) (*adminin.GenCodesRuntimeModel, error) {
	return &adminin.GenCodesRuntimeModel{
		BootId:          bootID,
		PendingFrontend: gfile.Exists(frontendManifestPath()),
	}, nil
}

func frontendManifestPath() string {
	return filepath.Join(gfile.Pwd(), "resource", "generate", "_frontend_pending.json")
}

func logicDir() string {
	return filepath.Join(gfile.Pwd(), "internal", "logic")
}

// holdBuildLock 写入锁文件并返回释放函数。释放后会持续触发重编，直到进程被替换。
func holdBuildLock(ctx context.Context) (release func()) {
	dir := logicDir()
	lockPath := filepath.Join(dir, buildLockFile)
	if err := os.WriteFile(lockPath, []byte(buildLockSource), 0644); err != nil {
		g.Log().Warningf(ctx, "[GenCodes] write build lock error: %v", err)
		return func() {}
	}
	return func() {
		if err := os.Remove(lockPath); err != nil && !os.IsNotExist(err) {
			g.Log().Warningf(ctx, "[GenCodes] remove build lock error: %v", err)
		}
		go nudgeRebuild(dir, nudgeSeq.Add(1))
	}
}

// nudgeRebuild 周期性地原样重写 logic.go。
// 删除锁文件的那次变化如果落在上一轮编译期间会被热重载丢弃，这里补发变化，
// 保证上一轮失败后一定会再编一次。编译成功后本进程被结束，循环随之终止。
func nudgeRebuild(dir string, seq int64) {
	target := filepath.Join(dir, "logic.go")
	tmp := target + ".tmp"
	for i := 0; i < nudgeRounds; i++ {
		time.Sleep(nudgeInterval)
		if nudgeSeq.Load() != seq {
			return
		}
		data, err := os.ReadFile(target)
		if err != nil {
			return
		}
		if err = os.WriteFile(tmp, data, 0644); err != nil {
			return
		}
		// 先写临时文件再改名，编译器不会读到写了一半的 logic.go。
		if err = os.Rename(tmp, target); err != nil {
			_ = os.Remove(tmp)
		}
	}
}
