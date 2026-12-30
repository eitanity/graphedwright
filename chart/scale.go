package chart

import (
	"bytes"
	"math"
)

// Scale is how an axis spaces its values.
type Scale uint8

// The scales of an axis.
const (
	Linear Scale = iota // equal steps for equal differences
	Log                 // equal steps for equal ratios; a value of 0 or less is left out
	SymLog              // linear within the axis's Threshold of 0 and logarithmic past it, for values of either sign
)

// Axis is one of a plot's axes: its label, its scale, the format of its
// ticks and values, and its range, found from the values when Min and
// Max are both 0. On a linear scale a range found runs out to the ticks
// either side; on a log or a symmetric log scale it ends at the least
// and the greatest value, and a single value takes the decade that holds
// it, or within the Threshold, the part from 0 to that. A range fixed is
// used as given.
type Axis struct {
	Label  string
	Scale  Scale
	Format Format
	Min    float64
	Max    float64
	// Threshold is where a SymLog scale's linear part ends, either side
	// of 0; it must be above 0. The other scales do not read it.
	Threshold float64
	// Step is the step between a linear axis's ticks, and Ticks the
	// ticks of an axis of any scale, rising; the chart chooses them when
	// neither is given. Those outside the range are not drawn, and a
	// linear range found runs out to a Step's ticks but ends at the
	// values with Ticks listed. An axis has 64 ticks at most.
	Step  float64
	Ticks []float64
	// Minor, above 1, asks for minor ticks, marks with no label or grid
	// line: on a linear axis, that many parts to each step, 10 at most;
	// on the others, 2 to 9 times each power of ten. None are drawn where
	// they would stand closer than 2 units.
	Minor int
}

// The natural logs log10 is built from, as their literals round.
const (
	ln2   = 0.6931471805599453
	ln10  = 2.302585092994046
	sqrt2 = 1.4142135623730951
)

// log10 is the base-10 log of x > 0 in plain arithmetic: the same last
// bit on every target, which math.Log, in assembly on some, is not. x is
// split into m·2^k with m within a factor √2 of 1, and ln m summed from
// the series of 2·atanh((m−1)/(m+1)), whose terms fall by 34 each.
func log10(x float64) float64 {
	m, k := math.Frexp(x)
	if m < 1/sqrt2 {
		m, k = float64(m*2), k-1
	}
	s := (m - 1) / (m + 1)
	s2 := float64(s * s)
	sum, term := 0.0, s
	// bound: 12 terms, past which a term is below 1e-18 of the first
	for i := range 12 {
		sum += term / float64(2*i+1)
		term = float64(term * s2)
	}
	return (float64(float64(k)*ln2) + float64(2*sum)) / ln10
}

// scale maps an axis's values onto the chart, from a at its least to b
// at its greatest, and lists its ticks.
type scale struct {
	kind      Scale
	spacing   uint8     // how the ticks are spaced
	lo, hi    float64   // the range: values, or on a log or symmetric log scale their places on it
	a, b      float64   // where lo and hi are drawn
	step      float64   // the step of stepTicks
	first     float64   // the least tick: a value for stepTicks, the power for powerTicks, the place in the order of oneTwoFive or symPowers
	n         int       // the ticks of a log or symmetric log scale
	threshold float64   // a symmetric log scale's
	power     int       // the least power of ten past the threshold
	list      []float64 // the host's ticks, of listTicks
}

// How a scale's ticks are spaced.
const (
	stepTicks  uint8 = iota // from first by step: a linear scale's, and a short log or symmetric log scale's
	powerTicks              // the powers of ten
	oneTwoFive              // 1, 2 and 5 times the powers of ten
	symPowers               // 0, a threshold either side of it, and the powers of ten past that
	listTicks               // the host's, from the first inside the range
)

// tickTol is how far, relatively, a tick may lie past a log scale's
// end, for the rounding of the values that make it.
const tickTol = 1e-9

// linearScale is a linear scale over lo to hi, out to the ticks either
// side unless fixed.
func linearScale(lo, hi float64, fixed bool) scale {
	lo, hi = widen(lo, hi)
	return linearSteps(lo, hi, niceStep((hi-lo)/5), fixed)
}

// widen is lo to hi, or for a single value a range about it.
func widen(lo, hi float64) (from, to float64) {
	if hi > lo {
		return lo, hi
	}
	d := abs(lo) / 2
	if d == 0 {
		d = 0.5
	}
	return lo - d, hi + d
}

// linearSteps is a linear scale over lo to hi with ticks step apart.
func linearSteps(lo, hi, step float64, fixed bool) scale {
	if !fixed {
		lo, hi = float64(math.Floor(lo/step)*step), float64(math.Ceil(hi/step)*step)
	}
	return scale{lo: lo, hi: hi, step: step, first: float64(math.Ceil(lo/step) * step)}
}

// logScale is a log scale from lo to hi, both above 0, ending at them;
// a single value, or a range too narrow for its logs to differ, takes
// the decade that holds it.
func logScale(lo, hi float64) scale {
	lo, hi = min(max(lo, MinLog), MaxValue), min(max(hi, MinLog), MaxValue)
	s := scale{kind: Log, lo: logOf(lo), hi: logOf(hi)}
	if !(s.hi-s.lo >= tickTol) {
		e := exponent(lo)
		lo, hi = pow10(e), pow10(e+1)
		s.lo, s.hi = float64(e), float64(e+1)
	}
	s.logTicks(lo, hi)
	return s
}

// logOf is the log of v, a whole number when it is one but for the
// rounding of log10, so that a range from a power of ten is drawn from
// exactly there.
func logOf(v float64) float64 {
	l := log10(v)
	if w := math.Round(l); math.Abs(l-w) < tickTol {
		return w
	}
	return l
}

// logTicks finds the ticks of a log scale from lo to hi, inside it: the
// powers of ten, when there are 3 or more; else 1, 2 and 5 times them,
// when there are 2 or more; else a linear scale's steps.
func (s *scale) logTicks(lo, hi float64) {
	tlo, thi := float64(lo*(1-tickTol)), float64(hi*(1+tickTol))
	e0, e1 := exponent(tlo), exponent(thi)
	if pow10(e0) < tlo {
		e0++
	}
	if n := e1 - e0 + 1; n >= 3 {
		s.spacing, s.first, s.n = powerTicks, float64(e0), n
		return
	}
	n, first := 0, 0
	// bound: three multiples in each of the three decades or fewer the
	// range touches
	for j := 3 * (exponent(tlo) - minDecade); j < 3*(e1-minDecade+1); j++ {
		if v := oneTwoFiveAt(j); v >= tlo && v <= thi {
			if n == 0 {
				first = j
			}
			n++
		}
	}
	if n >= 2 {
		s.spacing, s.first, s.n = oneTwoFive, float64(first), n
		return
	}
	s.stepsWithin(lo, hi)
}

// stepsWithin gives a log or symmetric log scale from lo to hi a linear
// scale's steps as its ticks, inside it.
func (s *scale) stepsWithin(lo, hi float64) {
	s.spacing, s.step = stepTicks, niceStep((hi-lo)/5)
	s.first = float64(math.Ceil(lo/s.step-tickTol) * s.step)
	s.n = min(int(math.Floor((hi-s.first)/s.step+tickTol))+1, maxTicks)
	if s.n < 1 {
		s.first, s.n = lo, 1
	}
}

// oneTwoFiveAt is the j-th of 1, 2 and 5 times each power of ten in
// order, from 10^minDecade.
func oneTwoFiveAt(j int) float64 {
	return float64([...]float64{1, 2, 5}[j%3] * pow10(j/3+minDecade))
}

// niceStep is the least of 1, 2 and 5 times a power of ten that is at
// least raw, raw > 0.
func niceStep(raw float64) float64 {
	p := pow10(exponent(raw))
	for _, m := range [...]float64{1, 2, 5} {
		if s := float64(m * p); s >= raw {
			return s
		}
	}
	return float64(10 * p)
}

// at is where value v is drawn.
func (s *scale) at(v float64) float64 {
	return s.a + float64((s.b-s.a)*float64((s.place(v)-s.lo)/(s.hi-s.lo)))
}

// place is value v's place on the scale, from lo to hi inside its range;
// on a log scale a value at or below 0 is at the least.
func (s *scale) place(v float64) float64 {
	switch s.kind {
	case Linear:
	case Log:
		if v <= 0 {
			return s.lo
		}
		return log10(v)
	case SymLog:
		return symlog(v, s.threshold)
	}
	return v
}

// ticks is how many ticks the scale has.
func (s *scale) ticks() int {
	if s.kind != Linear || s.spacing == listTicks {
		return s.n
	}
	return min(int(math.Floor((s.hi-s.first)/s.step+1e-9))+1, maxTicks)
}

// tick is the value of tick k.
func (s *scale) tick(k int) float64 {
	switch s.spacing {
	case powerTicks:
		return pow10(int(s.first) + k)
	case oneTwoFive:
		return oneTwoFiveAt(int(s.first) + k)
	case symPowers:
		return s.symLogTick(int(s.first) + k)
	case listTicks:
		return s.list[int(s.first)+k]
	}
	return s.first + float64(float64(k)*s.step)
}

// tickFormat is the format an axis's ticks are written in: the axis's,
// with as many more digits as it takes for no two ticks to read the
// same, up to 15.
func (r *Renderer) tickFormat(a *Axis, s *scale) Format {
	f := a.Format
	// bound: 15 digits
	for digitsOf(f) < 15 && !r.distinct(s, f) {
		f.Digits = digitsOf(f) + 1
	}
	return f
}

// digitsOf is the digits format f writes to.
func digitsOf(f Format) int {
	switch {
	case (f.Style == Percent || f.Style == Compact) && f.Digits < 1:
		return 2
	case f.Digits < 0:
		return 0
	}
	return min(f.Digits, 15)
}

// distinct reports whether no two of the scale's ticks read the same in
// format f. The ticks are in order, so two that do are next to each
// other.
func (r *Renderer) distinct(s *scale, f Format) bool {
	if s.ticks() < 1 {
		return true
	}
	r.keep(r.format(s.tick(0), f))
	// bound: the ticks, maxTicks or the table's 61 powers either side of 0
	for k := 1; k < s.ticks(); k++ {
		b := r.format(s.tick(k), f)
		if bytes.Equal(b, r.prev) {
			return false
		}
		r.keep(b)
	}
	return true
}

// keep copies a value formatted into prev, within the room it keeps
// (numRoom), which a value formatted never fills.
func (r *Renderer) keep(b []byte) {
	r.prev = r.prev[:len(b)]
	copy(r.prev, b)
}

// span is how far the drawn range runs, from a to b.
func (s *scale) span() float64 { return s.b - s.a }
