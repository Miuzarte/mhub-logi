// Package mhublogi 是 mhub-go 的 Logitech 设备扩展
// 宿主程序空白导入即可注册 "logitech" 扩展:
//
//	import _ "github.com/Miuzarte/mhub-logi"
//
// 侧键映射硬编码在 mapping.go, 本机校准确认后直接修改该文件
package mhublogi

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"fmt"
	"sync"

	logihidpp "github.com/Miuzarte/logi-hidpp"
	"github.com/Miuzarte/mhub-go"
)

func init() {
	_ = mhub.RegisterExtension("logitech", newExtension)
}

// settings 是 logitech 扩展的配置, 由 Options.DeviceExtensionSettings 传入
type settings struct {
	// PID 显式指定鼠标 Product ID (如 0xC547), 0 表示自动选择
	PID uint16 `json:"pid,omitempty"`
}

// logitechExt 包装 logihidpp.Monitor, 把 0x8110 位图事件翻译成逻辑按键事件
type logitechExt struct {
	pid  uint16
	logf func(format string, args ...any)

	mu        sync.Mutex
	mon       *logihidpp.Monitor
	closeOnce sync.Once
	closed    chan struct{}
}

func newExtension(raw json.RawMessage, logf func(format string, args ...any)) (mhub.DeviceExtension, error) {
	var s settings
	if len(raw) > 0 {
		if err := jsonv2.Unmarshal(raw, &s); err != nil {
			return nil, fmt.Errorf("mhublogi: parse settings: %w", err)
		}
	}
	if logf == nil {
		logf = func(string, ...any) {}
	}
	return &logitechExt{
		pid:    s.PID,
		logf:   logf,
		closed: make(chan struct{}),
	}, nil
}

// Start 打开 HID++ 0x8110 监听, 首次连接失败时由 Monitor 内部自动重试,
// 因此错误只记录日志而不向上返回
func (e *logitechExt) Start(ctx context.Context) error {
	logihidpp.Logf = e.logf
	var (
		m   *logihidpp.Monitor
		err error
	)
	if e.pid != 0 {
		m, err = logihidpp.OpenWithPID(ctx, e.pid)
	} else {
		m, err = logihidpp.Start(ctx)
	}
	e.mu.Lock()
	e.mon = m
	e.mu.Unlock()
	if err != nil {
		e.logf("mhublogi: %v (后台自动重试)", err)
	} else if m != nil {
		e.logf("mhublogi: 0x8110 monitor started (device %s, state %04X)",
			m.DevicePath(), m.State())
	}
	return nil
}

// Events 把 0x8110 位图边沿事件按 bitButton 常量表翻译成逻辑按键事件
func (e *logitechExt) Events() <-chan mhub.DeviceEvent {
	out := make(chan mhub.DeviceEvent, 256)
	go func() {
		defer close(out)
		for {
			e.mu.Lock()
			mon := e.mon
			closed := e.closed
			e.mu.Unlock()
			if mon == nil || closed == nil {
				return
			}
			select {
			case <-closed:
				return
			case ev, ok := <-mon.Events():
				if !ok {
					return
				}
				btn, ok := bitButton(ev.Bit)
				if !ok {
					// bit 0..2 是标准键 G1/G2/G3, 事件由系统输入/钩子派发, 这里跳过
					continue
				}
				out <- mhub.DeviceEvent{
					Family:  mhub.FAMILY_MOUSE,
					Button:  btn,
					Pressed: ev.Pressed,
				}
			}
		}
	}()
	return out
}

// ButtonDown 通过 Monitor.State 位图查询逻辑按钮当前状态
func (e *logitechExt) ButtonDown(button int) bool {
	bit, ok := buttonBit(button)
	if !ok {
		return false
	}
	e.mu.Lock()
	mon := e.mon
	e.mu.Unlock()
	return mon != nil && mon.State()&(1<<bit) != 0
}

// Close 停止监听并释放 Monitor
func (e *logitechExt) Close() error {
	e.closeOnce.Do(func() {
		e.mu.Lock()
		close(e.closed)
		mon := e.mon
		e.mon = nil
		e.mu.Unlock()
		if mon != nil {
			if err := mon.Close(); err != nil {
				e.logf("mhublogi: close: %v", err)
			}
		}
	})
	return nil
}
