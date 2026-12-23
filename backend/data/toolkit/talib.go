package toolkit

import (
	"math"

	talib "ta-lib.github.io/go"
)

// TA 全项目共用的 TA-Lib 实例。扫描时多个协程同时读取，不要在运行中改它的设置。
var TA = talib.NewCore()

// AlignTA 把 TA-Lib 的输出原地对齐到 K 线下标，起算前的根为 NaN。
// 序列过短或周期不被接受时 r 为空、结果全为 NaN，因此调用处不检查 error。
func AlignTA(r talib.OutRange, out []float64) []float64 {
	first := r.BegIdx
	if r.NBElement == 0 {
		first = len(out)
	}
	copy(out[first:], out[:r.NBElement])
	for i := range out[:first] {
		out[i] = math.NaN()
	}
	return out
}

// SMA 简单均线，前 period-1 根为 NaN。
func SMA(values []float64, period int) []float64 {
	out := make([]float64, len(values))
	r, _ := TA.SMA(0, len(values)-1, values, period, out)
	AlignTA(r, out)
	for i, v := range values {
		out[i] = OnPrice(out[i], v)
	}
	return out
}

// EMA 指数均线，以前 period 根的均值起步，之前为 NaN。
func EMA(values []float64, period int) []float64 {
	out := make([]float64, len(values))
	r, _ := TA.EMA(0, len(values)-1, values, period, out)
	return AlignTA(r, out)
}

// SamePrice 两个价格是否相等（忽略浮点末位误差）。
func SamePrice(a, b float64) bool {
	return math.Abs(a-b) <= 1e-12*math.Abs(b)
}

// OnPrice 均价与价格只差浮点末位时取价格本身，否则横盘时会误判为穿越。
func OnPrice(avg, price float64) float64 {
	if SamePrice(avg, price) {
		return price
	}
	return avg
}
