package mhublogi

import logihidpp "github.com/Miuzarte/logi-hidpp"

// G502X 扩展键 0x8110 位图 (2026-08 本机校准), 逻辑键号沿用 G Hub 编号
//
// 标准键 1..5 (含拇指侧键 4/5) 由系统输入/WH_MOUSE_LL 钩子派发 (XButton),
// 这里只映射真正走 0x8110 的扩展键 6..11:
const (
	BIT_G6          = logihidpp.Bit4  // 逻辑 6 拇指尖侧键
	BIT_WHEEL_LEFT  = logihidpp.Bit6  // 逻辑 7 滚轮左倾
	BIT_WHEEL_RIGHT = logihidpp.Bit7  // 逻辑 8 滚轮右倾
	BIT_G9          = logihidpp.Bit8  // 逻辑 9 滚轮下方 (Profile cycle)
	BIT_G8          = logihidpp.Bit9  // 逻辑 10 前狙击键 (远)
	BIT_G7          = logihidpp.Bit10 // 逻辑 11 后狙击键 (近)
)

// buttonBit 返回逻辑键号对应的 0x8110 bit
func buttonBit(button int) (logihidpp.Bit, bool) {
	switch button {
	case 6:
		return BIT_G6, true
	case 7:
		return BIT_WHEEL_LEFT, true
	case 8:
		return BIT_WHEEL_RIGHT, true
	case 9:
		return BIT_G9, true
	case 10:
		return BIT_G8, true
	case 11:
		return BIT_G7, true
	}
	return 0, false
}

// bitButton 返回 0x8110 bit 对应的逻辑键号
func bitButton(bit logihidpp.Bit) (int, bool) {
	switch bit {
	case BIT_G6:
		return 6, true
	case BIT_WHEEL_LEFT:
		return 7, true
	case BIT_WHEEL_RIGHT:
		return 8, true
	case BIT_G9:
		return 9, true
	case BIT_G8:
		return 10, true
	case BIT_G7:
		return 11, true
	}
	return 0, false
}
