package ui

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// Theme 是语义配色主题。
type Theme struct {
	Name      string
	Fg        lipgloss.AdaptiveColor
	Dim       lipgloss.AdaptiveColor
	Accent    lipgloss.AdaptiveColor
	Good      lipgloss.AdaptiveColor
	Warn      lipgloss.AdaptiveColor
	Bad       lipgloss.AdaptiveColor
	Magenta   lipgloss.AdaptiveColor
	Cyan      lipgloss.AdaptiveColor
	Border    lipgloss.AdaptiveColor
	Selection lipgloss.AdaptiveColor
	Lanes     []lipgloss.AdaptiveColor
}

// ThemeOrder 是切换主题的顺序。
var ThemeOrder = []string{"default", "light", "ocean", "forest", "fire", "rose", "high-contrast"}

// defaultLanes 是 20 色分支/提交图配色：石墨底上的 20 个语义明确、可辨识色相，
// 浅色终端与深色终端各一套；所有颜色在对应底色上的对比度均 >= 4.5:1。
var defaultLanes = []lipgloss.AdaptiveColor{
	{Light: "#3451b2", Dark: "#93a4ff"}, // 靛蓝
	{Light: "#1d7642", Dark: "#5fd68f"}, // 翠绿
	{Light: "#8a5a00", Dark: "#f5c451"}, // 琥珀
	{Light: "#b3263c", Dark: "#ff7a8a"}, // 绯红
	{Light: "#7a3fb0", Dark: "#d0a2ff"}, // 紫罗兰
	{Light: "#0b6b7a", Dark: "#5fd6e0"}, // 青
	{Light: "#a62f74", Dark: "#ff9ecb"}, // 玫红
	{Light: "#4f5b6e", Dark: "#aab6c8"}, // 石板灰
	{Light: "#0d7a68", Dark: "#63e2c3"}, // 薄荷
	{Light: "#9a4f0c", Dark: "#ffab6b"}, // 橙
	{Light: "#245fa8", Dark: "#82c4ff"}, // 天蓝
	{Light: "#9b2c48", Dark: "#ff8fa3"}, // 莓红
	{Light: "#5b6f16", Dark: "#bfe070"}, // 橄榄
	{Light: "#066a8c", Dark: "#7dd3fc"}, // 冰蓝
	{Light: "#6f3b8f", Dark: "#d6b0ff"}, // 梅紫
	{Light: "#0a687b", Dark: "#67e8f9"}, // 水蓝
	{Light: "#805c00", Dark: "#ffe08a"}, // 金
	{Light: "#a8432f", Dark: "#ffa08a"}, // 珊瑚
	{Light: "#2d4a8a", Dark: "#a8bbff"}, // 海军蓝
	{Light: "#44731f", Dark: "#b7e78a"}, // 草绿
}

// defaultTheme 石墨与靛蓝：中性近黑/纸白前景 + 单一靛蓝强调色，
// 绿色只表达成功/当前分支，琥珀表达警告/标签，绯红表达错误/危险。
func defaultTheme() Theme {
	return Theme{
		Name:      "default",
		Fg:        lipgloss.AdaptiveColor{Light: "#1d1d1f", Dark: "#f2f2f7"},
		Dim:       lipgloss.AdaptiveColor{Light: "#5c5c66", Dark: "#a6a6b3"},
		Accent:    lipgloss.AdaptiveColor{Light: "#3451b2", Dark: "#96a7ff"},
		Good:      lipgloss.AdaptiveColor{Light: "#1d7642", Dark: "#5fd68f"},
		Warn:      lipgloss.AdaptiveColor{Light: "#8a5a00", Dark: "#ffd166"},
		Bad:       lipgloss.AdaptiveColor{Light: "#b3263c", Dark: "#ff7a8a"},
		Magenta:   lipgloss.AdaptiveColor{Light: "#7a3fb0", Dark: "#d6a6ff"},
		Cyan:      lipgloss.AdaptiveColor{Light: "#0b6b7a", Dark: "#66d9e8"},
		Border:    lipgloss.AdaptiveColor{Light: "#3451b2", Dark: "#96a7ff"},
		Selection: lipgloss.AdaptiveColor{Light: "#3451b2", Dark: "#96a7ff"},
		Lanes:     defaultLanes,
	}
}

func lightTheme() Theme {
	t := Theme{
		Name:      "light",
		Fg:        lipgloss.AdaptiveColor{Light: "#1d1d1f", Dark: "#1d1d1f"},
		Dim:       lipgloss.AdaptiveColor{Light: "#5c5c66", Dark: "#5c5c66"},
		Accent:    lipgloss.AdaptiveColor{Light: "#3451b2", Dark: "#3451b2"},
		Good:      lipgloss.AdaptiveColor{Light: "#1d7642", Dark: "#1d7642"},
		Warn:      lipgloss.AdaptiveColor{Light: "#8a5a00", Dark: "#8a5a00"},
		Bad:       lipgloss.AdaptiveColor{Light: "#b3263c", Dark: "#b3263c"},
		Magenta:   lipgloss.AdaptiveColor{Light: "#7a3fb0", Dark: "#7a3fb0"},
		Cyan:      lipgloss.AdaptiveColor{Light: "#0b6b7a", Dark: "#0b6b7a"},
		Border:    lipgloss.AdaptiveColor{Light: "#3451b2", Dark: "#3451b2"},
		Selection: lipgloss.AdaptiveColor{Light: "#3451b2", Dark: "#3451b2"},
	}
	t.Lanes = defaultLanes
	return t
}

func highContrastTheme() Theme {
	t := Theme{
		Name:      "high-contrast",
		Fg:        lipgloss.AdaptiveColor{Light: "#000000", Dark: "#ffffff"},
		Dim:       lipgloss.AdaptiveColor{Light: "#333333", Dark: "#c0c0c0"},
		Accent:    lipgloss.AdaptiveColor{Light: "#0000cc", Dark: "#00afff"},
		Good:      lipgloss.AdaptiveColor{Light: "#006b2e", Dark: "#00ff5f"},
		Warn:      lipgloss.AdaptiveColor{Light: "#745800", Dark: "#ffd700"},
		Bad:       lipgloss.AdaptiveColor{Light: "#a8001f", Dark: "#ff5f5f"},
		Magenta:   lipgloss.AdaptiveColor{Light: "#700070", Dark: "#ff5fff"},
		Cyan:      lipgloss.AdaptiveColor{Light: "#005a5a", Dark: "#00ffff"},
		Border:    lipgloss.AdaptiveColor{Light: "#0000cc", Dark: "#00afff"},
		Selection: lipgloss.AdaptiveColor{Light: "#0000cc", Dark: "#00afff"},
	}
	t.Lanes = defaultLanes
	return t
}

// oceanTheme 海蓝：冷静、克制。
func oceanTheme() Theme {
	return Theme{
		Name:      "ocean",
		Fg:        lipgloss.AdaptiveColor{Light: "#0b2239", Dark: "#eaf4ff"},
		Dim:       lipgloss.AdaptiveColor{Light: "#4f6377", Dark: "#9db4c9"},
		Accent:    lipgloss.AdaptiveColor{Light: "#145da0", Dark: "#7cc4ff"},
		Good:      lipgloss.AdaptiveColor{Light: "#1c6e58", Dark: "#63e2c3"},
		Warn:      lipgloss.AdaptiveColor{Light: "#8a5a00", Dark: "#ffd166"},
		Bad:       lipgloss.AdaptiveColor{Light: "#a82a3f", Dark: "#ff7a8a"},
		Magenta:   lipgloss.AdaptiveColor{Light: "#6a4aa8", Dark: "#c7b3ff"},
		Cyan:      lipgloss.AdaptiveColor{Light: "#0b6b7a", Dark: "#66d9e8"},
		Border:    lipgloss.AdaptiveColor{Light: "#145da0", Dark: "#7cc4ff"},
		Selection: lipgloss.AdaptiveColor{Light: "#145da0", Dark: "#7cc4ff"},
		Lanes:     defaultLanes,
	}
}

// forestTheme 松林：沉静、自然。
func forestTheme() Theme {
	return Theme{
		Name:      "forest",
		Fg:        lipgloss.AdaptiveColor{Light: "#18261f", Dark: "#eef7f0"},
		Dim:       lipgloss.AdaptiveColor{Light: "#4d6458", Dark: "#a7c2b4"},
		Accent:    lipgloss.AdaptiveColor{Light: "#1f6b4f", Dark: "#7dd3a8"},
		Good:      lipgloss.AdaptiveColor{Light: "#1d7642", Dark: "#5fd68f"},
		Warn:      lipgloss.AdaptiveColor{Light: "#7d5200", Dark: "#f5c451"},
		Bad:       lipgloss.AdaptiveColor{Light: "#a82a3f", Dark: "#ff8a8a"},
		Magenta:   lipgloss.AdaptiveColor{Light: "#6f4f9e", Dark: "#d6b0ff"},
		Cyan:      lipgloss.AdaptiveColor{Light: "#0b6b7a", Dark: "#66d9e8"},
		Border:    lipgloss.AdaptiveColor{Light: "#1f6b4f", Dark: "#7dd3a8"},
		Selection: lipgloss.AdaptiveColor{Light: "#1f6b4f", Dark: "#7dd3a8"},
		Lanes:     defaultLanes,
	}
}

// fireTheme 余烬：明确的橙金暖色，避免偏粉；蓝色仅作冷色对比保留在 cyan。
func fireTheme() Theme {
	return Theme{
		Name:      "fire",
		Fg:        lipgloss.AdaptiveColor{Light: "#2b1d16", Dark: "#fff4ea"},
		Dim:       lipgloss.AdaptiveColor{Light: "#6d5a4c", Dark: "#c9b3a3"},
		Accent:    lipgloss.AdaptiveColor{Light: "#b34700", Dark: "#ff9a4d"},
		Good:      lipgloss.AdaptiveColor{Light: "#1d7642", Dark: "#5fd68f"},
		Warn:      lipgloss.AdaptiveColor{Light: "#7d5200", Dark: "#ffd166"},
		Bad:       lipgloss.AdaptiveColor{Light: "#9e2b25", Dark: "#ff6b5c"},
		Magenta:   lipgloss.AdaptiveColor{Light: "#7a4a8a", Dark: "#d6a6ff"},
		Cyan:      lipgloss.AdaptiveColor{Light: "#0b6b7a", Dark: "#7dd3fc"},
		Border:    lipgloss.AdaptiveColor{Light: "#b34700", Dark: "#ff9a4d"},
		Selection: lipgloss.AdaptiveColor{Light: "#b34700", Dark: "#ff9a4d"},
		Lanes:     defaultLanes,
	}
}

// roseTheme 干玫瑰：柔和、温暖。
func roseTheme() Theme {
	return Theme{
		Name:      "rose",
		Fg:        lipgloss.AdaptiveColor{Light: "#2e2328", Dark: "#fff1f5"},
		Dim:       lipgloss.AdaptiveColor{Light: "#6e5a63", Dark: "#cbb0ba"},
		Accent:    lipgloss.AdaptiveColor{Light: "#9b2c5e", Dark: "#ff9ecb"},
		Good:      lipgloss.AdaptiveColor{Light: "#1d7642", Dark: "#63e2c3"},
		Warn:      lipgloss.AdaptiveColor{Light: "#7d5200", Dark: "#ffd166"},
		Bad:       lipgloss.AdaptiveColor{Light: "#a82a3f", Dark: "#ff7a8a"},
		Magenta:   lipgloss.AdaptiveColor{Light: "#7a3fb0", Dark: "#d6b0ff"},
		Cyan:      lipgloss.AdaptiveColor{Light: "#0b6b7a", Dark: "#66d9e8"},
		Border:    lipgloss.AdaptiveColor{Light: "#9b2c5e", Dark: "#ff9ecb"},
		Selection: lipgloss.AdaptiveColor{Light: "#9b2c5e", Dark: "#ff9ecb"},
		Lanes:     defaultLanes,
	}
}

func builtinTheme(name string) (Theme, bool) {
	switch name {
	case "light":
		return lightTheme(), true
	case "ocean":
		return oceanTheme(), true
	case "forest":
		return forestTheme(), true
	case "fire":
		return fireTheme(), true
	case "rose":
		return roseTheme(), true
	case "high-contrast":
		return highContrastTheme(), true
	case "", "default":
		return defaultTheme(), true
	}
	return defaultTheme(), false
}

// resolveTheme 合并内置主题与自定义颜色；非法主题名/颜色被忽略并返回名称列表。
func resolveTheme(name string, overrides map[string]string) (Theme, []string) {
	t, known := builtinTheme(name)
	var bad []string
	if !known && name != "" {
		// 未知主题名回退默认主题，并让调用方提示用户。
		t = defaultTheme()
		bad = append(bad, "theme")
	}
	if t.Name == "" {
		t = defaultTheme()
	}
	// Lanes 是共享切片，覆盖自定义色前必须深拷贝，避免污染全局调色板
	t.Lanes = append([]lipgloss.AdaptiveColor(nil), t.Lanes...)
	if !known || t.Name == "" {
		t.Name = "default"
	}
	set := func(key string, dst *lipgloss.AdaptiveColor) {
		v, ok := overrides[key]
		if !ok {
			return
		}
		c, ok := parseHexColor(v)
		if !ok {
			bad = append(bad, key)
			return
		}
		*dst = c
	}
	set("fg", &t.Fg)
	set("dim", &t.Dim)
	set("accent", &t.Accent)
	set("good", &t.Good)
	set("warn", &t.Warn)
	set("bad", &t.Bad)
	set("magenta", &t.Magenta)
	set("cyan", &t.Cyan)
	set("border", &t.Border)
	set("selection", &t.Selection)
	for i := 0; i < 20; i++ {
		key := "lane" + strconv.Itoa(i)
		if v, ok := overrides[key]; ok {
			if c, ok := parseHexColor(v); ok {
				if i < len(t.Lanes) {
					t.Lanes[i] = c
				}
			} else {
				bad = append(bad, key)
			}
		}
	}
	return t, bad
}

func parseHexColor(s string) (lipgloss.AdaptiveColor, bool) {
	s = strings.TrimSpace(s)
	if len(s) != 7 || s[0] != '#' {
		return lipgloss.AdaptiveColor{}, false
	}
	for _, r := range s[1:] {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')) {
			return lipgloss.AdaptiveColor{}, false
		}
	}
	return lipgloss.AdaptiveColor{Light: s, Dark: s}, true
}

func init() { applyTheme(defaultTheme()) }

// applyTheme 应用主题到全局样式。
func applyTheme(t Theme) {
	colorFg = t.Fg
	colorDim = t.Dim
	colorAccent = t.Accent
	colorGood = t.Good
	colorWarn = t.Warn
	colorBad = t.Bad
	colorMagenta = t.Magenta
	colorCyan = t.Cyan
	colorBorder = t.Border
	colorSelect = t.Selection
	lanePalette = t.Lanes

	styleTitle = lipgloss.NewStyle().Bold(true).Foreground(colorFg)
	styleDim = lipgloss.NewStyle().Foreground(colorDim)
	styleAccent = lipgloss.NewStyle().Foreground(colorAccent)
	styleGood = lipgloss.NewStyle().Foreground(colorGood)
	styleWarn = lipgloss.NewStyle().Foreground(colorWarn)
	styleBad = lipgloss.NewStyle().Foreground(colorBad)
	styleMagenta = lipgloss.NewStyle().Foreground(colorMagenta)
	styleCyan = lipgloss.NewStyle().Foreground(colorCyan)
	styleBold = lipgloss.NewStyle().Bold(true)
	styleSel = lipgloss.NewStyle().Bold(true).Foreground(colorSelect)
	styleHeader = lipgloss.NewStyle().Bold(true).Foreground(colorDim)
	styleBox = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(colorBorder).Padding(1, 2)
	styleBoxBad = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(colorBad).Padding(1, 2)
	styleSep = lipgloss.NewStyle().Foreground(colorDim)
	// 悬停背景统一用主题选中色按低透明度叠到窗口底色上：与当前主题同色相、
	// 明暗两端都清晰可辨，又明显弱于选中态（整行选中背景），避免抢焦点。
	colorSelectFg = lipgloss.AdaptiveColor{
		Light: bestForeground(t.Selection.Light),
		Dark:  bestForeground(t.Selection.Dark),
	}
	styleRowSel = lipgloss.NewStyle().Background(colorSelect).Foreground(colorSelectFg).Bold(true)
	styleTextSel = lipgloss.NewStyle().Background(colorSelect).Foreground(colorSelectFg)
	colorRowBg = rowHoverColor(t.Selection)
	styleRowHover = lipgloss.NewStyle().Background(colorRowBg)
}

// rowHoverColor 生成悬停背景的三档显式颜色：真彩按主题选中色预混，
// ANSI256/ANSI 使用固定档位，避免不同平台因自动量化跳到过亮颜色。
func rowHoverColor(sel lipgloss.AdaptiveColor) lipgloss.CompleteAdaptiveColor {
	return lipgloss.CompleteAdaptiveColor{
		Light: completeHoverColor(blendHex(sel.Light, rowHoverBaseLight, 0.14), true),
		Dark:  completeHoverColor(blendHex(sel.Dark, rowHoverBaseDark, 0.20), false),
	}
}

// completeHoverColor 为单个背景明暗档构造真彩/ANSI256/ANSI 悬停色。
func completeHoverColor(hex string, light bool) lipgloss.CompleteColor {
	ansi := "8" // 深色：亮黑作为低对比灰底
	if light {
		ansi = "7" // 浅色：浅灰作为低对比灰底
	}
	return lipgloss.CompleteColor{
		TrueColor: hex,
		ANSI256:   strconv.Itoa(nearestXterm256(hex)),
		ANSI:      ansi,
	}
}

// xterm256RGB 返回 xterm 256 色板中 16..255 号颜色的标准 RGB 值。
func xterm256RGB(idx int) rgb {
	if idx >= 232 {
		v := uint8(8 + 10*(idx-232))
		return rgb{v, v, v}
	}
	levels := [6]uint8{0, 95, 135, 175, 215, 255}
	n := idx - 16
	return rgb{
		levels[n/36],
		levels[(n/6)%6],
		levels[n%6],
	}
}

// rgbToLab 把 sRGB 颜色转换为 CIELAB（D65），用于感知距离匹配。
func rgbToLab(c rgb) [3]float64 {
	lin := func(v uint8) float64 {
		f := float64(v) / 255
		if f <= 0.04045 {
			return f / 12.92
		}
		return math.Pow((f+0.055)/1.055, 2.4)
	}
	r, g, b := lin(c.r), lin(c.g), lin(c.b)
	x := (0.4124564*r + 0.3575761*g + 0.1804375*b) / 0.95047
	y := 0.2126729*r + 0.7151522*g + 0.0721750*b
	z := (0.0193339*r + 0.1191920*g + 0.9503041*b) / 1.08883
	f := func(t float64) float64 {
		if t > 0.008856 {
			return math.Cbrt(t)
		}
		return 7.787*t + 16.0/116.0
	}
	fx, fy, fz := f(x), f(y), f(z)
	return [3]float64{116*fy - 16, 500 * (fx - fy), 200 * (fy - fz)}
}

// nearestXterm256 在 xterm 256 色板（16..255）中按 CIELAB 感知距离寻找最接近目标色的索引。
// 这样 ANSI256 终端的悬停底色能保持与真彩相近的明度层次，而不是被自动量化到过亮色。
func nearestXterm256(hex string) int {
	c, ok := parseHex(hex)
	if !ok {
		return 16
	}
	target := rgbToLab(c)
	bestIdx, bestDist := 16, math.MaxFloat64
	for idx := 16; idx <= 255; idx++ {
		lab := rgbToLab(xterm256RGB(idx))
		dr, dg, db := lab[0]-target[0], lab[1]-target[1], lab[2]-target[2]
		d := dr*dr + dg*dg + db*db
		if d < bestDist {
			bestIdx, bestDist = idx, d
		}
	}
	return bestIdx
}

// rgb 是解析后的颜色分量。
type rgb struct{ r, g, b uint8 }

// parseHex 解析 #rrggbb 颜色。
func parseHex(s string) (rgb, bool) {
	if len(s) != 7 || s[0] != '#' {
		return rgb{}, false
	}
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return rgb{}, false
	}
	return rgb{uint8(v >> 16), uint8(v >> 8), uint8(v)}, true
}

// ansi16Palette 是标准 16 色终端调色板（0..15）。
var ansi16Palette = [16]rgb{
	{0x00, 0x00, 0x00}, // 0 黑
	{0x80, 0x00, 0x00}, // 1 红
	{0x00, 0x80, 0x00}, // 2 绿
	{0x80, 0x80, 0x00}, // 3 黄
	{0x00, 0x00, 0x80}, // 4 蓝
	{0x80, 0x00, 0x80}, // 5 品红
	{0x00, 0x80, 0x80}, // 6 青
	{0xc0, 0xc0, 0xc0}, // 7 浅灰
	{0x80, 0x80, 0x80}, // 8 深灰
	{0xff, 0x00, 0x00}, // 9 亮红
	{0x00, 0xff, 0x00}, // 10 亮绿
	{0xff, 0xff, 0x00}, // 11 亮黄
	{0x00, 0x00, 0xff}, // 12 亮蓝
	{0xff, 0x00, 0xff}, // 13 亮品红
	{0x00, 0xff, 0xff}, // 14 亮青
	{0xff, 0xff, 0xff}, // 15 白
}

// nearestANSI16 在 16 色终端中按 CIELAB 选择最接近且可读的颜色：
// 浅色背景只用常规色 1..7（避开白/亮色），深色背景只用亮色 9..15，
// 两者都排除黑色 0，避免分支文字在深色终端变成不可见的黑色。
func nearestANSI16(hex string, light bool) int {
	c, ok := parseHex(hex)
	if !ok {
		if light {
			return 4
		}
		return 12
	}
	target := rgbToLab(c)
	start, end := 9, 15
	if light {
		start, end = 1, 7
	}
	bestIdx, bestDist := start, math.MaxFloat64
	for idx := start; idx <= end; idx++ {
		lab := rgbToLab(ansi16Palette[idx])
		dr, dg, db := lab[0]-target[0], lab[1]-target[1], lab[2]-target[2]
		d := dr*dr + dg*dg + db*db
		if d < bestDist {
			bestIdx, bestDist = idx, d
		}
	}
	return bestIdx
}

// completeLaneColor 为单个分支配色生成显式三档颜色，不依赖 termenv 自动量化。
func completeLaneColor(hex string, light bool) lipgloss.CompleteColor {
	return lipgloss.CompleteColor{
		TrueColor: hex,
		ANSI256:   strconv.Itoa(nearestXterm256(hex)),
		ANSI:      strconv.Itoa(nearestANSI16(hex, light)),
	}
}

// laneColor 把主题中的分支/提交图颜色转换为显式三档颜色：
// 真彩保持原色，ANSI256 用 CIELAB 最近色，ANSI16 按背景明暗选亮色/常规色并避开黑色。
func laneColor(c lipgloss.AdaptiveColor) lipgloss.CompleteAdaptiveColor {
	return lipgloss.CompleteAdaptiveColor{
		Light: completeLaneColor(c.Light, true),
		Dark:  completeLaneColor(c.Dark, false),
	}
}

// rowHoverBaseLight/Dark 是行悬停背景叠加时假定的窗口底色。
const (
	rowHoverBaseLight = "#ffffff"
	rowHoverBaseDark  = "#1c1c1e"
)

// hexLuminance 返回 #rrggbb 的相对亮度（WCAG）。
func hexLuminance(hex string) float64 {
	c, ok := parseHex(hex)
	if !ok {
		return 0
	}
	lin := func(v uint8) float64 {
		f := float64(v) / 255
		if f <= 0.03928 {
			return f / 12.92
		}
		return math.Pow((f+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(c.r) + 0.7152*lin(c.g) + 0.0722*lin(c.b)
}

// contrastRatio 返回两个 #rrggbb 颜色的 WCAG 对比度。
func contrastRatio(a, b string) float64 {
	la, lb := hexLuminance(a), hexLuminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// bestForeground 在深/浅两种文字色里挑选与背景对比度更高的一个，
// 保证选中行文字在浅色与深色终端中都可读。
func bestForeground(bg string) string {
	const darkText, lightText = "#0b1020", "#ffffff"
	if contrastRatio(darkText, bg) >= contrastRatio(lightText, bg) {
		return darkText
	}
	return lightText
}

// blendHex 把前景色按透明度叠到背景色上（终端不支持 alpha，输出近似不透明色）。
func blendHex(fgHex, bgHex string, alpha float64) string {
	fg, ok := parseHex(fgHex)
	if !ok {
		return bgHex
	}
	bg, ok := parseHex(bgHex)
	if !ok {
		return bgHex
	}
	mix := func(a, b uint8) uint8 {
		return uint8(math.Round(float64(a)*alpha + float64(b)*(1-alpha)))
	}
	return fmt.Sprintf("#%02x%02x%02x", mix(fg.r, bg.r), mix(fg.g, bg.g), mix(fg.b, bg.b))
}
