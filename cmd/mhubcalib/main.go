// Command mhubcalib 是 Logitech 鼠标侧键的引导式校准工具
//
// 运行后按提示依次按下鼠标表面标注的非标准按键, 程序打印每个键对应的
// HID++ 0x8110 bit, 全部测完后输出可直接粘贴到 mapping.go 的常量
package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	logihidpp "github.com/Miuzarte/logi-hidpp"
)

// keyStep 是待校准键, name 为鼠标表面标注, logical 为 G Hub 逻辑编号
type keyStep struct {
	name     string
	desc     string
	logical  int
	bit      int
	standard bool // 标准键 1..5, 只记录常量不进扩展映射
	constant string
}

// steps 按 G502X 鼠标表面标注排列, logical 以 G Hub 中显示的编号为准,
// 若与实际不同直接改这里再重跑
var steps = []keyStep{
	{name: "G1", desc: "左键", logical: 1, standard: true, constant: "G502X_G1"},
	{name: "G2", desc: "右键", logical: 2, standard: true, constant: "G502X_G2"},
	{name: "G3", desc: "中键 (滚轮按下)", logical: 3, standard: true, constant: "G502X_G3"},
	{name: "G4", desc: "后退侧键", logical: 4, constant: "BIT_BACK"},
	{name: "G5", desc: "前进侧键", logical: 5, constant: "BIT_FORWARD"},
	{name: "G6", desc: "拇指尖侧键", logical: 6, constant: "BIT_G6"},
	{name: "G7", desc: "后狙击键 (近)", logical: 11, constant: "BIT_G7"},
	{name: "G8", desc: "前狙击键 (远)", logical: 10, constant: "BIT_G8"},
	{name: "G9", desc: "滚轮下方 (Profile cycle)", logical: 9, constant: "BIT_G9"},
	{name: "滚轮左倾", desc: "滚轮向左倾斜", logical: 7, constant: "BIT_WHEEL_LEFT"},
	{name: "滚轮右倾", desc: "滚轮向右倾斜", logical: 8, constant: "BIT_WHEEL_RIGHT"},
}

func main() {
	listOnly := flag.Bool("list", false, "只读枚举 Logitech vendor HID 设备 (不写设备)")
	pidHex := flag.String("pid", "", "显式指定设备 Product ID (十六进制, 如 C547)")
	flag.Parse()

	if *listOnly {
		listDevices()
		return
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var (
		m   *logihidpp.Monitor
		err error
	)
	if *pidHex != "" {
		pid, perr := strconv.ParseUint(strings.TrimPrefix(strings.ToUpper(*pidHex), "0X"), 16, 16)
		if perr != nil {
			fmt.Fprintf(os.Stderr, "invalid -pid %q: %v\n", *pidHex, perr)
			os.Exit(2)
		}
		m, err = logihidpp.OpenWithPID(ctx, uint16(pid))
	} else {
		m, err = logihidpp.Start(ctx)
	}
	if err != nil {
		// Monitor 内部仍会后台重试, 先提示再继续等待事件
		fmt.Fprintf(os.Stderr, "warning: %v (后台重试中)\n", err)
	}
	if m == nil {
		os.Exit(1)
	}
	defer m.Close()

	fmt.Println("G502X 非标准按键校准 (以鼠标表面标注为准)")
	fmt.Println("若按键无反应, 请先退出 Logitech G Hub 再重试, Ctrl+C 退出")
	fmt.Println()

	calibrate(ctx, m)
}

func calibrate(ctx context.Context, m *logihidpp.Monitor) {
	stdin := make(chan string, 1)
	go readStdin(stdin)

	bitToStep := make(map[int]*keyStep)
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	lastState := m.State()

	for i := range steps {
		st := &steps[i]
		curBit := -1
		skipArmed := false
		fmt.Printf("[%d/%d] 请按下并松开: %s (%s)\n", i+1, len(steps), st.name, st.desc)
		fmt.Println("  确认后按 Enter 继续, 输入 r 重新等待当前键, 输入 q 退出")

		for {
			select {
			case <-ctx.Done():
				summary()
				return
			case ev, ok := <-m.Events():
				if !ok {
					fmt.Println("monitor 已断开")
					return
				}
				skipArmed = false
				curBit = handleEvent(ev, st, curBit, bitToStep)
			case line := <-stdin:
				switch line {
				case "":
					if curBit >= 0 {
						st.bit = curBit
						bitToStep[curBit] = st
						fmt.Printf("  已确认: %s -> bit %d\n", st.name, curBit)
						goto next
					}
					if !skipArmed {
						skipArmed = true
						fmt.Println("  还没检测到按键, 再按一次 Enter 跳过")
						continue
					}
					st.bit = -1
					fmt.Printf("  已跳过: %s\n", st.name)
					goto next
				case "r":
					curBit = -1
					skipArmed = false
					fmt.Println("  已重置, 请重新按下当前键")
				case "q":
					summary()
					return
				}
			case <-ticker.C:
				// 偶发漏事件时按状态差补齐, 保证不漏键
				state := m.State()
				if state == lastState {
					continue
				}
				for _, ev := range diffState(lastState, state) {
					skipArmed = false
					curBit = handleEvent(ev, st, curBit, bitToStep)
				}
				lastState = state
			}
		}
	next:
		fmt.Println()
	}
	summary()
}

// handleEvent 处理一个边沿事件, 返回当前步骤最新记录的 bit
func handleEvent(ev logihidpp.Event, st *keyStep, curBit int, bitToStep map[int]*keyStep) int {
	if ev.Pressed {
		fmt.Printf("  bit %2d down", ev.Bit)
		if prev, dup := bitToStep[int(ev.Bit)]; dup {
			fmt.Printf(" (已属于 %s, 可能按错, 输入 r 重试)\n", prev.name)
			return curBit
		}
		curBit = int(ev.Bit)
		fmt.Printf(" -> 当前键记录为 bit %d, 松开后按 Enter\n", curBit)
		return curBit
	}
	fmt.Printf("  bit %2d up\n", ev.Bit)
	return curBit
}

// summary 打印校准结果和建议的常量
func summary() {
	fmt.Println("=== 校准结果 ===")
	anyMissing := false
	for i := range steps {
		st := &steps[i]
		if st.bit < 0 {
			fmt.Printf("  %-10s %-20s 未检测到\n", st.name, st.desc)
			anyMissing = true
			continue
		}
		fmt.Printf("  %-10s %-20s bit %2d (G Hub 逻辑 %d)\n", st.name, st.desc, st.bit, st.logical)
	}
	if anyMissing {
		fmt.Println("  有按键未检测到, 可重跑并确认按键可编程")
	}

	hasStandard := false
	hasExt := false
	for i := range steps {
		st := &steps[i]
		if st.bit >= 0 && st.standard {
			hasStandard = true
		}
		if st.bit >= 0 && !st.standard {
			hasExt = true
		}
	}

	if hasStandard {
		fmt.Println()
		fmt.Println("标准键建议记录到 g502x.go 常量 (不进扩展映射, 标准键事件走系统轮询):")
		fmt.Println("const (")
		for i := range steps {
			st := &steps[i]
			if !st.standard || st.bit < 0 {
				continue
			}
			fmt.Printf("\t%s = Bit%d // %s\n", st.constant, st.bit, st.desc)
		}
		fmt.Println(")")
	}

	if hasExt {
		fmt.Println()
		fmt.Println("建议记录到 mapping.go 常量:")
		fmt.Println("const (")
		for i := range steps {
			st := &steps[i]
			if st.standard || st.bit < 0 {
				continue
			}
			fmt.Printf("\t%s = logihidpp.Bit%d // 逻辑 %d %s %s\n", st.constant, st.bit, st.logical, st.name, st.desc)
		}
		fmt.Println("}")
	}
}

// readStdin 逐行读取标准输入, 关闭时退出 goroutine
func readStdin(out chan<- string) {
	r := bufio.NewReader(os.Stdin)
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		out <- strings.TrimSpace(strings.ToLower(line))
	}
}

// diffState 计算两次位图之间的边沿事件
func diffState(prev, curr uint16) []logihidpp.Event {
	diffBits := prev ^ curr
	var out []logihidpp.Event
	for i := 0; i < 16; i++ {
		bit := uint16(1 << i)
		if diffBits&bit != 0 {
			out = append(out, logihidpp.Event{
				Bit:     logihidpp.Bit(i),
				Pressed: curr&bit != 0,
			})
		}
	}
	return out
}

// listDevices 打印所有 Logitech vendor HID 设备
func listDevices() {
	devs, err := logihidpp.Enumerate()
	if err != nil {
		fmt.Fprintln(os.Stderr, "enumerate:", err)
		os.Exit(1)
	}
	if len(devs) == 0 {
		fmt.Println("(no Logitech vendor HID device found)")
		return
	}
	for _, d := range devs {
		fmt.Printf(
			"VID=%04X PID=%04X UsagePage=%04X Usage=%04X InLen=%d %s\n",
			d.VID, d.PID, d.UsagePage, d.Usage, d.InputReportByteLength, d.Path,
		)
	}
}
